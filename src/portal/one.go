package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const engine = "/systemrw/offload/offload.sh"
const kit = "/systemrw/fastmile-one"

func acceleration() (string, string) {
	if !saved(engine) {
		return "", "Not installed"
	}
	if saved("/systemrw/offload/DISABLED_BY_GUARD") {
		return "off", "Stopped by boot protection"
	}
	if !saved("/systemrw/offload/ENABLED") {
		return "off", "Off"
	}
	if _, e := execLocal(4, "/bin/systemctl", "is-active", "--quiet", "aod-offload"); e != nil {
		return "on", "Enabled · service inactive"
	}
	if strings.Contains(fileText("/systemrw/offload/offload.conf"), "PUMP=1") && fileText("/sys/module/aod_dbpump/parameters/enable") != "Y" {
		return "on", "Service running · pump inactive"
	}
	if fileText("/proc/sys/net/ipv4/ip_forward") != "1" || fileText("/proc/sys/net/ipv4/conf/bridge0/forwarding") != "1" {
		return "on", "Service running · forwarding pending"
	}
	return "on", "Service active · forwarding on"
}

func switchAcceleration(q Request) Reply {
	cur, _ := acceleration()
	if cur == "" || cur != q.Previous || (q.Value != "on" && q.Value != "off") || q.Value == cur || q.Confirm != "APPLY" || saved(port.pending) {
		return Reply{false, "Refresh the settings and check the connection first."}
	}
	if _, err := execLocal(18, "/bin/sh", engine, q.Value); err != nil {
		return Reply{false, "The offload request was not confirmed. Check status from SSH."}
	}
	if next, _ := acceleration(); next != q.Value {
		return Reply{false, "The setting could not be verified."}
	}
	return Reply{true, "Offload request saved. The network can take up to a minute to settle."}
}

func certificate() error {
	if saved("portal.crt") || saved("portal.key") {
		_, e := tls.LoadX509KeyPair("portal.crt", "portal.key")
		return e
	}
	k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if e != nil {
		return e
	}
	t := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "FastMile One"}, IPAddresses: []net.IP{net.IP(lanIP.AsSlice())}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, &t, &t, &k.PublicKey, k)
	if e != nil {
		return e
	}
	key, e := x509.MarshalECPrivateKey(k)
	if e != nil {
		return e
	}
	if e = os.WriteFile("portal.key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: key}), 0600); e != nil {
		return e
	}
	return os.WriteFile("portal.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600)
}
func fingerprint() error {
	pair, e := tls.LoadX509KeyPair("portal.crt", "portal.key")
	if e != nil {
		return e
	}
	h := sha256.Sum256(pair.Certificate[0])
	fmt.Println("HTTPS SHA-256    ", hex.EncodeToString(h[:]))
	return nil
}
func newLogin(reset bool) error {
	if !reset {
		c, e := loadPassword(passwordFile)
		if e == nil && !c.needsSetup() {
			fmt.Println("Dashboard password    unchanged (existing account)")
			return nil
		}
		if e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	password := rand.Text()
	c, e := newCredential(password)
	if e != nil {
		return e
	}
	if e = storePassword(passwordFile, c); e != nil {
		return e
	}
	fmt.Println("Dashboard password   ", password)
	return nil
}
func provider(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jio", "jio 4g", "jio true 5g", "reliance jio", "jio 5g":
		return "jionet"
	case "airtel", "airtel 4g", "airtel 5g", "bharti airtel":
		return "airtelgprs.com"
	case "airtel airfiber", "airtel fwa", "airfiber":
		return "airtelfwamdu.com"
	case "vi", "vi india", "vodafone in", "idea", "vodafone idea":
		return "www"
	case "bsnl", "bsnl mobile", "cellone":
		return "bsnlnet"
	}
	return ""
}
func internet(s string) bool {
	for _, v := range strings.Split(strings.ToUpper(s), ",") {
		if strings.TrimSpace(v) == "INTERNET" {
			return true
		}
	}
	return false
}
func candidate(rows []point, spn, network, sim string) (point, string, string) {
	var selected point
	count := 0
	for _, r := range rows {
		if !internet(r.Services) {
			continue
		}
		if r.ConnectionState {
			return r, "", "connected profile kept"
		}
		selected = r
		count++
	}
	if count != 1 {
		return point{}, "", "no unique Internet profile"
	}
	if !strings.EqualFold(strings.TrimSpace(selected.Services), "INTERNET") {
		return selected, "", "shared management profile kept"
	}
	if !strings.EqualFold(sim, "valid") {
		return selected, "", "SIM not ready"
	}
	apn := provider(spn)
	if apn == "" || (network != "" && provider(network) != apn) {
		return selected, "", "carrier uncertain"
	}
	if apn == "airtelgprs.com" && (selected.AccessPointName == "" || strings.EqualFold(selected.AccessPointName, "airtelfwamdu.com")) {
		return selected, "", "Airtel plan ambiguous"
	}
	if strings.EqualFold(selected.AccessPointName, apn) {
		return selected, "", "carrier preset already set"
	}
	return selected, apn, "carrier preset"
}

