package main

import (
	"bytes"
	"crypto/tls"
	"io"
	"os"
	"strings"
	"testing"
)

func TestAutomaticPolicy(t *testing.T) {
	for _, c := range []struct {
		spn, operator, old, kind string
		up                       bool
		want                     string
	}{
		{"Jio", "Jio", "working", "INTERNET", true, ""},
		{"Jio", "Jio", "old", "TR069,INTERNET", false, ""},
		{"Jio", "Jio", "old", "IMS", false, ""},
		{"Jio", "Jio", "old", "INTERNET", false, "jionet"},
		{"Airtel", "Airtel", "airtelfwamdu.com", "INTERNET", false, ""},
		{"BSNL", "BSNL", "other", "INTERNET", false, "bsnlnet"},
		{"Vi", "Vi", "other", "INTERNET", false, "www"},
		{"Jio", "Airtel", "other", "INTERNET", false, ""},
		{"", "Jio", "old", "INTERNET", false, ""},
	} {
		p := point{APNInstanceID: 1, Services: c.kind, AccessPointName: c.old, ConnectionState: c.up}
		if _, v, _ := candidate([]point{p}, c.spn, c.operator, "Valid"); v != c.want {
			t.Fatalf("%+v got %q", c, v)
		}
		if _, v, _ := candidate([]point{p, p}, c.spn, c.operator, "Valid"); v != "" {
			t.Fatal("ambiguous profiles")
		}
		if _, v, _ := candidate([]point{p}, c.spn, c.operator, "Invalid"); v != "" {
			t.Fatal("SIM not ready")
		}
	}
}
func loginOutput(t *testing.T, action string) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	err = cli([]string{action})
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil || !strings.HasPrefix(string(out), "Dashboard password ") {
		t.Fatal("missing password result")
	}
	return strings.TrimSpace(strings.TrimPrefix(string(out), "Dashboard password "))
}

func TestOneSetup(t *testing.T) {
	t.Chdir(t.TempDir())
	if e := certificate(); e != nil {
		t.Fatal(e)
	}
	first, _ := os.ReadFile("portal.key")
	if e := certificate(); e != nil {
		t.Fatal(e)
	}
	second, _ := os.ReadFile("portal.key")
	if !bytes.Equal(first, second) {
		t.Fatal("key replaced")
	}
	if _, e := tls.LoadX509KeyPair("portal.crt", "portal.key"); e != nil {
		t.Fatal(e)
	}
	initial := loginOutput(t, "init-password")
	before, e := loadPassword(passwordFile)
	if e != nil || before.needsSetup() || !before.matches(initial) {
		t.Fatal("no initial login")
	}
	if loginOutput(t, "init-password") != "unchanged (existing account)" {
		t.Fatal("missing existing account message")
	}
	after, _ := loadPassword(passwordFile)
	if !bytes.Equal(before.Digest, after.Digest) {
		t.Fatal("overwritten credential")
	}
	replacement := loginOutput(t, "reset-password")
	after, _ = loadPassword(passwordFile)
	if bytes.Equal(before.Digest, after.Digest) || !after.matches(replacement) || after.matches(initial) {
		t.Fatal("no rotation")
	}
	if e = os.WriteFile(passwordFile, []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if newLogin(false) == nil {
		t.Fatal("invalid existing password silently replaced")
	}
}
