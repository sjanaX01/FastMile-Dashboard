package main

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const smsBox = radio + "X_ALU-COM_SMSs."

var errInbox = errors.New("SMS inbox unavailable")
var errInboxChanged = errors.New("SMS inbox changed during read")
var smsTag = regexp.MustCompile("^SMS[.]([1-9][0-9]{0,8})[.]$")

type message struct {
	ID                     int
	Sender, Date, Body     string
	Unread                 bool
	Name, Thread, Revision string
}

type smsValue struct {
	Value string `xml:"v,attr"`
}
type smsRow struct {
	XMLName xml.Name
	Status  string   `xml:"status,attr"`
	Real    string   `xml:"realstat,attr"`
	Sender  smsValue `xml:"SmsSenderAddress"`
	Date    smsValue `xml:"SmsDateTime"`
	Body    smsValue `xml:"SmsMsgContent"`
	Unread  smsValue `xml:"SmsUnRead"`
}

// On AOD311NK the XML count can stay at its default of zero even after
// delivery. Validate the rows against the separately queried live count.
func parseInbox(raw []byte, n int) ([]message, error) {
	var db struct {
		XMLName xml.Name `xml:"X_ALU-COM_SMSs."`
		Rows    []smsRow `xml:",any"`
	}
	if n < 0 || n > 256 || xml.Unmarshal(raw, &db) != nil {
		return nil, errInbox
	}
	messages := make([]message, 0, n)
	seen := map[int]bool{}
	for _, r := range db.Rows {
		tag := smsTag.FindStringSubmatch(r.XMLName.Local)
		if tag == nil || strings.EqualFold(r.Real, "deleted") || strings.EqualFold(r.Status, "deleted") {
			continue
		}
		id, _ := strconv.Atoi(tag[1])
		unread, e := strconv.ParseBool(r.Unread.Value)
		if e != nil || seen[id] || len(messages) >= 256 {
			return nil, errInbox
		}
		seen[id] = true
		sender := r.Sender.Value
		key := senderNumber(sender)
		if key == "" {
			key = "from:" + sender
		}
		if sender == "" {
			key = "unknown:" + strconv.Itoa(id)
		}
		messages = append(messages, message{ID: id, Sender: sender, Date: r.Date.Value, Body: r.Body.Value, Unread: unread, Thread: key})
	}
	if n != len(messages) {
		return nil, errInboxChanged
	}
	sort.Slice(messages, func(i, j int) bool {
		a, b := messages[i], messages[j]
		if a.Date == b.Date {
			return a.ID > b.ID
		}
		return a.Date > b.Date
	})
	revisions := map[string]string{}
	for _, m := range messages {
		revisions[m.Thread] = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%q/%q/%q", revisions[m.Thread], m.ID, m.Sender, m.Date, m.Body))))
	}
	for i := range messages {
		messages[i].Revision = revisions[messages[i].Thread]
	}
	return messages, nil
}

// Update only unread flags in the exact conversation the browser opened.
// If another text arrived, wait for a fresh view before marking it.
func markConversation(q Request, snapshot func() ([]message, error)) Reply {
	failed := Reply{false, "Could not confirm read status. Reopen the conversation to retry."}
	if q.Action != "read" || len(q.Previous) != 64 || q.Target == "" {
		return failed
	}
	rows, e := snapshot()
	if e != nil {
		return failed
	}
	found := false
	limit := time.Now().Add(12 * time.Second)
	for _, m := range rows {
		if m.Thread != q.Target {
			continue
		}
		if m.Revision != q.Previous {
			return Reply{false, "New messages arrived. Open this conversation again to mark them read."}
		}
		found = true
		if !m.Unread {
			continue
		}
		path := smsBox + "SMS." + strconv.Itoa(m.ID) + ".SmsUnRead"
		if time.Now().After(limit) {
			return failed
		}
		if _, e := execLocal(3, cfg, "-s", path, "false"); e != nil {
			return failed
		}
	}
	if !found {
		return failed
	}
	after, e := snapshot()
	if e != nil {
		return failed
	}
	verified := false
	for _, m := range after {
		if m.Thread == q.Target {
			if m.Revision != q.Previous || m.Unread {
				return failed
			}
			verified = true
		}
	}
	if !verified {
		return failed
	}
	return Reply{true, "Read"}
}

func readInbox() ([]message, error) {
	rows, err := inboxSnapshot()
	if err == errInboxChanged {
		// An SMS can arrive between the count and XML reads.
		return inboxSnapshot()
	}
	return rows, err
}

// Nokia duplicates the XML to stderr. Read only stdout and only this subtree.
// Do not use a temporary file or pass the text through the generic config parser.
func inboxSnapshot() ([]message, error) {
	const path = smsBox + "SMSNumberOfEntries"
	key, value, ok := strings.Cut(read(cfg, "-g", path), "=")
	count, err := strconv.Atoi(strings.TrimSpace(value))
	if !ok || strings.TrimSpace(key) != path || err != nil || count < 0 || count > 256 {
		return nil, errInbox
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cfg, "dump", smsBox)
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, errInbox
	}
	const max = 1024 * 1024
	raw, err := io.ReadAll(io.LimitReader(pipe, max+1))
	if len(raw) > max || err != nil {
		cancel()
	}
	if cmd.Wait() != nil || len(raw) > max || err != nil {
		return nil, errInbox
	}
	return parseInbox(raw, count)
}
