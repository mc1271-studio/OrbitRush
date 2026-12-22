package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOrbitKeyStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles", "key.bin")
	key := strings.Repeat("a7", 32)
	other := strings.Repeat("c3", 32)
	for _, bad := range []string{"", key + "\n", strings.ToUpper(key), key[:63], key[:63] + "g", key[:63] + "\x00"} {
		if storeOrbitKey(path, bad) == nil {
			t.Fatal("invalid account key accepted")
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid input created a file")
	}
	if runtime.GOOS != "windows" {
		if storeOrbitKey(path, key) == nil {
			t.Fatal("unexpected unprotected key store")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected key file")
		}
		if value, err := loadOrbitKey(path); err == nil || value != "" {
			t.Fatal("unexpected unprotected key load")
		}
		if readOrbitClipboard() != "" {
			t.Fatal("clipboard should be disabled")
		}
		return
	}
	save := func(k string) {
		t.Helper()
		if err := storeOrbitKey(path, k); err != nil {
			t.Fatal(err)
		}
	}
	check := func(file, want string) []byte {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil || len(data) == 0 || bytes.Contains(data, []byte(want)) {
			t.Fatal("protected file unavailable or plaintext")
		}
		if got, err := loadOrbitKey(file); err != nil || got != want {
			t.Fatal("DPAPI round trip failed")
		}
		return data
	}
	save(key)
	first := check(path, key)
	save(key)
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("redundant backup")
	}
	save(other)
	check(path, other)
	if !bytes.Equal(first, check(path+".bak", key)) {
		t.Fatal("backup must preserve prior ciphertext")
	}
	save(other)
	check(path+".bak", key)
	save(key)
	check(path+".bak", other)
	bad := []byte("broken encrypted record")
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadOrbitKey(path); err == nil || got != "" {
		t.Fatal("corrupt record accepted")
	}
	if storeOrbitKey(path, key) == nil {
		t.Fatal("unreadable record overwritten")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, bad) {
		t.Fatal("unreadable record lost")
	}
	check(path+".bak", other)
}
