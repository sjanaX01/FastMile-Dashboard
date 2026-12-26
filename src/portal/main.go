package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

var lanIP = netip.MustParseAddr("192.168.0.1")
var host = lanIP.String() + ":8080"

func configureLAN() error {
	data, err := os.ReadFile("lan.ip")
	if os.IsNotExist(err) {
		return nil // Older installations used the stock address.
	}
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(string(data)))
	if err != nil || !ip.Is4() || !ip.IsPrivate() || ip.As4()[3] == 0 || ip.As4()[3] == 255 {
		return fmt.Errorf("invalid dashboard LAN address")
	}
	lanIP = ip
	host = lanIP.String() + ":8080"
	return nil
}

const cookieName = "__Host-nkportal"
const lifetime = 30 * time.Minute

var gate sync.Mutex

type Profile struct{ ICCID, Name, State string }
type Info struct {
	Serial, IMEI, Class, LAN, Firewall                                                string
	Hardware, Manufacturer, ProfileSource, ProfileWarning, SIMType, SIMStatus         string
	Model, Version, Preference, Mode, OperatorLock, Carrier, Phone, ICCID, EID, Error string
	Profiles                                                                          []Profile
	StoredEID                                                                         string
	InstallOnly                                                                       bool
}
type Request struct {
	Password, NewPassword, Action, ICCID, Confirm, Code string
	Value, Previous, Target                             string
	Instance                                            int
}
type Reply struct {
	OK      bool
	Message string
}

var execLocal = command

type capBuf struct{ bytes.Buffer }

