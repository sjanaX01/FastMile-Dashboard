package main

import (
	"encoding/binary"
	"strings"
	"unicode"
	"unicode/utf16"
)

func senderNumber(s string) string {
	n := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(s))
	n = strings.TrimPrefix(n, "+")
	if n == "" || strings.Trim(n, "0123456789") != "" {
		return ""
	}
	if len(n) == 14 && strings.HasPrefix(n, "0091") {
		n = n[2:]
	}
	if len(n) == 11 && n[0] == '0' && n[1] >= '6' {
		n = n[1:]
	}
	if len(n) == 10 && n[0] >= '6' {
		n = "91" + n
	}
	return n
}

func decodeContacts(d []byte, session byte, contacts map[string]string, seen map[uint16]bool) bool {
	le := binary.LittleEndian
	if len(d) < 6 || d[2] != session || le.Uint16(d[3:]) != 1 {
		return false
	}
	count := int(d[5])
	d = d[6:]
	for i := 0; i < count; i++ {
		if len(d) < 6 {
			return false
		}
		id := le.Uint16(d)
		if seen[id] || id == 0 {
			return false
		}
		seen[id] = true
		n := int(d[4])
		if len(d) < 6+n {
			return false
		}
		number := senderNumber(string(d[5 : 5+n]))
		size := int(d[5+n])
		d = d[6+n:]
		if size > len(d) || size%2 != 0 {
			return false
		}
		old, match := contacts[number]
		if match && number != "" {
			words := make([]uint16, size/2)
			for j := range words {
				words[j] = le.Uint16(d[j*2:])
			}
			name := strings.TrimSpace(strings.Map(func(r rune) rune {
				if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == 0xffff {
					return -1
				}
				return r
			}, string(utf16.Decode(words))))
			if name != "" {
				if old != "" && old != name {
					contacts[number] = "\x00"
				} else {
					contacts[number] = name
				}
			}
		}
		d = d[size:]
	}
	return len(d) == 0
}

func resolveSenders(rows []message) {
	wanted := map[string]string{}
	for _, m := range rows {
		if n := senderNumber(m.Sender); n != "" {
			wanted[n] = ""
		}
	}
	if len(wanted) == 0 {
		return
	}
	if _, err := readSIMNames(wanted); err != nil {
		return
	}
	for i := range rows {
		if name := wanted[senderNumber(rows[i].Sender)]; name != "\x00" {
			rows[i].Name = name
		}
	}
}