type apnBackup struct {
	Instance      int
	Before, After string
}

const recent = kit + "/apn-before.json"

func saveAPN(path string, b apnBackup) error {
	data, e := json.Marshal(b)
	if e != nil {
		return e
	}
	tmp := path + ".new"
	if e = os.WriteFile(tmp, data, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func restoreAPN(path string) error {
	var b apnBackup
	if e := json.Unmarshal([]byte(fileText(path)), &b); e != nil || b.Instance < 1 || b.After == "" {
		return fmt.Errorf("no valid APN backup")
	}
	rows, _ := points()
	for _, p := range rows {
		if p.APNInstanceID == b.Instance && p.AccessPointName == b.Before {
			fmt.Println("APN already restored")
			return nil
		}
	}
	r := applyConfig(Request{Action: "apn", Instance: b.Instance, Previous: b.After, Value: b.Before, Confirm: "APPLY"}, true)
	if !r.OK {
		return fmt.Errorf("restore failed: %s", r.Message)
	}
	fmt.Println("APN restored and verified")
	return nil
}
func changeAPN(p point, v string, auto bool) error {
	if v == p.AccessPointName {
		fmt.Println("APN unchanged")
		return nil
	}
	if !apnPattern.MatchString(v) || len(v) > 100 || net.ParseIP(v) != nil {
		return fmt.Errorf("invalid APN")
	}
	if p.AccessPointName != "" && (!apnPattern.MatchString(p.AccessPointName) || len(p.AccessPointName) > 100) {
		return fmt.Errorf("cannot safely restore the current APN")
	}
	b := apnBackup{p.APNInstanceID, p.AccessPointName, v}
	if e := saveAPN(recent+".pending", b); e != nil {
		return e
	}
	r := configure(Request{Action: "apn", Value: v, Previous: p.AccessPointName, Instance: p.APNInstanceID, Confirm: "APPLY", Target: map[bool]string{true: "automatic"}[auto]})
	if !r.OK {
		rows, _ := points()
		for _, p := range rows {
			if p.APNInstanceID == b.Instance && p.AccessPointName == b.After {
				if e := restoreAPN(recent + ".pending"); e != nil {
					return e
				}
			}
		}
		return fmt.Errorf("%s Check APN status before retrying", r.Message)
	}
	if e := os.Rename(recent+".pending", recent); e != nil {
		return e
	}
	fmt.Printf("APN %d saved and verified: %s\n", p.APNInstanceID, v)
	if !auto {
		return nil
	}
	for i := 0; i < 9; i++ {
		time.Sleep(5 * time.Second)
		rows, _ := points()
		for _, q := range rows {
			if q.APNInstanceID == p.APNInstanceID && q.AccessPointName == v && q.ConnectionState {
				fmt.Println("Data session connected")
				return nil
			}
		}
	}
	if e := restoreAPN(recent); e != nil {
		return e
	}
	return fmt.Errorf("no connection after APN change, original restored")
}
func automaticAPN(plan bool) error {
	var name struct{ Name string }
	_, sim := activeSIM()
	service("GetCellularNetworkIdentification", nil, &name)
	spn := clean(match(read("/usr/bin/readsim"), "(?i)\\bspn=([^,\\r\\n]+)"))
	rows, _ := points()
	if len(rows) == 0 {
		return fmt.Errorf("APN list unavailable")
	}
	p, v, why := candidate(rows, spn, clean(name.Name), sim)
	fmt.Printf("APN #%d  %q  (%s)\n", p.APNInstanceID, p.AccessPointName, why)
	if v == "" {
		if p.ConnectionState || why == "carrier preset already set" {
			return nil
		}
		return fmt.Errorf("automatic APN skipped. Check Network > APN")
	}
	if plan {
		fmt.Printf("Would try %s with automatic restore on failure\n", v)
		return nil
	}
	return changeAPN(p, v, true)
}
// Machine-readable fields for the terminal renderer. Never pass modem control
// characters or embedded newlines on to a terminal.
func terminalField(label, value string) {
	value = strings.Map(func(r rune) rune {
		if r < 32 || (r >= 127 && r <= 159) {
			return ' '
		}
		return r
	}, value)
	if value = strings.TrimSpace(value); value != "" {
		fmt.Printf("%s|%s\n", label, value)
	}
}

func radioFields(t telemetry) {
	terminalField("Operator", t.Operator)
	terminalField("Network", t.Tech)
	terminalField("SIM", t.SIMType+"  "+t.SIMStatus)
	terminalField("Radio mode", strconv.Itoa(t.Access.AccessModeNo))
	signal := func(label string, s Signal) {
		var parts []string
		if s.Band != "" {
			parts = append(parts, s.Band)
		}
		if s.RSRP != "" {
			parts = append(parts, "RSRP "+s.RSRP+" dBm")
		}
		if s.SNR != "" {
			parts = append(parts, "SNR "+s.SNR+" dB")
		}
		terminalField(label, strings.Join(parts, "  /  "))
	}
	signal("5G signal", t.NR)
	signal("LTE signal", t.LTE)
}

func cli(args []string) error {
	switch strings.Join(args, " ") {
	case "certificate":
		return certificate()
	case "fingerprint":
		return fingerprint()
	case "init-password":
		return newLogin(false)
	case "reset-password":
		return newLogin(true)
	case "apn auto":
		return automaticAPN(false)
	case "apn plan":
		return automaticAPN(true)
	case "apn reset":
		return restoreAPN(recent)
	case "radio-fields":
		radioFields(sample())
		return nil
	case "apn", "apn-fields":
		rows, _ := points()
		if rows == nil {
			return fmt.Errorf("cannot read APNs")
		}
		for _, p := range rows {
			if args[0] == "apn-fields" {
				state := "disconnected"
				if p.ConnectionState {
					state = "connected"
				}
				terminalField(fmt.Sprintf("APN %d", p.APNInstanceID), p.AccessPointName+"  /  "+state+"  /  "+p.Services)
				continue
			}
			fmt.Printf("#%d  %q  %q  connected=%t\n", p.APNInstanceID, p.Services, p.AccessPointName, p.ConnectionState)
		}
		return nil
	case "radio":
		t := sample()
		fmt.Printf("Network %q  Radio %q  SIM %q %q  Mode %d\n", t.Operator, t.Tech, t.SIMType, t.SIMStatus, t.Access.AccessModeNo)
		fmt.Printf("LTE %q  RSRP %q  SNR %q   NR %q  RSRP %q  SNR %q\n", t.LTE.Band, t.LTE.RSRP, t.LTE.SNR, t.NR.Band, t.NR.RSRP, t.NR.SNR)
		return nil
	}
	if len(args) == 4 && args[0] == "apn" && args[1] == "set" {
		id, e := strconv.Atoi(args[2])
		if e != nil {
			return e
		}
		rows, _ := points()
		for _, p := range rows {
			if p.APNInstanceID == id && internet(p.Services) {
				return changeAPN(p, args[3], false)
			}
		}
		return fmt.Errorf("Internet APN not found")
	}
	var q Request
	if len(args) == 2 && args[0] == "mode" {
		var a access
		if !service("GetCellularAccessConfig", nil, &a) {
			return fmt.Errorf("cannot read mode")
		}
		q = Request{Action: "mode", Previous: strconv.Itoa(a.AccessModeNo), Value: map[string]string{"auto": "1", "nsa": "2", "sa": "3", "lte": "4"}[args[1]], Confirm: "APPLY"}
	} else if len(args) == 3 && args[0] == "bands" {
		v := args[2]
		if v == "all" {
			v = approvedBands[args[1]]
		}
		q = Request{Action: "bands", Target: args[1], Previous: object(cell)["X_ALU-COM_EnabledBandList"+args[1]], Value: v, Confirm: "APPLY"}
	} else {
		return fmt.Errorf("unknown command. Run help")
	}
	if q.Value != "" && q.Value == q.Previous {
		fmt.Println("Already set")
		return nil
	}
	r := configure(q)
	if !r.OK {
		return fmt.Errorf("%s", r.Message)
	}
	fmt.Println(r.Message)
	return nil
}
