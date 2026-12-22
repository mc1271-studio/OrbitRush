//go:build !windows

package main

func openLoginURL(url string) bool { return false }
