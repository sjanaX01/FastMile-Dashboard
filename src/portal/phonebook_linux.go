package main

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Linux QRTR, QMI PBM (service 12), global slot 1 or primary session, ADN only.
// Only the two fixed read requests are supported. No modem writes or subscriptions.
type pbSocket int

const afQRTR = 42

var errPB = errors.New("SIM phonebook unavailable")

func openPB() (pbSocket, error) {
	out, err := execLocal(2, "/usr/bin/qrtr-lookup")
	if err != nil {
		return -1, errPB
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || f[0] != "12" || f[1] != "1" || f[2] != "0" || f[5] != "Phonebook" {
			continue
		}
		node, e := strconv.ParseUint(f[3], 10, 32)
		port, p := strconv.ParseUint(f[4], 10, 32)
		if e != nil || p != nil || node == 0 || port == 0 {
			continue
		}
		addr := struct {
			Family, Pad uint16
			Node, Port  uint32
		}{afQRTR, 0, uint32(node), uint32(port)}
		fd, e := syscall.Socket(afQRTR, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
		if e != nil {
			return -1, errPB
		}
		_, _, errno := syscall.Syscall(syscall.SYS_CONNECT, uintptr(fd), uintptr(unsafe.Pointer(&addr)), unsafe.Sizeof(addr))
		tv := syscall.NsecToTimeval(int64(1200 * time.Millisecond))
		if errno != 0 || syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv) != nil || syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_SNDTIMEO, &tv) != nil {
			syscall.Close(fd)
			return -1, errPB
		}
		return pbSocket(fd), nil
	}
	return -1, errPB
}
func (fd pbSocket) close() { syscall.Close(int(fd)) }
func (fd pbSocket) receive(id uint16) (bool, []byte, error) {
	buf := make([]byte, 8192)
	n, err := syscall.Read(int(fd), buf)
	le := binary.LittleEndian
	if err != nil || n < 7 || le.Uint16(buf[3:]) != id || int(le.Uint16(buf[5:])) != n-7 {
		return false, nil, errPB
	}
	ind := buf[0] == 4
	if !ind && (buf[0] != 2 || le.Uint16(buf[1:]) != id) {
		return false, nil, errPB
	}
	ok := ind
	var data []byte
	for b := buf[7:n]; len(b) > 0; {
		if len(b) < 3 {
			return false, nil, errPB
		}
		l := int(le.Uint16(b[1:]))
		if l > len(b)-3 {
			return false, nil, errPB
		}
		v := b[3 : 3+l]
		if b[0] == 2 && !ind {
			ok = len(v) == 4 && le.Uint32(v) == 0
		}
		if (ind && b[0] == 1) || (!ind && b[0] == 16) {
			data = v
		}
		b = b[3+l:]
	}
	if !ok {
		return false, nil, errPB
	}
	return ind, data, nil
}
func (fd pbSocket) capacity() (byte, int, int, error) {
	// The FastMile maps the active SIM to logical slot 1. Most USIMs expose
	// global ADN there (session 6), some expose it in the primary session.
	for _, session := range []byte{6, 0} {
		if _, err := syscall.Write(int(fd), []byte{0, 2, 0, 2, 0, 6, 0, 1, 3, 0, session, 1, 0}); err != nil {
			break
		}
		ind, d, err := fd.receive(2)
		if err != nil || ind || len(d) < 9 || d[0] != session || binary.LittleEndian.Uint16(d[1:]) != 1 {
			continue
		}
		used, max := int(binary.LittleEndian.Uint16(d[3:])), int(binary.LittleEndian.Uint16(d[5:]))
		if used <= max && max <= 4096 {
			return session, used, max, nil
		}
	}
	return 0, 0, 0, errPB
}

func readSIMNames(contacts map[string]string) (int, error) {
	fd, e := openPB()
	if e != nil {
		return 0, e
	}
	defer fd.close()
	session, used, max, e := fd.capacity()
	if e != nil || used == 0 {
		return 0, e
	}
	// PBM Read Records (ADN). Only retain names for existing SMS senders.
	q := []byte{0, 4, 0, 4, 0, 10, 0, 1, 7, 0, session, 1, 0, 1, 0, byte(max), byte(max >> 8)}
	if _, e = syscall.Write(int(fd), q); e != nil {
		return 0, errPB
	}
	seen := map[uint16]bool{}
	deadline := time.Now().Add(2 * time.Second)
	ack := false
	for time.Now().Before(deadline) {
		ind, d, e := fd.receive(4)
		if e != nil {
			return len(seen), errPB
		}
		if ind {
			if !decodeContacts(d, session, contacts, seen) {
				return len(seen), errPB
			}
		} else {
			ack = true
			if len(d) == 2 && int(binary.LittleEndian.Uint16(d)) != used {
				return len(seen), errPB
			}
		}
		if ack && len(seen) == used {
			return used, nil
		}
	}
	return len(seen), errPB
}
