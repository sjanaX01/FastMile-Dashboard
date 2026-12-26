// Windows console launcher. Only Windows OpenSSH performs authentication.
package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

//go:embed fastmile-one.sh
var installer []byte

//go:embed preview80.txt
var preview string

//go:embed preview48.txt
var compactPreview string

// Use SGR only on consoles that support it, including Windows Terminal.
func terminal() (int, bool, func()) {
	width, _ := strconv.Atoi(os.Getenv("FM_WIDTH"))
	if width < 32 || width > 9999 {
		width = 80
	}
	handle := syscall.Handle(os.Stdout.Fd())
	var mode uint32
	if syscall.GetConsoleMode(handle, &mode) != nil || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return width, false, func() {}
	}
	set := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	ok, _, _ := set.Call(uintptr(handle), uintptr(mode|4))
	if ok == 0 {
		return width, false, func() {}
	}
	return width, true, func() { set.Call(uintptr(handle), uintptr(mode)) }
}

func run() int {
	if os.Getenv("FASTMILE_ASKPASS") == "once" {
		if len(os.Args) != 2 || !strings.Contains(strings.ToLower(os.Args[1]), "password") {
			return 1
		}
		fmt.Println(os.Getenv("AOD_SSH_PASSWORD"))
		return 0
	}
	width, color, restore := terminal()
	defer restore()
	accent, reset, green, flag := "", "", "", 0
	if color {
		accent, reset, green, flag = "\x1b[1;36m", "\x1b[0m", "\x1b[1;32m", 1
	}
	if len(os.Args) == 2 && os.Args[1] == "preview" {
		sample := preview
		if width < 72 {
			sample = compactPreview
		}
		if !color {
			sample = regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(sample, "")
		}
		fmt.Print(sample)
		return 0
	}
	target := os.Getenv("AOD_HOST")
	if target == "" {
		target = "192.168.0.1"
	}
	port := "22"
	if s := os.Getenv("AOD_PORT"); s != "" {
		n, e := strconv.Atoi(s)
		if e != nil || n < 1 || n > 65535 {
			return 2
		}
		port = strconv.Itoa(n)
	}
	if ip := net.ParseIP(target); ip == nil || ip.To4() == nil || ip.String() != target || !ip.IsPrivate() {
		fmt.Fprintln(os.Stderr, "Expected a private IPv4 address in AOD_HOST.")
		return 2
	}
	action := "install"
	if len(os.Args) > 1 {
		action = os.Args[1]
	}
	if len(os.Args) > 2 && action != "cli" {
		return 2
	}
	var remote string
	var input []byte
	switch action {
	case "install", "check":
		input = installer
		remote = fmt.Sprintf("set -eu; umask 077; f=$(mktemp /tmp/fastmile.XXXXXX); trap 'rm -f \"$f\"' EXIT; cat > \"$f\"; echo \"%x  $f\" | sha256sum -c - >/dev/null; /bin/sh \"$f\" %s", sha256.Sum256(input), action)
		var mode uint32
		if syscall.GetConsoleMode(syscall.Handle(os.Stdout.Fd()), &mode) == nil {
			remote = "export FASTMILE_CONSOLE=1; " + remote
		}
	case "cli":
		if len(os.Args) < 3 || len(os.Args) > 6 {
			return 2
		}
		for _, word := range os.Args[2:] {
			if !regexp.MustCompile("^[a-zA-Z0-9_.,-]{1,100}$").MatchString(word) {
				return 2
			}
		}
		remote = "/bin/sh /systemrw/fastmile " + strings.Join(os.Args[2:], " ")
	case "status", "doctor", "radio", "internet", "access", "password-reset":
		remote = "/bin/sh /systemrw/fastmile " + action
	case "help", "--help", "-h":
		fmt.Printf("\n  %sFASTMILE ONE   /   HELP%s\n\n", accent, reset)
		fmt.Println("    Local       preview | help\n    Setup       install | check\n    Inspect     status | doctor | radio | internet | access\n    Manage      password-reset | cli ...\n\n    Requires SSH and a verified host key.\n    Default     192.168.0.1  /  port 22\n    Override    AOD_HOST and AOD_PORT")
		return 0
	default:
		fmt.Println("Unknown action. Try help.")
		return 2
	}
	ssh := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
	if _, err := os.Stat(ssh); err != nil {
		fmt.Fprintln(os.Stderr, "Windows OpenSSH Client is unavailable. No connection attempted.")
		return 1
	}
	fmt.Printf("\n  %sFASTMILE ONE   /   %s%s\n", accent, strings.ToUpper(action), reset)
	fmt.Printf("    SSH target          %sroot@%s  /  port %s%s\n", accent, target, port, reset)
	if os.Getenv("FM_VERIFIED") == "1" {
		fmt.Printf("    %s[OK]%s   Local package verified.\n", green, reset)
	}
	if action == "install" {
		fmt.Println("    Keep this terminal private. Save any new passwords.")
	}
	fmt.Println()
	remote = fmt.Sprintf("export FM_COLOR=%d FM_WIDTH=%d; %s", flag, width, remote)
	self, err := os.Executable()
	if err != nil {
		return 1
	}
	args := []string{"-T", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=10", "-o", "NumberOfPasswordPrompts=1", "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4", "-p", port}
	if os.Getenv("AOD_SSH_PASSWORD") == "" {
		// OpenSSH prompts through the console. Standard input carries the package.
		args = append(args, "-o", "BatchMode=no")
	} else {
		args = append(args, "-o", "PreferredAuthentications=password", "-o", "BatchMode=no")
		os.Setenv("SSH_ASKPASS", self)
		os.Setenv("SSH_ASKPASS_REQUIRE", "force")
		os.Setenv("DISPLAY", "localhost:0")
		os.Setenv("FASTMILE_ASKPASS", "once")
	}
	args = append(args, "root@"+target, remote)
	cmd := exec.Command(ssh, args...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		if x, ok := e.(*exec.ExitError); ok && (x.ExitCode() == -1 || uint32(x.ExitCode()) == 0xffffffff) {
			fmt.Fprintln(os.Stderr, "SSH connection ended before the command reported its result. Check the router status after it reconnects.")
			return 255
		}
		if x, ok := e.(*exec.ExitError); ok {
			switch x.ExitCode() {
			case 255:
				fmt.Fprintln(os.Stderr, "\n  [ERROR]  SSH unavailable or interrupted. Check host, port and login.")
			case 3:
				// The router already printed an actionable warning.
			default:
				fmt.Fprintf(os.Stderr, "\n  [ERROR]  %s returned code %d.\n", action, x.ExitCode())
			}
			return x.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "  [ERROR]  Could not run SSH:", e)
		return 1
	}
	return 0
}
func main() {
	if os.Getenv("FASTMILE_ASKPASS") == "" {
		syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleOutputCP").Call(65001)
	}
	os.Exit(run())
}
