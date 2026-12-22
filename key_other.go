//go:build !windows

package main

import "errors"

// The desktop game targets Windows. Other builds never fall back to writing
// unencrypted keys or inspecting the clipboard.
var errOrbitUnavailable = errors.New("Windows DPAPI unavailable")

func storeOrbitKey(path, key string) error     { return errOrbitUnavailable }
func loadOrbitKey(path string) (string, error) { return "", errOrbitUnavailable }
func readOrbitClipboard() string               { return "" }
