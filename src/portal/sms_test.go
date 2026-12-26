package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestSMSInbox(t *testing.T) {
	const start = `<X_ALU-COM_SMSs. n="SMSInfo"><PreferSMSMode v="SMSOverIP"/><SMSNumberOfEntries v="2"/>`
	const deleted = `<SMS.1. realstat="deleted" status="deleted"><SmsUnRead v="true"/><SmsMsgContent v="removed"/></SMS.1.>`
	const row = `<SMS.17.><SmsSenderAddress v="Example"/><SmsDateTime v="2026-11-05T10:15:00Z"/><SmsUnRead v="true"/><SmsMsgContent v="&lt;Hello&gt; &amp; नमस्ते &#10;second line"/></SMS.17.>`
	const second = `<SMS.34.><SmsSenderAddress v="Example"/><SmsDateTime v="2026-12-05T10:15:00Z"/><SmsUnRead v="false"/><SmsMsgContent v="newer"/></SMS.34.>`
	const end = `</X_ALU-COM_SMSs.>`
	m, e := parseInbox([]byte(start+deleted+row+second+end), 2)
	if e != nil || len(m) != 2 || m[0].ID != 34 || m[0].Unread || !m[1].Unread || m[1].Body != "<Hello> & नमस्ते \nsecond line" {
		t.Fatal("wrong inbox data")
	}
	stale := strings.Replace(start, `v="2"`, `v="0"`, 1)
	if m, e = parseInbox([]byte(stale+row+second+end), 2); e != nil || len(m) != 2 || m[0].Body != "newer" {
		t.Fatal("stale XML count hid delivered messages")
	}
	if _, e = parseInbox([]byte(stale+row+second+end), 1); e != errInboxChanged {
		t.Fatal("concurrent delivery should trigger a retry")
	}
	empty := stale + deleted + end
	if m, e = parseInbox([]byte(empty), 0); e != nil || m == nil || len(m) != 0 {
		t.Fatal("empty inbox")
	}
	for _, s := range []string{"", start + row + end, start + row + row + end, start + row + second, "<bad/>"} {
		if _, e = parseInbox([]byte(s), 2); e == nil {
			t.Fatal("invalid SMS data treated as valid")
		}
	}
}

func TestSMSReadOnly(t *testing.T) {
	if os.Getenv("FASTMILE_READ_TEST") != "1" {
		t.Skip()
	}
	messages, err := readInbox()
	if err != nil {
		t.Fatal(err)
	}
	unread, withText := 0, 0
	for _, m := range messages {
		if m.Unread {
			unread++
		}
		if m.Body != "" {
			withText++
		}
	}
	fmt.Println("Stored SMS count", len(messages), "unread", unread, "with text", withText)
	resolveSenders(messages)
	matched := 0
	for _, m := range messages {
		if m.Name != "" {
			matched++
		}
	}
	fmt.Println("Messages matching a SIM contact", matched)
}
