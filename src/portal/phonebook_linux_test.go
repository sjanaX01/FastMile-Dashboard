package main

import (
	"fmt"
	"os"

	"testing"
)

func TestPBReadOnly(t *testing.T) {
	if os.Getenv("FASTMILE_READ_TEST") != "1" {
		t.Skip()
	}
	count, e := readSIMNames(map[string]string{})
	if e != nil {
		t.Fatal("SIM phonebook read unavailable", count)
	}
	fmt.Println("SIM contacts read successfully, count", count)
}
