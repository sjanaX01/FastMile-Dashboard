package main

import (
	"strings"
	"testing"
)

func TestParseCPUAndStats(t *testing.T) {
	info := "processor\t: 0\nmodel name\t: ARMv7 Processor rev 5 (v7l)\nHardware\t: Qualcomm Technologies, Inc. SDXLEMUR\n"
	proc, board := parseCPUInfo(info)
	if proc != "ARMv7 Processor rev 5 (v7l)" || !strings.Contains(board, "SDXLEMUR") {
		t.Fatal(proc, board)
	}
	p := parseStatLines("cpu  100 0 100 200 0 0 0\ncpu0 100 0 100 200 0 0 0\n")
	c := parseStatLines("cpu  150 0 100 250 0 0 0\ncpu0 150 0 100 250 0 0 0\n")
	cores := computeCoreUsage(p, c)
	if len(cores) != 1 || cores[0].Name != "Core 0" || cores[0].Percent != 50 {
		t.Fatal(cores)
	}
}

func TestParseMeminfo(t *testing.T) {
	m := "MemTotal: 200000 kB\nMemFree: 50000 kB\nMemAvailable: 120000 kB\nBuffers: 10000 kB\nCached: 40000 kB\nSwapTotal: 100000 kB\nSwapFree: 75000 kB\n"
	total, used, avail, cached, buffers, st, su := parseMeminfo(m)
	if total != 200000*1024 || used != 80000*1024 || avail != 120000*1024 || cached != 40000*1024 || buffers != 10000*1024 || st != 100000*1024 || su != 25000*1024 {
		t.Fatal(total, used, avail, cached, buffers, st, su)
	}
}

func TestParseDFAndPSAndTail(t *testing.T) {
	df := "Filesystem 1K-blocks Used Available Use% Mounted on\n/dev/ubi2_0 31248 19032 12216 61% /usrdata\nubi29:configs 8392 2316 5584 29% /configs\ntmpfs 110648 2092 108556 2% /tmp\n"
	st := parseDFOutput(df)
	if len(st) != 3 || st[0].Used != 19032*1024 || st[2].Total != 110648*1024 {
		t.Fatal(st)
	}
	if parseRootFS("/dev/root / squashfs ro 0 0\n") != "squashfs" {
		t.Fatal("bad rootfs")
	}
	ps := parsePSOutput("  PID COMMAND %CPU %MEM\n 100 ps 99.0 0.5\n 7803 aod_dbpump 5.0 0.1\n")
	if len(ps) != 1 || ps[0].Command != "aod_dbpump" {
		t.Fatal(ps)
	}
	txt, n := tailLines("a\nb\nc\nd\n", 2, 100)
	if txt != "c\nd" || n != 2 {
		t.Fatal(txt, n)
	}
}
