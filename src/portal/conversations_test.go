package main

import (
	"strings"
	"testing"
)

func TestReadOnlyOpenedConversation(t *testing.T) {
	old := execLocal
	defer func() { execLocal = old }()
	rev := strings.Repeat("a", 64)
	rows := []message{{ID: 3, Thread: "A", Revision: rev, Unread: true}, {ID: 22, Thread: "A", Revision: rev}, {ID: 8, Thread: "B", Revision: rev, Unread: true}}
	get := func() ([]message, error) { return rows, nil }
	calls := 0
	execLocal = func(_ int, args ...string) (string, error) {
		calls++
		if len(args) != 4 || args[0] != cfg || args[1] != "-s" || args[2] != smsBox+"SMS.3.SmsUnRead" || args[3] != "false" {
			t.Fatal("unexpected SMS write")
		}
		rows[0].Unread = false
		return "", nil
	}
	q := Request{Action: "read", Target: "A", Previous: strings.Repeat("b", 64)}
	if markConversation(q, get).OK || calls != 0 {
		t.Fatal("stale view marked read")
	}
	q.Previous = rev
	if !markConversation(q, get).OK || calls != 1 || !rows[2].Unread || rows[0].Unread {
		t.Fatal("wrong conversation")
	}
	if !markConversation(q, get).OK || calls != 1 {
		t.Fatal("repeated read")
	}
}

func TestSIMContacts(t *testing.T) {
	n := senderNumber("+91 90000 00001")
	if n != senderNumber("09000000001") || n != senderNumber("9000000001") || senderNumber("AD-9000000001") != "" {
		t.Fatal("number match")
	}
	contacts := map[string]string{n: ""}
	data := []byte{1, 0, 6, 1, 0, 1, 7, 0, 1, 1, 10}
	data = append(data, []byte("9000000001")...)
	data = append(data, 6, 'J', 0, 'a', 0, 'y', 0)
	if !decodeContacts(data, 6, contacts, map[uint16]bool{}) || contacts[n] != "Jay" {
		t.Fatal("phonebook decode")
	}
	data[len(data)-2] = 'n'
	if !decodeContacts(data, 6, contacts, map[uint16]bool{}) || contacts[n] != "\x00" {
		t.Fatal("ambiguous contact")
	}
	for i := 0; i < len(data); i++ {
		if decodeContacts(data[:i], 6, contacts, map[uint16]bool{}) {
			t.Fatal("truncated contact")
		}
	}
}
