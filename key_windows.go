//go:build windows

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	orbitCrypt      = hostSystemDLL("crypt32.dll")
	orbitKernel     = hostSystemDLL("kernel32.dll")
	orbitProtect    = orbitCrypt.NewProc("CryptProtectData")
	orbitUnprotect  = orbitCrypt.NewProc("CryptUnprotectData")
	orbitOpenClip   = hostUser.NewProc("OpenClipboard")
	orbitCloseClip  = hostUser.NewProc("CloseClipboard")
	orbitGetClip    = hostUser.NewProc("GetClipboardData")
	orbitSize       = orbitKernel.NewProc("GlobalSize")
	orbitLock       = orbitKernel.NewProc("GlobalLock")
	orbitUnlock     = orbitKernel.NewProc("GlobalUnlock")
	orbitMoveMemory = orbitKernel.NewProc("RtlMoveMemory")
	errOrbitRecord  = errors.New("invalid Orbit account record")
)

const maxOrbitRecord = 16384

func orbitKeyFormat(k string) bool {
	return len(k) == 64 && strings.Trim(k, "0123456789abcdef") == ""
}

// Win32 DATA_BLOB, including pointer alignment on x64.
type orbitBlob struct {
	size uint32
	data *byte
}

// No CRYPTPROTECT_LOCAL_MACHINE flag: only the current Windows user can
// decrypt this record. Entropy scopes the format to this application.
func orbitDPAPI(proc *syscall.LazyProc, input []byte) ([]byte, error) {
	return orbitScopedDPAPI(proc, input, "MC1271/OrbitRush/account-key/v1")
}
func orbitScopedDPAPI(proc *syscall.LazyProc, input []byte, purpose string) ([]byte, error) {
	if len(input) < 1 || len(input) > maxOrbitRecord {
		return nil, errOrbitRecord
	}
	entropy := []byte(purpose)
	source := orbitBlob{uint32(len(input)), &input[0]}
	scope := orbitBlob{uint32(len(entropy)), &entropy[0]}
	var out orbitBlob
	const forbidUI = 1
	ok, _, err := proc.Call(uintptr(unsafe.Pointer(&source)), 0, uintptr(unsafe.Pointer(&scope)), 0, 0, forbidUI, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(input)
	runtime.KeepAlive(entropy)
	if ok == 0 {
		return nil, err
	}
	if out.data == nil {
		return nil, errOrbitRecord
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(out.data)))
	if out.size < 1 || out.size > maxOrbitRecord {
		return nil, errOrbitRecord
	}
	data := unsafe.Slice(out.data, int(out.size))
	defer clear(data)
	return append([]byte(nil), data...), nil
}

func orbitReadRecord(path string) (string, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	sealed, err := io.ReadAll(io.LimitReader(f, maxOrbitRecord+1))
	if err != nil {
		return "", nil, err
	}
	plain, err := orbitDPAPI(orbitUnprotect, sealed)
	if err != nil {
		return "", nil, err
	}
	defer clear(plain)
	if !orbitKeyFormat(string(plain)) {
		return "", nil, errOrbitRecord
	}
	return string(plain), sealed, nil
}

func loadOrbitKey(path string) (string, error) {
	key, _, err := orbitReadRecord(path)
	return key, err
}

// The temporary file and the destination share a directory. Only DPAPI
// ciphertext reaches disk, including the temporary file and backup.
func orbitWriteRecord(path string, sealed []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".orbit-*.tmp")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(sealed); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func storeOrbitKey(path string, key string) error {
	if path == "" || !orbitKeyFormat(key) {
		return errOrbitRecord
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	// Share mode zero serializes the read/backup/swap across game processes.
	// DELETE_ON_CLOSE also releases the lock after an unclean process exit.
	lockPath, err := syscall.UTF16PtrFromString(path + ".lock")
	if err != nil {
		return err
	}
	const deleteOnClose = 0x04000000
	lock, err := syscall.CreateFile(lockPath, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|deleteOnClose, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(lock)
	old, backup, err := orbitReadRecord(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if old == key {
		return nil
	}
	plain := []byte(key)
	defer clear(plain)
	sealed, err := orbitDPAPI(orbitProtect, plain)
	if err != nil {
		return err
	}
	if backup != nil {
		if err := orbitWriteRecord(path+".bak", backup); err != nil {
			return err
		}
	}
	return orbitWriteRecord(path, sealed)
}

// Called only by the paste button. Never read arbitrary clipboard lengths or
// expose clipboard contents to callers if they are not a complete account key.
func readOrbitClipboard() string {
	const unicodeText = 13
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := orbitOpenClip.Call(0); ok == 0 {
		return ""
	}
	defer orbitCloseClip.Call()
	h, _, _ := orbitGetClip.Call(unicodeText)
	if h == 0 {
		return ""
	}
	var text [65]uint16
	defer clear(text[:])
	size, _, _ := orbitSize.Call(h)
	if size < unsafe.Sizeof(text) {
		return ""
	}
	ptr, _, _ := orbitLock.Call(h)
	if ptr == 0 {
		return ""
	}
	defer orbitUnlock.Call(h)
	orbitMoveMemory.Call(uintptr(unsafe.Pointer(&text[0])), ptr, unsafe.Sizeof(text))
	if text[64] != 0 {
		return ""
	}
	key := syscall.UTF16ToString(text[:])
	if !orbitKeyFormat(key) {
		return ""
	}
	return key
}
