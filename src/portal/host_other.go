//go:build !linux && !windows

package main

import (
	"errors"
	"net"
)

// Development hosts can test the web application without Nokia hardware.
func lanListener() (net.Listener, error) { return nil, errors.New("router-only binary") }
func readSIMNames(map[string]string) (int, error) { return 0, errors.New("SIM unavailable") }
