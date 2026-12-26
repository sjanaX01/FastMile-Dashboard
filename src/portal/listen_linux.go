package main

import (
	"context"
	"net"
	"syscall"
)

func lanListener() (net.Listener, error) {
	lc := net.ListenConfig{Control: func(network, address string, raw syscall.RawConn) error {
		var sockErr error
		if e := raw.Control(func(fd uintptr) {
			sockErr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, "bridge0")
		}); e != nil {
			return e
		}
		return sockErr
	}}
	return lc.Listen(context.Background(), "tcp4", host)
}
