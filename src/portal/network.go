package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const cell = "InternetGatewayDevice.WANDevice.2.X_ALU-COM_Cellular."
const radio = cell + "Interface.1."
const esim = radio + "X_ALU-COM_ESIM."
const ubus = "/usr/bin/ubus"
const cfg = "/usr/bin/cfgcli"

var apnPattern = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")
var approvedBands = map[string]string{"LTE": "B1,B3,B40", "5GSA": "n1,n3,n40,n78", "5GNSA": "n1,n3,n40,n78"}

func object(path string) map[string]string {
	v := read(cfg, "-G", path)
	out := map[string]string{}
	for _, l := range strings.Split(v, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = clean(v)
		if k == "" || v == "-32768" || v == "4294967295" || v == "NA" || v == "N/A" {
			continue
		}
		out[k] = v
	}
	return out
}

func service(method string, params []any, dest any) bool {
	if params == nil {
		params = []any{}
	}
	payload, e := json.Marshal(map[string]any{"originator": "OAM", "paralist": params})
	if e != nil {
		return false
	}
	s, e := execLocal(12, ubus, "-t", "10", "call", "Nokia.GenericService", method, string(payload))
	if e != nil {
		return false
	}
	var msg struct {
		Result         *int
		FunctionResult json.RawMessage
	}
	if json.Unmarshal([]byte(s), &msg) != nil || msg.Result == nil || *msg.Result != 0 {
		return false
	}
	return dest == nil || json.Unmarshal(msg.FunctionResult, dest) == nil
}
func activeSIM() (string, string) {
	var sim struct{ SIMType, SIMStatus string }
	if !service("GetSIMInfo", nil, &sim) {
		return "", ""
	}
	return clean(sim.SIMType), clean(sim.SIMStatus)
}
func databaseProfiles(current, eid, kind string) ([]Profile, string) {
	const bad = "0x2003"
	if len(eid) != 32 || !strings.EqualFold(kind, "esim") || !digits.MatchString(current) {
		return nil, bad
	}
	e := object(esim)
	if e["Eid"] != eid || e["CurrentUsedProfileICCID"] != current || e["Status"] != "Valid" {
		return nil, bad
	}
	count, err := strconv.Atoi(e["ProfileNumberOfEntries"])
	if err != nil || count < 1 || count > 20 {
		return nil, bad
	}
	var profiles []Profile
	seen := map[string]bool{}
	for i := 1; i <= count; i++ {
		row := object(fmt.Sprintf("%sProfiles.%d.", esim, i))
		id := row["ICCID"]
		if !digits.MatchString(id) || seen[id] {
			return nil, bad
		}
		seen[id] = true
		state := map[string]string{"Enable": "enabled", "Enabled": "enabled", "Disable": "disabled", "Disabled": "disabled"}[row["Status"]]
		if state == "" || (id == current) != (state == "enabled") {
			return nil, bad
		}
		name := row["ProfileNickName"]
		if name == "" {
			name = row["SPN"]
		}
		profiles = append(profiles, Profile{id, name, state})
	}
	if !seen[current] {
		return nil, bad
	}
	return profiles, ""
}
func verifiedProfiles(current, eid, kind string) ([]Profile, string, string, string) {
	p, err := list()
	if err == "" {
		return p, "", "Profile manager", ""
	}
	if err == "0x2003" {
		if rows, problem := databaseProfiles(current, eid, kind); problem == "" {
			return rows, "", "Nokia configuration", err
		}
	}
	return nil, err, "", ""
}

type access struct {
	AccessModeNo         int
	AccessModeBrief      string
	NetworkSlicingEnable *bool
}
type point struct {
	APNInstanceID                                                 int
	AccessPointName, Services, IPv4Address, IPv6Address, WorkMode string
	ConnectionState, IPv4, IPv6                                   bool
	MTUSize                                                       int
}

func points() ([]point, []json.RawMessage) {
	var x struct{ APNList []json.RawMessage }
	if !service("GetAPN", nil, &x) {
		return nil, nil
	}
	rows := []point{}
	for _, raw := range x.APNList {
		var p point
		if json.Unmarshal(raw, &p) != nil || p.APNInstanceID < 1 {
			return nil, nil
		}
		rows = append(rows, p)
	}
	return rows, x.APNList
}

