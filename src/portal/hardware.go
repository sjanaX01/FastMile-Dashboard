package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const roamSetting = cell + "RoamingEnabled"
const gadget = "/sys/kernel/config/usb_gadget/g1"
const controller = "a600000.dwc3"
const udc = "/sys/class/udc/" + controller
const trialWindow = 90 * time.Second

// Rebind only the existing Nokia Ethernet gadget, never a changed composition.
func networkGadget() bool {
	dirs, err := os.ReadDir(gadget + "/configs")
	if err != nil || len(dirs) != 2 {
		return false
	}
	for _, dir := range dirs {
		folder := gadget + "/configs/" + dir.Name()
		entries, err := os.ReadDir(folder)
		if err != nil {
			return false
		}
		links := 0
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			target, e := os.Readlink(folder + "/" + entry.Name())
			if e != nil || (filepath.Base(target) != "gsi.rndis" && filepath.Base(target) != "gsi.ecm") {
				return false
			}
			links++
		}
		if links != 1 {
			return false
		}
	}
	return true
}
func usbState() string {
	v, err := os.ReadFile(gadget + "/UDC")
	if err != nil || !networkGadget() {
		return ""
	}
	switch strings.TrimSpace(string(v)) {
	case controller:
		return "on"
	case "", "none":
		return "off"
	}
	return ""
}
func setUSB(enable bool) error {
	value, goal := "\n", "off"
	if enable {
		value, goal = controller+"\n", "on"
	}
	state := usbState()
	if state == "" {
		return errors.New("unsupported USB configuration")
	}
	if state == goal {
		return nil
	}
	f, err := os.OpenFile(gadget+"/UDC", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if usbState() != goal {
		return errors.New("USB readback failed")
	}
	return nil
}
func clientLink(ip string) string {
	if net.ParseIP(ip) == nil {
		return "Unknown"
	}
	var n []struct{ Dst, Lladdr string }
	var f []struct{ Ifname, Mac, Master, State string }
	if json.Unmarshal([]byte(read("/sbin/ip", "-j", "-4", "neigh", "show", "dev", "bridge0")), &n) != nil {
		return "Unknown"
	}
	mac := ""
	for _, row := range n {
		if row.Dst == ip {
			if mac != "" && !strings.EqualFold(mac, row.Lladdr) {
				return "Unknown"
			}
			mac = row.Lladdr
		}
	}
	addr, err := net.ParseMAC(mac)
	if err != nil || len(addr) != 6 || addr[0]&1 != 0 || addr.String() == "00:00:00:00:00:00" {
		return "Unknown"
	}
	if json.Unmarshal([]byte(read("/sbin/bridge", "-j", "fdb", "show", "br", "bridge0")), &f) != nil {
		return "Unknown"
	}
	device := ""
	for _, row := range f {
		if row.Master != "bridge0" || !strings.EqualFold(row.Mac, mac) {
			continue
		}
		if row.State == "permanent" || row.Ifname == "" || (device != "" && row.Ifname != device) {
			return "Unknown"
		}
		device = row.Ifname
	}
	switch device {
	case "rndis0", "ecm0":
		return "USB-C"
	case "eth0", "eth0.1999":
		return "Ethernet"
	}
	return "Unknown"
}

// Use the TCP peer's bridge port. A connected cable alone proves nothing.
func directUSB(ip string) bool {
	port.mu.Lock()
	defer port.mu.Unlock()
	return !saved(port.pending) && !saved(port.preference) && usbState() == "on" &&
		fileText(udc+"/state") == "configured" && clientLink(ip) == "USB-C"
}

type hwState struct {
	IPA, IPADetail                                  string
	USB, Link, State, Speed, Roaming, RoamingStatus string
	Persistent, Pending                             bool
	Seconds                                         int
}

func flag(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1":
		return "on"
	case "false", "0":
		return "off"
	}
	return ""
}
func boolSetting(path string) string {
	k, v, ok := strings.Cut(read(cfg, "-g", path), "=")
	if !ok || strings.TrimSpace(k) != path {
		return ""
	}
	return flag(v)
}
func saved(path string) bool     { _, e := os.Stat(path); return e == nil }
func clearMark(path string) bool { e := os.Remove(path); return e == nil || os.IsNotExist(e) }

type usbControl struct {
	mu                  sync.Mutex
	until               time.Time
	timer               *time.Timer
	preference, pending string
	read                func() string
	write               func(bool) error
}

var port = &usbControl{preference: "usb-data.off", pending: "/run/esim-portal.usb-pending", read: usbState, write: setUSB}

