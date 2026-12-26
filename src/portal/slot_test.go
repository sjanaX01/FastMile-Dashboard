package main

import (
	"strings"
	"testing"
)

func TestSlotAndInstall(t *testing.T) {
	defer func() { requestedLine = "" }()
	old, op, sw, delay := execLocal, operate, selectSlot, settleSlot
	defer func() { execLocal, operate, selectSlot, settleSlot = old, op, sw, delay }()
	eid := strings.Repeat("8", 32)
	mapped := "USIM"
	calls := 0
	selectSlot = func(target string) bool { calls++; mapped = target; return true }
	settleSlot = func() {}
	execLocal = func(_ int, a ...string) (string, error) {
		switch a[0] {
		case cfg:
			return "Eid = " + eid, nil
		case ubus:
			return "{\"result\":0,\"FunctionResult\":{\"SIMType\":\"USIM\",\"SIMStatus\":\"Valid\"}}", nil
		default:
			return "Adaptive", nil
		}
	}
	installs := 0
	failure := "0X2003"
	operate = func(action, arg string) (string, error) {
		switch action {
		case "G":
			if mapped == "ESIM" {
				return "EID = " + eid, nil
			}
		case "L":
			return "Get Profiles Info Fail! ErrorCode is " + failure, nil
		case "I":
			installs++
			return "Install Profile Successfully!", nil
		case "N":
			return "Send Pending Notifications Successfully!", nil
		default:
			t.Fatal("unexpected profile operation")
		}
		return "", nil
	}
	add := Request{Action: "install", Target: eid, Confirm: "INSTALL", Code: "LPA:1$test.example$ABC-123"}
	if act(add).OK || act(Request{Action: "slot", Target: "ESIM"}).OK || act(Request{Action: "slot", Target: "OTHER", Confirm: "SWITCH"}).OK || calls != 0 {
		t.Fatal("invalid request accepted")
	}
	if !act(Request{Action: "slot", Target: "ESIM", Confirm: "SWITCH"}).OK || !act(add).OK || installs != 1 {
		t.Fatal("download-only path failed")
	}
	failure = "0X2008"
	if act(add).OK {
		t.Fatal("reader error ignored")
	}
	add.Target = strings.Repeat("9", 32)
	if act(add).OK || installs != 1 {
		t.Fatal("EID mismatch ignored")
	}
	if !act(Request{Action: "slot", Target: "USIM", Confirm: "SWITCH"}).OK || mapped != "USIM" || calls != 2 {
		t.Fatal("restore failed")
	}
}

func TestMobileDataLine(t *testing.T) {
	s := telemetry{Status: "Up", SIMType: "USIM", SIMStatus: "Valid", APNs: []point{{ConnectionState: true, Services: "INTERNET,TR069"}}}
	if activeDataLine(s, "") != "USIM" || activeDataLine(s, "ESIM") != "" {
		t.Fatal("stale line shown")
	}
	s.SIMType = "eSIM"
	if activeDataLine(s, "ESIM") != "ESIM" {
		t.Fatal("missing embedded data")
	}
	s.APNs[0].Services = "TR069"
	if activeDataLine(s, "ESIM") != "" {
		t.Fatal("management only")
	}
	s.APNs[0].Services = "INTERNET"
	s.APNs[0].ConnectionState = false
	if activeDataLine(s, "ESIM") != "" {
		t.Fatal("data disconnected")
	}
}
