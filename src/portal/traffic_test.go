package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestCounters(t *testing.T) {
	v := counters(map[string]string{"BytesReceived": "6795860038", "BytesSent": "751204794"})
	if !v.Valid || v.RX != 6795860038 || v.TX != 751204794 {
		t.Fatal("64-bit counters")
	}
	if counters(map[string]string{"BytesReceived": "0"}).Valid || counters(map[string]string{"BytesReceived": "-1", "BytesSent": "0"}).Valid {
		t.Fatal("bad reading")
	}
}
func TestPhoneLookup(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	execLocal = func(_ int, args ...string) (string, error) { return "ICCID = " + one + "\nMSISDN = 919000000000", nil }
	if mobileNumber("msisdn= +1234567890, spn=x", one) != "+1234567890" || mobileNumber("MSISDN=0", one) != "919000000000" || mobileNumber("msisdn=00000000", two) != "" {
		t.Fatal("MSISDN lookup")
	}
}
func TestSpeedReadOnly(t *testing.T) {
	if os.Getenv("FASTMILE_READ_TEST") != "1" {
		t.Skip()
	}
	a := readTraffic()
	time.Sleep(2 * time.Second)
	b := readTraffic()
	if !a.Valid || !b.Valid || b.Time <= a.Time || b.RX < a.RX || b.TX < a.TX {
		t.Fatal("Nokia counter read failed")
	}
	fmt.Println("Nokia counters over", b.Time-a.Time, "ms. Download bytes", b.RX-a.RX, "upload bytes", b.TX-a.TX)
}
