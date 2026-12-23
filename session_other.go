//go:build !windows

package main

import "os"

func loadSavedSession(path string) (rememberedSession, error) {
	return rememberedSession{}, os.ErrNotExist
}
func storeSavedSession(path string, r rememberedSession) error { return errOrbitUnavailable }
func forgetSavedSession(path, token string) error              { return nil }