type Signal struct{ Band, Width, PCI, ARFCN, Cell, Station, Area, PLMN, RSRP, RSRQ, RSSI, SNR, CQI, Rank string }

func signals(nr bool) Signal {
	path, channel, id, station := "AttachedLteCellStat.", "DownlinkEarfcn", "ECI", "eNBID"
	if nr {
		path, channel, id, station = "Attached5GCellStat.", "Downlink-NR-ARFCN", "NCI", "gNBID"
	}
	d := object(radio + "X_ALU-COM_" + path)
	if d["Band"] == "" {
		return Signal{}
	}
	if d["Cw0CQI"] == "255" {
		d["Cw0CQI"] = ""
	}
	return Signal{d["Band"], d["Bandwidth"], d["PhysicalCellID"], d[channel], d[id], d[station], d["TAC"], d["MCC"] + d["MNC"], d["RSRPCurrent"], d["RSRQCurrent"], d["RSSICurrent"], d["SNRCurrent"], d["Cw0CQI"], d["RankIndicator"]}
}

type telemetry struct {
	DataSIM, RequestedSIM                                                                                string
	Operator, Status, Tech, Service, Roaming, SIMType, SIMStatus, Combo, PLMN, Temperature, Pump, Netdev string
	Access                                                                                               access
	APNs                                                                                                 []point
	LTE, NR                                                                                              Signal
	Bands, Allowed                                                                                       map[string]string
	Up, Time                                                                                             int64
}

func fileText(path string) string { v, _ := os.ReadFile(path); return strings.TrimSpace(string(v)) }
func defaultNet() string {
	for _, l := range strings.Split(fileText("/proc/net/route"), "\n") {
		f := strings.Fields(l)
		if len(f) > 2 && f[1] == "00000000" && regexp.MustCompile("^rmnet_data[0-9]{1,2}$").MatchString(f[0]) {
			return f[0]
		}
	}
	return ""
}

var last telemetry
var measured time.Time

func sample() telemetry {
	if time.Since(measured) < 3*time.Second {
		return last
	}
	var t telemetry
	var name struct{ Name string }
	service("GetCellularNetworkIdentification", nil, &name)
	t.Operator = clean(name.Name)
	t.SIMType, t.SIMStatus = activeSIM()
	service("GetCellularAccessConfig", nil, &t.Access)
	t.APNs, _ = points()
	r := object(radio)
	c := object(cell)
	t.Status = r["Status"]
	t.Tech = r["CurrentAccessTechnology"]
	t.Service = r["X_ALU-COM_LTESrvStatus"]
	t.Combo = r["X_ALU-COM_BandComboInfo"]
	t.PLMN = r["NetworkInUse"]
	t.Roaming = c["RoamingStatus"]
	t.LTE = signals(false)
	t.NR = signals(true)
	t.Bands = map[string]string{}
	t.Allowed = approvedBands
	for k := range approvedBands {
		t.Bands[k] = c["X_ALU-COM_EnabledBandList"+k]
	}
	t.Netdev = defaultNet()
	t.Time = time.Now().UnixMilli()
	if up, _, ok := strings.Cut(fileText("/proc/uptime"), "."); ok {
		t.Up, _ = strconv.ParseInt(up, 10, 64)
	}
	if fileText("/sys/class/thermal/thermal_zone1/type") == "modem-lte-sub6" {
		if n, e := strconv.Atoi(fileText("/sys/class/thermal/thermal_zone1/temp")); e == nil && n > -40000 && n < 140000 {
			t.Temperature = fmt.Sprintf("%.1f", float64(n)/1000)
		}
	}
	t.Pump = fileText("/sys/module/aod_dbpump/parameters/enable")
	t.RequestedSIM = requestedLine
	t.DataSIM = activeDataLine(t, requestedLine)
	if t.Status != "" {
		measured = time.Now()
		last = t
	}
	return t
}

