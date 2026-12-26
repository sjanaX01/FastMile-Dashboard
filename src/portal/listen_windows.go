package main

import (
	"errors"
	"net"
)

func lanListener() (net.Listener, error) { return nil, errors.New("Router-only binary") }
