package main

import (
	"crypto/tls"
	"crypto/x509"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCustomLAN(t *testing.T) {
	t.Chdir(t.TempDir())
	oldIP, oldHost := lanIP, host
	defer func() { lanIP, host = oldIP, oldHost }()
	if configureLAN() != nil || host != "192.168.0.1:8080" {
		t.Fatal("legacy default missing")
	}
	for _, addr := range []string{"", "10.0.0.0", "8.8.8.8", "::1", "192.168.2.255", "invalid"} {
		if os.WriteFile("lan.ip", []byte(addr), 0600) != nil || configureLAN() == nil {
			t.Fatalf("invalid address %q", addr)
		}
	}
	if os.WriteFile("lan.ip", []byte("10.20.30.1\n"), 0600) != nil || configureLAN() != nil || host != "10.20.30.1:8080" {
		t.Fatal("custom LAN not loaded")
	}
	if err := certificate(); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair("portal.crt", "portal.key")
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || cert.VerifyHostname("10.20.30.1") != nil || cert.VerifyHostname("192.168.0.1") == nil {
		t.Fatal("certificate address mismatch")
	}
	api := newAPI(credential{}, passwordFile)
	for _, tc := range []struct {
		dest, peer string
		want       int
	}{
		{host, "10.20.30.7", 200},
		{host, "10.20.31.7", 403},
		{host, "192.168.0.7", 403},
		{oldHost, "10.20.30.7", 403},
	} {
		r := httptest.NewRequest("GET", "https://"+tc.dest+"/", nil)
		r.RemoteAddr = tc.peer + ":12345"
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != tc.want || (tc.want == 200 && !strings.Contains(w.Body.String(), "10.20.30.1")) {
			t.Errorf("GET %+v returned %d", tc, w.Code)
		}
	}
}
