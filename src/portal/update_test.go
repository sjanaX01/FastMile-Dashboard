package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func makeMockARMELF() []byte {
	b := make([]byte, 64)
	copy(b[:5], "\x7fELF\x01")
	b[18] = 0x28
	b[19] = 0x00
	return b
}

func makeZip(name string, data []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create(name)
	f.Write(data)
	zw.Close()
	return buf.Bytes()
}

func TestExtractUpdateZip(t *testing.T) {
	elf := makeMockARMELF()
	files, err := extractUpdateFiles(makeZip("FastMile-One/portal", elf))
	if err != nil || !bytes.Equal(files["portal"], elf) {
		t.Fatalf("expected valid zip portal extraction, got err=%v", err)
	}
	if _, err := extractUpdateFiles(makeZip("other.txt", []byte("hello"))); err == nil {
		t.Fatal("expected error for zip without portal or fastmile-one.sh")
	}
	if _, err := extractUpdateFiles(makeZip("portal", []byte("not-elf"))); err == nil {
		t.Fatal("expected error for non-ARM ELF")
	}
	if _, err := extractUpdateFiles([]byte("garbage")); err == nil {
		t.Fatal("expected error for garbage upload")
	}
}
