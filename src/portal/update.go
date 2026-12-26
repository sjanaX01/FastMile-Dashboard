package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"archive/tar"
	"time"
)

const maxUpdateSize = 20 << 20 // 20 MiB

func validARMELF(b []byte) bool {
	return len(b) > 52 && string(b[:5]) == "\x7fELF\x01" && b[18] == 0x28 && b[19] == 0x00
}

func extractFromInstaller(script []byte) (map[string][]byte, error) {
	text := string(script)
	marker := "# Payload follows\n"
	idx := strings.Index(text, marker)
	if idx < 0 {
		return nil, errors.New("missing payload marker in fastmile-one.sh")
	}
	hashM := regexp.MustCompile(`echo "([0-9a-f]{64})  \$temp/bundle\.tar\.gz"`).FindStringSubmatch(text[:idx])
	if len(hashM) != 2 {
		return nil, errors.New("missing payload checksum in fastmile-one.sh")
	}
	gz, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text[idx+len(marker):]))
	if err != nil {
		return nil, errors.New("corrupt payload encoding")
	}
	sum := sha256.Sum256(gz)
	if hex.EncodeToString(sum[:]) != hashM[1] {
		return nil, errors.New("payload checksum mismatch")
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, errors.New("invalid gzip payload")
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	out := map[string][]byte{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("corrupt tar payload")
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, maxUpdateSize))
		if err != nil {
			return nil, err
		}
		out[path.Base(hdr.Name)] = b
	}
	manifest, ok := out["manifest"]
	if !ok {
		return nil, errors.New("missing manifest in bundle")
	}
	for _, line := range strings.Split(strings.TrimSpace(string(manifest)), "\n") {
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 {
			return nil, errors.New("invalid manifest entry")
		}
		data, exists := out[parts[1]]
		if !exists {
			return nil, errors.New("missing bundle file: " + parts[1])
		}
		s := sha256.Sum256(data)
		if hex.EncodeToString(s[:]) != parts[0] {
			return nil, errors.New("bundle file checksum mismatch: " + parts[1])
		}
	}
	if !validARMELF(out["portal"]) {
		return nil, errors.New("bundle portal binary is not ARMv7 ELF")
	}
	return out, nil
}

func extractUpdateFiles(raw []byte) (map[string][]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("empty upload")
	}
	if bytes.HasPrefix(raw, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, errors.New("invalid zip archive")
		}
		var portalBytes, scriptBytes []byte
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || f.UncompressedSize64 > maxUpdateSize {
				continue
			}
			base := strings.ToLower(path.Base(strings.ReplaceAll(f.Name, "\\", "/")))
			if base == "fastmile-one.sh" {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				scriptBytes, err = io.ReadAll(io.LimitReader(rc, maxUpdateSize))
				rc.Close()
				if err != nil {
					return nil, err
				}
				break
			}
			if base == "portal" && portalBytes == nil {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				portalBytes, err = io.ReadAll(io.LimitReader(rc, maxUpdateSize))
				rc.Close()
				if err != nil {
					return nil, err
				}
			}
		}
		if len(scriptBytes) > 0 {
			return extractFromInstaller(scriptBytes)
		}
		if len(portalBytes) > 0 {
			if !validARMELF(portalBytes) {
				return nil, errors.New("portal file in zip is not ARMv7 ELF")
			}
			return map[string][]byte{"portal": portalBytes}, nil
		}
		return nil, errors.New("zip must contain fastmile-one.sh or ARMv7 portal binary")
	}
	if bytes.HasPrefix(raw, []byte("#!/bin/sh")) {
		return extractFromInstaller(raw)
	}
	if validARMELF(raw) {
		return map[string][]byte{"portal": raw}, nil
	}
	return nil, errors.New("upload a valid .zip, fastmile-one.sh, or ARMv7 portal binary")
}

func stageReplace(dst string, data []byte, perm os.FileMode) error {
	stage := dst + ".stage"
	if err := os.WriteFile(stage, data, perm); err != nil {
		return err
	}
	if err := os.Chmod(stage, perm); err != nil {
		os.Remove(stage)
		return err
	}
	return os.Rename(stage, dst)
}

func applyUpdateFiles(files map[string][]byte, portalDir, kitDir string) error {
	if err := stageReplace(filepath.Join(portalDir, "portal"), files["portal"], 0700); err != nil {
		return err
	}
	for _, name := range []string{"boot.sh", "register.sh", "remove.sh"} {
		if b, ok := files[name]; ok {
			if err := stageReplace(filepath.Join(portalDir, name), b, 0700); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"ui.sh", "banner.txt", "fullspeed.sh"} {
		if b, ok := files[name]; ok {
			_ = stageReplace(filepath.Join(kitDir, name), b, 0600)
		}
	}
	if b, ok := files["fastmile"]; ok {
		_ = stageReplace("/systemrw/fastmile", b, 0700)
	}
	if _, ok := files["register.sh"]; ok {
		_, _ = execLocal(10, "/bin/sh", filepath.Join(portalDir, "register.sh"))
	}
	return nil
}

func handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+host || r.Header.Get("X-Portal") != "1" {
		http.Error(w, "Forbidden", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpdateSize))
	if err != nil {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(Reply{false, "Upload too large or interrupted (max 20 MiB)."})
		return
	}
	files, err := extractUpdateFiles(raw)
	if err != nil {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(Reply{false, err.Error()})
		return
	}
	deadline := time.Now().Add(15 * time.Second)
	locked := false
	for {
		if gate.TryLock() {
			locked = true
			break
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-r.Context().Done():
			http.Error(w, "Upload canceled", 499)
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
	if !locked {
		http.Error(w, "Router busy", 409)
		return
	}
	defer gate.Unlock()
	if err := applyUpdateFiles(files, "/systemrw/esim-portal", kit); err != nil {
		w.WriteHeader(500)
		json.NewEncoder(w).Encode(Reply{false, "Failed to install update: " + err.Error()})
		return
	}
	json.NewEncoder(w).Encode(Reply{true, "Update installed. Restarting dashboard…"})
	go func() {
		time.Sleep(600 * time.Millisecond)
		exec.Command("/bin/sh", "-c", "sync; /bin/systemctl restart esim-portal.service").Run()
	}()
}
