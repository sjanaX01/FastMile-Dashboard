package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestUSBTrial(t *testing.T) {
	dir := t.TempDir()
	current := "on"
	p := usbControl{preference: filepath.Join(dir, "usb-data.off"), pending: filepath.Join(dir, "pending"), read: func() string { return current }, write: func(on bool) error {
		current = "off"
		if on {
			current = "on"
		}
		return nil
	}}
	defer func() { p.mu.Lock(); p.cancelLocked(); p.mu.Unlock() }()
	trial := Request{Action: "usb", Previous: "on", Value: "off", Confirm: "USB OFF"}
	keep := Request{Action: "keepUSBOff", Previous: "off", Value: "persist", Confirm: "KEEP"}
	enable := Request{Action: "usb", Previous: "off", Value: "on", Confirm: "APPLY"}
	if p.change(Request{Action: "usb", Previous: "on", Value: "off", Confirm: "APPLY"}, "Ethernet").OK || current != "on" {
		t.Fatal("weak confirmation")
	}
	if !p.change(trial, "USB-C").OK || current != "off" || !saved(p.pending) {
		t.Fatal("start trial")
	}
	if p.change(keep, "USB-C").OK || p.change(keep, "Unknown").OK {
		t.Fatal("unverified connection")
	}
	p.timeout(p.until)
	if current != "on" || saved(p.pending) || saved(p.preference) {
		t.Fatal("rollback failed")
	}
	if !p.change(trial, "USB-C").OK || !p.change(keep, "Ethernet").OK || current != "off" || !saved(p.preference) {
		t.Fatal("keep")
	}
	current = "on"
	p.startup()
	if current != "off" {
		t.Fatal("startup persistence")
	}
	if !p.change(enable, "Ethernet").OK || current != "on" || saved(p.preference) {
		t.Fatal("enable")
	}
	keep.Value = "until-reboot"
	if !p.change(trial, "Ethernet").OK || !p.change(keep, "Ethernet").OK || saved(p.pending) || saved(p.preference) {
		t.Fatal("session only")
	}
	current = "on"
	p.startup()
	if current != "on" {
		t.Fatal("unrequested startup change")
	}
	current = "off"
	os.WriteFile(p.pending, []byte("recover"), 0600)
	p.startup()
	if current != "on" || saved(p.pending) {
		t.Fatal("service restart recovery")
	}
}
func TestSwitches(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	flags := map[string]string{roamSetting: "true"}
	writes := 0
	execLocal = func(n int, args ...string) (string, error) {
		if args[0] == "/bin/systemctl" && args[1] == "--no-block" && args[2] == "reboot" {
			writes++
			return "", nil
		}
		if args[0] != cfg || flags[args[2]] == "" {
			t.Fatal(args)
		}
		if args[1] == "-s" {
			flags[args[2]] = args[3]
			writes++
			return "", nil
		}
		return args[2] + "=" + flags[args[2]], nil
	}
	for _, name := range []string{"roaming"} {
		q := Request{Action: name, Confirm: "APPLY", Previous: "on", Value: "off"}
		if !control(q, "").OK || control(q, "").OK {
			t.Fatal(name)
		}
		q.Value = "on"
		q.Previous = "off"
		if !control(q, "").OK {
			t.Fatal(name)
		}
	}
	if control(Request{Action: "led", Confirm: "APPLY", Value: "on", Previous: "off"}, "").OK {
		t.Fatal("unknown operation")
	}
	if configure(Request{Action: "reboot", Confirm: "APPLY"}).OK || writes != 2 {
		t.Fatal("unexpected reboot")
	}
	if !configure(Request{Action: "reboot", Confirm: "REBOOT"}).OK || writes != 3 {
		t.Fatal("reboot mock")
	}
}
func TestHardwareReadOnly(t *testing.T) {
	if os.Getenv("FASTMILE_READ_TEST") != "1" {
		t.Skip()
	}
	h := hardware(os.Getenv("DASHBOARD_CLIENT_IP"))
	fmt.Println("Hardware readings", h)
	fmt.Println("USB reset eligible", directUSB(os.Getenv("DASHBOARD_CLIENT_IP")))
	if h.USB == "" || h.Roaming == "" || h.Link == "Unknown" {
		t.Fatal("Hardware state missing")
	}
}

func TestClientLink(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	var fdb string
	execLocal = func(n int, args ...string) (string, error) {
		if args[0] == "/sbin/ip" {
			return `[{"dst":"192.168.0.9","lladdr":"02:00:00:00:00:09"}]`, nil
		}
		return fdb, nil
	}
	row := func(name string) string {
		return fmt.Sprintf(`{"mac":"02:00:00:00:00:09","master":"bridge0","ifname":"%s"}`, name)
	}
	for data, want := range map[string]string{row("eth0"): "Ethernet", row("rndis0"): "USB-C", row("ecm0"): "USB-C", row("wlan0"): "Unknown", row("eth0") + "," + row("rndis0"): "Unknown", "": "Unknown"} {
		fdb = "[" + data + "]"
		if got := clientLink("192.168.0.9"); got != want || clientLink("192.168.0.10") != "Unknown" {
			t.Fatal(got, want)
		}
	}
}