func (b *capBuf) Write(p []byte) (int, error) {
	n := len(p)
	left := 131072 - b.Len()
	if left > 0 {
		if n > left {
			p = p[:left]
		}
		b.Buffer.Write(p)
	}
	return n, nil
}
func command(limit int, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limit)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.Dir = "/systemrw/esim-portal"
	c.WaitDelay = 2 * time.Second
	var b capBuf
	c.Stdout = &b
	c.Stderr = &b
	err := c.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return b.String(), err
}
func read(args ...string) string {
	v, e := execLocal(8, args...)
	if e != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
func match(s, exp string) string {
	m := regexp.MustCompile(exp).FindStringSubmatch(s)
	if len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}
func field(s, name string) string {
	return match(s, "(?im)^\\s*"+regexp.QuoteMeta(name)+"[ \\t]*=[ \\t]*([^\\r\\n]*)")
}
func clean(s string) string {
	if len(s) > 96 || strings.ContainsAny(s, "\r\n") {
		return ""
	}
	return strings.TrimSpace(s)
}

var digits = regexp.MustCompile("^[0-9]{18,22}$")
var codeRE = regexp.MustCompile("^LPA:1\\$([a-zA-Z0-9][A-Za-z0-9.-]{0,250}\\.[a-zA-Z]{2,24})\\$[A-Za-z0-9_-]{1,160}(\\$[0-9.]{0,64})?(\\$1)?$")
var stateRe = regexp.MustCompile("(?i)\\bprofile[ _]?state\\s*[:=]\\s*(enabled|disabled)\\b")
var idRe = regexp.MustCompile("(?i)\\bICCID\\s*[:=]\\s*([0-9]{18,22})[fF]?\\b")
var profileNameRe = regexp.MustCompile("(?i)\\bprofile[ _]?(nickname|name)\\s*[:=][ \\t]*([^\\r\\n]*)")

func listParse(s string) ([]Profile, string) {
	if strings.Contains(strings.ToUpper(s), "0X2003") {
		return nil, "0x2003"
	}
	if err := match(s, "(?i)errorcode\\s*(?:is|=)\\s*(0x[0-9a-f]+)"); err != "" {
		return nil, err
	}
	if !strings.Contains(s, "Get Profiles Info Successfully!") || strings.Contains(s, "Get Profiles Info Fail!") {
		return nil, "UNAVAILABLE"
	}
	count := match(s, "(?i)\\b([0-9]+)\\s+profiles?\\s+found")
	if count == "" {
		count = match(s, "(?i)(?:numberOfProfiles|numberProfileInfoFound|number of profiles|countProfileInfo)\\s*(?:is|:|=)\\s*([0-9]+)")
	}
	ids := idRe.FindAllStringSubmatchIndex(s, -1)
	result := []Profile{}
	seen := map[string]string{}
	for i, id := range ids {
		end := len(s)
		if i+1 < len(ids) {
			end = ids[i+1][0]
		}
		block := s[id[1]:end]
		state := stateRe.FindStringSubmatch(block)
		if len(state) != 2 {
			continue
		}
		p := Profile{ICCID: s[id[2]:id[3]], State: strings.ToLower(state[1])}
		for _, v := range profileNameRe.FindAllStringSubmatch(block, -1) {
			if n := clean(v[2]); n != "" && (p.Name == "" || strings.EqualFold(v[1], "nickname")) {
				p.Name = n
			}
		}
		if old, ok := seen[p.ICCID]; ok {
			if old != p.State {
				return nil, "FORMAT"
			}
			continue
		}
		seen[p.ICCID] = p.State
		result = append(result, p)
	}
	if count != "" {
		n, _ := strconv.Atoi(count)
		if n != len(result) {
			return nil, "FORMAT"
		}
	} else if len(result) == 0 {
		return nil, "FORMAT"
	}
	return result, ""
}
func lpa(action, arg string) (string, error) {
	args := []string{"/bin/profileOperation", action}
	if arg != "" {
		args = append(args, arg)
	}
	limit := 24
	if action == "I" {
		limit = 150
	} else if action != "G" && action != "L" {
		limit = 60
	}
	const fn = "/tmp/profileOperationOutput.log"
	old, _ := os.Lstat(fn)
	if old != nil && !old.Mode().IsRegular() {
		return "", fmt.Errorf("unexpected file")
	}
	console, runErr := execLocal(limit, args...)
	info, e := os.Lstat(fn)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 131072 || (old != nil && os.SameFile(old, info) && old.ModTime() == info.ModTime() && old.Size() == info.Size()) {
		return "", fmt.Errorf("missing or stale response")
	}
	b, e := os.ReadFile(fn)
	if e != nil {
		return "", e
	}
	if runErr != nil {
		// Nokia exits nonzero on a rejected query. Only expose an explicit
		// failure from the fresh response, never an old successful list.
		if action == "L" && strings.Contains(string(b), "Get Profiles Info Fail!") {
			return string(b), nil
		}
		if code := match(string(b), "(?i)errorcode\\s*(?:is|=)\\s*(0x[0-9a-f]{1,8})"); code != "" {
			return code, runErr
		}
		return "", runErr
	}
	return string(b) + "\n" + console, nil
}

var operate = lpa

func list() ([]Profile, string) {
	s, e := operate("L", "")
	if e != nil {
		return nil, "UNAVAILABLE"
	}
	return listParse(s)
}
func getInfo() Info {
	var d Info
	dev := read("/usr/bin/cfgcli", "-G", "InternetGatewayDevice.DeviceInfo.")
	d.Model = clean(field(dev, "ModelName"))
	d.Version = clean(field(dev, "SoftwareVersion"))
	d.Hardware = clean(field(dev, "HardwareVersion"))
	d.Manufacturer = clean(field(dev, "Manufacturer"))
	d.Serial = clean(field(dev, "SerialNumber"))
	d.Class = clean(field(dev, "ProductClass"))
	r := object(radio)
	d.OperatorLock = r["X_ALU-COM_OperatorLock"]
	d.IMEI = r["IMEI"]
	d.LAN = match(read("/sbin/ip", "-4", "-o", "addr", "show", "dev", "bridge0"), "inet ([0-9./]+)")
	d.Firewall = match(read("/usr/sbin/iptables", "-w", "1", "-S", "INPUT"), "(?m)^-P INPUT (DROP|ACCEPT)")
	d.Mode = clean(read("/usr/bin/get_intsetting", "SIMConfig"))
	d.Preference = clean(read("/usr/bin/get_intsetting", "PreferredSIMInAdaptiveMode"))
	sim := read("/usr/bin/readsim")
	d.Carrier = match(sim, "(?i)\\bspn=([^,\\r\\n]+)")
	d.ICCID = match(sim, "(?i)\\biccid=([0-9]{18,22})\\b")
	d.Phone = mobileNumber(sim, d.ICCID)
	d.EID = readerID()
	d.StoredEID = savedEID()
	d.SIMType, d.SIMStatus = activeSIM()
	d.Profiles, d.Error, d.ProfileSource, d.ProfileWarning = verifiedProfiles(d.ICCID, d.EID, d.SIMType)
	d.InstallOnly = d.Error == "0x2003" && d.EID != "" && d.EID == d.StoredEID
	for i, p := range d.Profiles {
		if p.ICCID == d.ICCID && p.Name == "" {
			d.Profiles[i].Name = d.Carrier
		}
	}
	return d
}
func act(r Request) Reply {
	if r.Action == "slot" {
		return changeSlot(r)
	}
	ops := map[string]string{"enable": "E", "disable": "D", "delete": "R", "install": "I"}
	op, known := ops[r.Action]
	if !known {
		return Reply{false, "Unknown operation."}
	}
	arg := r.ICCID
	if op == "I" {
		arg = r.Code
		if !codeRE.MatchString(arg) || strings.Contains(arg, "..") || r.Confirm != "INSTALL" {
			return Reply{false, "Use a valid LPA:1 activation code and confirm installation."}
		}
		if id := readerID(); id == "" || id != r.Target {
			return Reply{false, "The live chip ID is unavailable or changed. Select eSIM and refresh. No code sent."}
		}
	} else {
		if !digits.MatchString(arg) || r.Confirm != arg[len(arg)-4:] {
			return Reply{false, "Check the last four digits."}
		}
	}
	profiles, problem := list()
	if problem == "0x2003" && op == "I" {
		// Nokia supports download-only independently of profile management.
		// Require the same live and provisioned chip. Never use this for E/D/R.
		if savedEID() != r.Target {
			return Reply{false, "Nokia could not verify the embedded chip. No code sent."}
		}
		problem = ""
	} else if problem == "0x2003" {
		simKind, _ := activeSIM()
		current := match(read("/usr/bin/readsim"), "(?i)\\biccid=([0-9]{18,22})\\b")
		eid, _ := operate("G", "")
		profiles, problem = databaseProfiles(current, match(eid, "(?im)^\\s*EID\\s*=\\s*([0-9]{32})\\b"), simKind)
	}
	if problem != "" {
		return Reply{false, "Nokia could not verify the profile list. No change was sent."}
	}
	if op != "I" {
		allowed := false
		for _, p := range profiles {
			if p.ICCID == arg {
				allowed = (p.State == "disabled" && (op == "E" || op == "R")) || (p.State == "enabled" && op == "D")
			}
		}
		if !allowed {
			return Reply{false, "The profile changed or is unavailable. Refresh before trying again."}
		}
	}
	result, err := operate(op, arg)
	if err != nil && regexp.MustCompile("(?i)^0x[0-9a-f]{1,8}$").MatchString(result) {
		return Reply{false, "Nokia reported " + result + ". Refresh the profile list and verify the result with your carrier before trying again."}
	}
	expected := map[string]string{"E": "Enable", "D": "Disable", "R": "Delete", "I": "Install"}[op] + " Profile Successfully!"
	if err != nil || !strings.Contains(result, expected) || strings.Contains(result, "Profile Fail!") {
		return Reply{false, "Nokia did not confirm the change. Refresh before retrying."}
	}
	notice, nerr := operate("N", "")
	if nerr != nil || !strings.Contains(notice, "Send Pending Notifications Successfully!") {
		return Reply{true, "Nokia accepted the change. Carrier notification is unconfirmed."}
	}
	return Reply{true, "Nokia confirmed the change. Check the refreshed list below."}
}

type api struct {
	cred     credential
	onUSB    func(string) bool
	path     string
	lock     sync.Mutex
	sessions map[string]time.Time
	failures map[string][]time.Time
}

func newAPI(c credential, path string) *api {
	return &api{cred: c, onUSB: directUSB, path: path, sessions: map[string]time.Time{}, failures: map[string][]time.Time{}}
}
func (a *api) auth(w http.ResponseWriter, r *http.Request, ip string, q Request) bool {
	if r.URL.Path == "/api/logout" {
		w.WriteHeader(204)
		return false
	}
	if r.URL.Path == "/api/login" || r.URL.Path == "/api/setup" || r.URL.Path == "/api/reset" || r.URL.Path == "/api/password" {
		w.WriteHeader(204)
		return false
	}
	return true
}
func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	peer, err := netip.ParseAddr(ip)
	if r.Host != host || err != nil || !netip.PrefixFrom(lanIP, 24).Contains(peer) {
		http.Error(w, "Forbidden", 403)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	if r.Method == "GET" {
		file := map[string]string{"/": "index.html", "/style.css": "style.css", "/app.js": "app.js", "/nokia.svg": "nokia.svg", "/nokia-icon.svg": "nokia-icon.svg", "/network.js": "network.js", "/network.css": "network.css", "/switches.js": "switches.js", "/traffic.js": "traffic.js", "/sms.js": "sms.js", "/system.js": "system.js"}[r.URL.Path]
		if file == "" {
			http.NotFound(w, r)
			return
		}
		body, _ := assets.ReadFile("web/" + file)
		if file == "index.html" {
			body = bytes.ReplaceAll(body, []byte("{{LAN_IP}}"), []byte(lanIP.String()))
		}
		h.Set("Content-Type", map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css", ".js": "application/javascript", ".svg": "image/svg+xml"}[filepath.Ext(file)])
		w.Write(body)
		return
	}
	if r.URL.Path == "/api/update" {
		handleUpdate(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+host || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Portal") != "1" {
		http.Error(w, "Forbidden", 403)
		return
	}
	var q Request
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "Malformed request", 400)
		return
	}
	if !a.auth(w, r, ip, q) {
		return
	}
	if r.URL.Path == "/api/session" {
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/api/traffic" {
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(readTraffic())
		return
	}
	if r.URL.Path == "/api/sysinfo" {
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(readSysInfo())
		return
	}
	if r.URL.Path == "/api/processes" {
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(readProcesses())
		return
	}
	if r.URL.Path == "/api/logs" {
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(readLogs(q.Target))
		return
	}
	if !gate.TryLock() {
		http.Error(w, "Modem busy", 409)
		return
	}
	defer gate.Unlock()
	h.Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/sms":
		if q.Action == "read" {
			json.NewEncoder(w).Encode(markConversation(q, readInbox))
			return
		}
		rows, err := readInbox()
		if err != nil {
			http.Error(w, "Inbox unavailable", 503)
			return
		}
		resolveSenders(rows)
		json.NewEncoder(w).Encode(rows)
	case "/api/status":
		json.NewEncoder(w).Encode(getInfo())
	case "/api/telemetry":
		json.NewEncoder(w).Encode(sample())
	case "/api/hardware":
		json.NewEncoder(w).Encode(hardware(ip))
	case "/api/control":
		json.NewEncoder(w).Encode(control(q, ip))
	case "/api/settings":
		json.NewEncoder(w).Encode(configure(q))
	case "/api/change":
		json.NewEncoder(w).Encode(act(q))
	default:
		http.NotFound(w, r)
	}
}
func main() {
	if err := configureLAN(); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		if err := cli(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	c, err := loadPassword(passwordFile)
	if err != nil && !os.IsNotExist(err) {
		log.Fatal("Cannot read dashboard password file")
	}
	s := &http.Server{Addr: host, Handler: newAPI(c, passwordFile), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 270 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ErrorLog: log.New(io.Discard, "", 0)}
	ln, err := lanListener()
	if err != nil {
		log.Fatal(err)
	}
	go port.startup()
	log.Fatal(s.ServeTLS(ln, "portal.crt", "portal.key"))
}
