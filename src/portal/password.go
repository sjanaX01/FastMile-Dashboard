package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const passwordFile = "password.json"
const rounds = 600000

type credential struct {
	Salt      []byte
	Digest    []byte
	Temporary bool
}

func (c credential) needsSetup() bool { return c.Temporary || len(c.Digest) == 0 }

// Caller holds the authentication lock. Keep existing sessions on write failure.
func (a *api) replacePassword(password string) bool {
	next, err := newCredential(password)
	if err != nil || storePassword(a.path, next) != nil {
		return false
	}
	a.cred = next
	clear(a.sessions)
	clear(a.failures)
	return true
}

func validPassword(p string) bool {
	n := utf8.RuneCountInString(p)
	return n >= 6 && n <= 128 && strings.TrimSpace(p) != "" && !strings.ContainsAny(p, "\r\n\x00")
}
func derive(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, rounds, 32)
}
func newCredential(password string) (credential, error) {
	var c credential
	if !validPassword(password) {
		return c, errors.New("invalid password")
	}
	c.Salt = make([]byte, 24)
	rand.Read(c.Salt)
	var err error
	c.Digest, err = derive(password, c.Salt)
	return c, err
}
func (c credential) matches(password string) bool {
	if !validPassword(password) {
		return false
	}
	d, e := derive(password, c.Salt)
	return e == nil && subtle.ConstantTimeCompare(d, c.Digest) == 1
}
func loadPassword(path string) (credential, error) {
	var c credential
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(data, &c) != nil || len(c.Salt) != 24 || len(c.Digest) != 32 {
		return credential{}, errors.New("invalid credential file")
	}
	return c, nil
}
func storePassword(path string, c credential) error {
	folder := filepath.Dir(path)
	f, err := os.CreateTemp(folder, ".password-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(c); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	if dir, e := os.Open(folder); e == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return nil
}