func (p *usbControl) snapshot(h *hwState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h.USB = p.read()
	h.Persistent = saved(p.preference)
	h.Pending = saved(p.pending)
	if left := time.Until(p.until); h.Pending && left > 0 {
		h.Seconds = int(left/time.Second) + 1
	}
}
func hardware(ip string) hwState {
	h := hwState{Link: clientLink(ip), State: fileText(udc + "/state"), Speed: fileText(udc + "/current_speed"), Roaming: boolSetting(roamSetting)}
	h.RoamingStatus = object(cell)["RoamingStatus"]
	port.snapshot(&h)
	h.IPA, h.IPADetail = acceleration()
	return h
}
func (p *usbControl) cancelLocked() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.until = time.Time{}
}
func (p *usbControl) restoreLocked() bool {
	p.cancelLocked()
	if !clearMark(p.preference) {
		return false
	}
	if p.write(true) != nil {
		return false
	}
	return clearMark(p.pending)
}
func (p *usbControl) timeout(deadline time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.until != deadline || !saved(p.pending) {
		return
	}
	if !p.restoreLocked() {
		p.until = time.Now().Add(5 * time.Second)
		next := p.until
		p.timer = time.AfterFunc(5*time.Second, func() { p.timeout(next) })
	}
}

// No USB writes at startup unless a user left a recovery or opt-in marker.
func (p *usbControl) startup() {
	if !saved(p.pending) && !saved(p.preference) {
		return
	}
	for attempt := 0; attempt < 50; attempt++ {
		p.mu.Lock()
		recovered := true
		if saved(p.pending) {
			if !p.until.IsZero() {
				p.mu.Unlock()
				return
			}
			recovered = p.restoreLocked()
		} else if saved(p.preference) {
			if p.read() != "on" {
				recovered = false
			} else {
				recovered = p.write(false) == nil
			}
		}
		p.mu.Unlock()
		if recovered {
			return
		}
		time.Sleep(2 * time.Second)
	}
}
func (p *usbControl) change(q Request, link string) Reply {
	p.mu.Lock()
	defer p.mu.Unlock()
	bad := Reply{false, "USB state changed or is unavailable. Refresh and try again."}
	if q.Previous != p.read() || q.Previous == "" {
		return bad
	}
	switch q.Action {
	case "usb":
		if q.Value == "on" && q.Confirm == "APPLY" && (q.Previous == "off" || saved(p.preference) || saved(p.pending)) {
			if p.restoreLocked() {
				return Reply{true, "USB-C data enabled. Reconnect the cable if needed."}
			}
			return Reply{false, "USB could not be restored. Reconnect over Ethernet and check the port."}
		}
		if q.Value != "off" || q.Previous != "on" || q.Confirm != "USB OFF" || saved(p.pending) || saved(p.preference) {
			return bad
		}
		if os.WriteFile(p.pending, []byte("recover\n"), 0600) != nil {
			return bad
		}
		p.until = time.Now().Add(trialWindow)
		deadline := p.until
		p.timer = time.AfterFunc(trialWindow, func() { p.timeout(deadline) })
		if p.write(false) != nil {
			if p.read() == "on" {
				p.cancelLocked()
				clearMark(p.pending)
			}
			return Reply{false, "Could not confirm USB shutoff. Check the current port state."}
		}
		return Reply{true, "USB data is temporarily off. Confirm over Ethernet within 90 seconds to keep it off."}
	case "keepUSBOff":
		if q.Confirm != "KEEP" || q.Previous != "off" || !saved(p.pending) || !time.Now().Before(p.until) {
			return bad
		}
		if link != "Ethernet" {
			return Reply{false, "Reconnect over Ethernet before confirming."}
		}
		if q.Value == "persist" {
			if os.WriteFile(p.preference, []byte("off\n"), 0600) != nil {
				return bad
			}
		} else if q.Value != "until-reboot" {
			return bad
		}
		if !clearMark(p.pending) {
			clearMark(p.preference)
			return bad
		}
		p.cancelLocked()
		if q.Value == "persist" {
			return Reply{true, "USB-C data will remain off after restart."}
		}
		return Reply{true, "USB-C data will stay off until the next router restart."}
	}
	return bad
}
func control(q Request, ip string) Reply {
	if q.Action == "ipa" {
		return switchAcceleration(q)
	}
	if q.Action == "usb" || q.Action == "keepUSBOff" {
		return port.change(q, clientLink(ip))
	}
	const path = roamSetting
	if q.Action != "roaming" || q.Confirm != "APPLY" || (q.Value != "on" && q.Value != "off") || (q.Previous != "off" && q.Previous != "on") || q.Previous == q.Value {
		return Reply{false, "Invalid request. No change sent."}
	}
	if boolSetting(path) != q.Previous {
		return Reply{false, "Setting changed. Refresh before trying again."}
	}
	val := "false"
	if q.Value == "on" {
		val = "true"
	}
	_, err := execLocal(12, cfg, "-s", path, val)
	measured = time.Time{}
	if err != nil || boolSetting(path) != q.Value {
		return Reply{false, "Nokia did not confirm the setting. Check the current value."}
	}
	return Reply{true, "Setting saved and verified on the router."}
}
