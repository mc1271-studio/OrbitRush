//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const sessionEnt = "MC1271/OrbitRush/session/v1"

func readSavedSession(path string) (rememberedSession, error) {
	var r rememberedSession
	if path == "" {
		return r, os.ErrNotExist
	}
	st, e := os.Lstat(path)
	if e != nil {
		return r, e
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxOrbitRecord {
		return r, errSessionRecord
	}
	f, e := os.Open(path)
	if e != nil {
		return r, e
	}
	defer f.Close()
	sealed, e := io.ReadAll(io.LimitReader(f, maxOrbitRecord+1))
	if e != nil {
		return r, e
	}
	plain, e := orbitScopedDPAPI(orbitUnprotect, sealed, sessionEnt)
	if e != nil {
		return r, e
	}
	defer clear(plain)
	if json.Unmarshal(plain, &r) != nil || !r.valid() {
		return rememberedSession{}, errSessionRecord
	}
	return r, nil
}
func loadSavedSession(path string) (rememberedSession, error) { return readSavedSession(path) }
func sessionLock(path string) (syscall.Handle, error) {
	lp, e := syscall.UTF16PtrFromString(path + ".lock")
	if e != nil {
		return 0, e
	}
	return syscall.CreateFile(lp, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|0x04000000, 0)
}
func storeSavedSession(path string, r rememberedSession) error {
	if path == "" || !r.valid() {
		return errSessionRecord
	}
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	lock, e := sessionLock(path)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(lock)
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	defer clear(b)
	sealed, e := orbitScopedDPAPI(orbitProtect, b, sessionEnt)
	if e != nil {
		return e
	}
	return orbitWriteRecord(path, sealed)
}
func forgetSavedSession(path, token string) error {
	if path == "" {
		return nil
	}
	if _, e := os.Lstat(path); errors.Is(e, os.ErrNotExist) {
		return nil
	} else if e != nil {
		return e
	}
	lock, e := sessionLock(path)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(lock)
	current, e := readSavedSession(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e == nil && token != "" && current.Token != token {
		return nil
	}
	e = os.Remove(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
