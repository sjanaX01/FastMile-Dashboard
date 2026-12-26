package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSettings(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	mode := 1
	apn := "sample.net"
	bands := "n1,n3,n40,n78"
	changed := 0
	execLocal = func(_ int, args ...string) (string, error) {
		if args[0] == cfg {
			if args[1] == "-s" {
				changed++
				bands = args[3]
				return "", nil
			}
			return "X_ALU-COM_BandListSetMode = String_based\nX_ALU-COM_EnabledBandList5GSA = " + bands, nil
		}
		var obj struct{ Paralist []map[string]any }
		if json.Unmarshal([]byte(args[6]), &obj) != nil {
			t.Fatal("bad parameters")
		}
		switch args[5] {
		case "GetCellularAccessConfig":
			return fmt.Sprintf("{\"result\":0,\"FunctionResult\":{\"AccessModeNo\":%d,\"NetworkSlicingEnable\":true}}", mode), nil
		case "SetCellularAccessConfig":
			p := obj.Paralist[0]
			if p["NetworkSlicingEnable"] != true {
				t.Fatal("slicing reset")
			}
			mode = int(p["AccessModeNo"].(float64))
			changed++
		case "GetAPN":
			return fmt.Sprintf("{\"result\":0,\"FunctionResult\":{\"APNList\":[{\"APNInstanceID\":1,\"Services\":\"TR069,INTERNET\",\"VLANID\":1999,\"AccessPointName\":\"%s\"}]}}", apn), nil
		case "ModifyAPN":
			p := obj.Paralist[0]
			if p["VLANID"] != float64(1999) {
				t.Fatal("lost VLAN")
			}
			apn = p["AccessPointName"].(string)
			changed++
		default:
			t.Fatal("unexpected operation")
		}
		return "{\"result\":0}", nil
	}
	for _, v := range []string{"", "-bad", "x..x", "a;reboot", "1.1.1.1", "x\\n", "x$y", strings.Repeat("x", 64)} {
		if configure(Request{Action: "apn", Value: v, Instance: 1, Previous: apn, Confirm: "APPLY"}).OK {
			t.Fatal(v)
		}
	}
	for _, q := range []Request{{Action: "bands", Target: "5GSA", Value: "n28", Previous: bands}, {Action: "mode", Value: "3", Previous: "2"}, {Action: "mode", Value: "13", Previous: "1"}, {Action: "apn", Value: "jionet", Previous: apn, Instance: 2}, {Action: "reboot"}} {
		q.Confirm = "APPLY"
		if configure(q).OK {
			t.Fatal("unexpected write")
		}
	}
	if changed != 0 {
		t.Fatal("writes before validation")
	}
	for _, n := range []int{3, 2, 4, 1} {
		if !configure(Request{Action: "mode", Value: strconv.Itoa(n), Previous: strconv.Itoa(mode), Confirm: "APPLY"}).OK || mode != n {
			t.Fatal("mode")
		}
	}
	for _, s := range []string{"jionet", "www", "airtelgprs.com", "bsnlnet", "airtelfwamdu.com"} {
		if !configure(Request{Action: "apn", Value: s, Previous: apn, Instance: 1, Confirm: "APPLY"}).OK || apn != s {
			t.Fatal("apn")
		}
	}
	if !configure(Request{Action: "bands", Target: "5GSA", Value: "n78", Previous: bands, Confirm: "APPLY"}).OK || bands != "n78" {
		t.Fatal("band lock")
	}
}
func TestProfilesDB(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	eid := strings.Repeat("3", 32)
	execLocal = func(_ int, args ...string) (string, error) {
		if args[2] == esim {
			return "Eid = " + eid + "\nCurrentUsedProfileICCID = " + one + "\nStatus = Valid\nProfileNumberOfEntries = 1", nil
		}
		return "ICCID = " + one + "\nStatus = Enable\nAcCode = private", nil
	}
	if rows, e := databaseProfiles(one, eid, "eSIM"); e != "" || len(rows) != 1 || rows[0].State != "enabled" {
		t.Fatal("matching profile")
	}
	if _, e := databaseProfiles(two, eid, "eSIM"); e == "" {
		t.Fatal("mismatched SIM")
	}
	if _, e := databaseProfiles(one, eid, "USIM"); e == "" {
		t.Fatal("wrong slot")
	}
}
func TestRouterReadOnly(t *testing.T) {
	if os.Getenv("FASTMILE_READ_TEST") != "1" {
		t.Skip()
	}
	start := time.Now()
	s := sample()
	fmt.Println("Connected mobile data SIM", s.DataSIM)
	fmt.Println("Sample time", time.Since(start), "mode", s.Access.AccessModeNo, "tech", s.Tech, "operator", s.Operator, "status", s.Status, "SIM", s.SIMType, s.SIMStatus, "band", s.LTE.Band, s.NR.Band, "RSRP", s.LTE.RSRP, s.NR.RSRP, "APNs", len(s.APNs))
	info := getInfo()
	fmt.Println("Profile count", len(info.Profiles), "matched source", info.ProfileSource, "error", info.Error, "LPA warning", info.ProfileWarning, "EID length", len(info.EID), "ICCID length", len(info.ICCID), "number available", info.Phone != "")
	if s.Status == "" || len(s.APNs) == 0 || s.Access.AccessModeNo == 0 || !digits.MatchString(info.ICCID) || info.SIMStatus != "Valid" {
		t.Fatal("Missing live data")
	}
	if strings.EqualFold(info.SIMType, "eSIM") && (info.Error != "" || len(info.EID) != 32) {
		t.Fatal("Active eSIM could not be verified")
	}
	if info.SIMType == "USIM" && info.Error != "" && (len(info.Profiles) > 0 || info.ProfileSource != "") {
		t.Fatal("Unexpected unverified eSIM profiles")
	}
}
