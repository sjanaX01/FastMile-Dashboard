package main

import (
	"os"
	"strings"
	"time"
)

// The selection cached by GetSIMInfo can lag a live slot change.
// A successful EID query is independent evidence of reader access.
func readerID() string {
	out, err := operate("G", "")
	if err != nil {
		return ""
	}
	return match(out, "(?im)^\\s*EID\\s*=\\s*([0-9]{32})\\b")
}
func savedEID() string {
	return match(object(esim)["Eid"], "^([0-9]{32})$")
}

func mapSlot(target string) bool {
	const logPath = "/tmp/slotSwitchOutput.log"
	id := map[string]string{"USIM": "1", "ESIM": "2"}[target]
	if id == "" {
		return false
	}
	before, _ := os.Lstat(logPath)
	if before != nil && !before.Mode().IsRegular() {
		return false
	}
	_, err := execLocal(20, "/bin/slotSwitch", "1", id)
	after, e := os.Lstat(logPath)
	if err != nil || e != nil || !after.Mode().IsRegular() || after.Size() > 8192 {
		return false
	}
	if before != nil && os.SameFile(before, after) && before.ModTime() == after.ModTime() && before.Size() == after.Size() {
		return false
	}
	s := fileText(logPath)
	return strings.Contains(s, "slot switch to "+target+" successfully!") && !strings.Contains(strings.ToLower(s), "fail")
}

var selectSlot = mapSlot
var settleSlot = func() { time.Sleep(6 * time.Second) }

// Protected by the API modem gate. A slot mapping is not proof of a data session.
var requestedLine string

func activeDataLine(t telemetry, requested string) string {
	kind := strings.ToUpper(t.SIMType)
	if (kind != "USIM" && kind != "ESIM") || t.Status != "Up" || t.SIMStatus != "Valid" || (requested != "" && requested != kind) {
		return ""
	}
	for _, p := range t.APNs {
		if p.ConnectionState && strings.Contains(strings.ToUpper(p.Services), "INTERNET") {
			return kind
		}
	}
	return ""
}

func changeSlot(q Request) Reply {
	if q.Confirm != "SWITCH" || (q.Target != "USIM" && q.Target != "ESIM") || saved(port.pending) {
		return Reply{false, "Confirm the SIM change and finish any USB-C trial first."}
	}
	if q.Target == "ESIM" && read("/usr/bin/get_intsetting", "SIMConfig") != "Adaptive" {
		return Reply{false, "Adaptive SIM selection is unavailable."}
	}
	defer func() { measured = time.Time{} }()
	if !selectSlot(q.Target) {
		requestedLine = "unknown"
		return Reply{false, "Nokia did not confirm the slot change. Refresh, or select Physical SIM to restore it."}
	}
	requestedLine = q.Target
	settleSlot()
	id := readerID()
	if q.Target == "ESIM" {
		if id == "" {
			return Reply{false, "Nokia selected the embedded slot but the chip has not responded. Refresh or switch back to Physical SIM."}
		}
		return Reply{true, "Embedded chip detected. Check mobile service before using a carrier code. Select Physical SIM to return."}
	}
	kind, status := activeSIM()
	if id != "" || kind != "USIM" || status != "Valid" {
		return Reply{false, "Nokia selected the physical slot. SIM readiness is unconfirmed. Wait a moment and refresh."}
	}
	return Reply{true, "Physical SIM detected. Mobile data may take a moment to reconnect."}
}
