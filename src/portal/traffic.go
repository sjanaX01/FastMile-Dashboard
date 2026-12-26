package main

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

func mobileNumber(sim, current string) string {
	valid := func(raw string) string {
		n := match(raw, "^[ \\t]*(\\+?[0-9]{6,15})[ \\t]*$")
		if strings.Trim(n, "+0") == "" || n == "4294967295" {
			return ""
		}
		return n
	}
	if n := valid(match(sim, "(?i)\\bmsisdn[ \\t]*=([^,\\r\\n]*)")); n != "" {
		return n
	}
	if digits.MatchString(current) {
		slot := object(radio + "USIM.")
		if slot["ICCID"] == current {
			return valid(slot["MSISDN"])
		}
	}
	return ""
}

// IPA traffic can bypass the rmnet software interfaces. Nokia's cellular
// service accounts for both software and hardware-forwarded data.
type trafficSample struct {
	Time   int64
	RX, TX uint64
	Valid  bool
}

var trafficCache struct {
	sync.Mutex
	last  time.Time
	value trafficSample
}
var clockStart = time.Now()

func counters(stats map[string]string) trafficSample {
	rx, errRX := strconv.ParseUint(stats["BytesReceived"], 10, 64)
	tx, errTX := strconv.ParseUint(stats["BytesSent"], 10, 64)
	return trafficSample{Time: time.Since(clockStart).Milliseconds(), RX: rx, TX: tx, Valid: errRX == nil && errTX == nil}
}

func readTraffic() trafficSample {
	trafficCache.Lock()
	defer trafficCache.Unlock()
	if time.Since(trafficCache.last) >= 850*time.Millisecond {
		trafficCache.value = counters(object(radio + "Stats."))
		trafficCache.last = time.Now()
	}
	return trafficCache.value
}