func safeBands(target, value string) bool {
	allowed, ok := approvedBands[target]
	if !ok || value == "" {
		return false
	}
	selected := []string{}
	for _, band := range strings.Split(allowed, ",") {
		if strings.Contains(","+value+",", ","+band+",") {
			selected = append(selected, band)
		}
	}
	return strings.Join(selected, ",") == value
}

func configure(q Request) Reply { return applyConfig(q, false) }
func applyConfig(q Request, restoring bool) Reply {
	if q.Action == "reboot" && q.Confirm == "REBOOT" {
		if saved(port.pending) {
			return Reply{false, "Finish the USB-C trial before restarting."}
		}
		if _, err := execLocal(8, "/bin/systemctl", "--no-block", "reboot"); err != nil {
			return Reply{false, "The router did not confirm a restart."}
		}
		return Reply{true, "Restart requested. Wait for the LAN to reconnect, then reload the dashboard."}
	}
	failed := Reply{false, "Nokia did not confirm this change. Refresh and check the current settings before retrying."}
	invalid := Reply{false, "Invalid setting or confirmation. No change sent."}
	stale := Reply{false, "The current setting changed or could not be read. Refresh and review it again."}
	if q.Confirm != "APPLY" || q.Value == q.Previous {
		return invalid
	}
	defer func() { measured = time.Time{} }()
	switch q.Action {
	case "mode":
		if q.Value != "1" && q.Value != "2" && q.Value != "3" && q.Value != "4" {
			return invalid
		}
		n, _ := strconv.Atoi(q.Value)
		var m access
		if !service("GetCellularAccessConfig", nil, &m) || m.NetworkSlicingEnable == nil || m.AccessModeNo < 1 || m.AccessModeNo > 4 || strconv.Itoa(m.AccessModeNo) != q.Previous {
			return stale
		}
		if !service("SetCellularAccessConfig", []any{map[string]any{"AccessModeNo": n, "NetworkSlicingEnable": *m.NetworkSlicingEnable}}, nil) {
			return failed
		}
		if !service("GetCellularAccessConfig", nil, &m) || m.AccessModeNo != n {
			return failed
		}
	case "apn":
		if !(restoring && q.Value == "") && (len(q.Value) > 100 || !apnPattern.MatchString(q.Value) || net.ParseIP(q.Value) != nil) {
			return invalid
		}
		rows, raw := points()
		var target map[string]any
		for i, p := range rows {
			if p.APNInstanceID == q.Instance {
				if q.Target == "automatic" && (p.ConnectionState || !strings.EqualFold(strings.TrimSpace(p.Services), "INTERNET")) {
					return stale
				}
				if target != nil || p.AccessPointName != q.Previous || !internet(p.Services) {
					return stale
				}
				if json.Unmarshal(raw[i], &target) != nil {
					return stale
				}
			}
		}
		if target == nil {
			return stale
		}
		// Do not put saved APN credentials into process arguments, or overwrite masked fields.
		for _, k := range []string{"UserName", "Password"} {
			if v := target[k]; v != nil && v != "" {
				return Reply{false, "This APN uses credentials. Use the Nokia administration interface to edit it."}
			}
		}
		target["AccessPointName"] = q.Value
		if !service("ModifyAPN", []any{target}, nil) {
			return failed
		}
		newRows, _ := points()
		verified := false
		for _, p := range newRows {
			if p.APNInstanceID == q.Instance && p.AccessPointName == q.Value {
				verified = true
			}
		}
		if !verified {
			return failed
		}
	case "bands":
		if !safeBands(q.Target, q.Value) || !safeBands(q.Target, q.Previous) {
			return invalid
		}
		key := "X_ALU-COM_EnabledBandList" + q.Target
		c := object(cell)
		if c["X_ALU-COM_BandListSetMode"] != "String_based" || c[key] != q.Previous {
			return stale
		}
		if _, err := execLocal(15, cfg, "-s", cell+key, q.Value); err != nil || object(cell)[key] != q.Value {
			return failed
		}
	default:
		return invalid
	}
	return Reply{true, "Setting verified on the router. Mobile data may take a moment to reconnect."}
}
