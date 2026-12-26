package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const one = "8900000000000000001"
const two = "8900000000000000002"
const good = "Get Profiles Info Successfully!\n 2 Profiles Found :\n Profile 1 :\n iccid = " + one + "\n profileState = enabled\n profileName = Example\n Profile 2 :\n iccid = " + two + "\n profileState = disabled\n profileNickname = Other\n"

func TestList(t *testing.T) {
	p, m := listParse(good)
	if len(p) != 2 || m != "" || p[1].Name != "Other" || p[0].State != "enabled" {
		t.Fatal(p, m)
	}
	for _, bad := range []string{"", "Get Profiles Info Fail!\n ErrorCode is 0X2003 => LPA_ERROR_INVALID_SW", strings.Replace(good, "disabled", "unknown", 1), good + "Get Profiles Info Fail!", "Get Profiles Info Successfully!"} {
		if _, err := listParse(bad); err == "" {
			t.Fatal(bad)
		}
	}
	if p, m := listParse("Get Profiles Info Successfully!\n 0 Profiles Found :"); len(p) != 0 || m != "" {
		t.Fatal(p, m)
	}
}
func TestActions(t *testing.T) {
	old := operate
	defer func() { operate = old }()
	calls := ""
	listing := good
	operate = func(op, arg string) (string, error) {
		calls += op
		if op == "G" {
			return "EID = " + strings.Repeat("3", 32), nil
		}
		if op == "L" {
			return listing, nil
		}
		if op == "N" {
			return "Send Pending Notifications Successfully!", nil
		}
		return map[string]string{"R": "Delete", "E": "Enable", "D": "Disable", "I": "Install"}[op] + " Profile Successfully!", nil
	}
	for _, r := range []Request{{Action: "delete", ICCID: one, Confirm: "0001"}, {Action: "enable", ICCID: two, Confirm: "9999"}, {Action: "disable", ICCID: two, Confirm: "0002"}, {Action: "delete", ICCID: "8900000000000000003", Confirm: "0003"}, {Action: "install", Code: "LPA:1$invalid.invalid$hello;id", Confirm: "INSTALL"}, {Action: "shell"}} {
		if act(r).OK {
			t.Fatal("allowed unsafe operation")
		}
	}
	if strings.Trim(calls, "L") != "" {
		t.Fatal(calls)
	}
	calls = ""
	for _, r := range []Request{{Action: "enable", ICCID: two, Confirm: "0002"}, {Action: "disable", ICCID: one, Confirm: "0001"}, {Action: "delete", ICCID: two, Confirm: "0002"}, {Action: "install", Target: strings.Repeat("3", 32), Code: "LPA:1$test.example$ABC-123", Confirm: "INSTALL"}} {
		if !act(r).OK {
			t.Fatal("did not handle", r.Action)
		}
	}
	if calls != "LENLDNLRNGLIN" {
		t.Fatal(calls)
	}
	listing = "Get Profiles Info Fail! ErrorCode is 0X2003"
	calls = ""
	if act(Request{Action: "enable", ICCID: two, Confirm: "0002"}).OK || calls != "LG" {
		t.Fatal("failed to block")
	}
}
func TestPasswordLength(t *testing.T) {
	for _, n := range []int{5, 6, 12, 128, 129} {
		if validPassword(strings.Repeat("é", n)) != (n >= 6 && n <= 128) {
			t.Errorf("unexpected result for %d characters", n)
		}
	}
}
func TestAuth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password.json")
	a := newAPI(credential{}, path)
	run := func(path, origin, body string, c *http.Cookie, ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://"+host+"/api/"+path, strings.NewReader(body))
		r.RemoteAddr = ip + ":3000"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Portal", "1")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	origin := "https://" + host
	ip := "192.168.0.4"
	if run("session", origin, "{}", nil, ip).Code != 204 {
		t.Fatal("LAN session should open directly without password")
	}
	if run("session", origin, "{}", nil, "10.0.0.5").Code != 403 {
		t.Fatal("non-LAN peer must be rejected")
	}
	if run("session", "https://wrong.example", "{}", nil, ip).Code != 403 {
		t.Fatal("wrong origin must be rejected")
	}
	if run("logout", origin, "{}", nil, ip).Code != 204 {
		t.Fatal("logout should return 204")
	}
	if run("login", origin, `{"Key":"mock01"}`, nil, ip).Code != 400 {
		t.Fatal("malformed request should still return 400")
	}
}
