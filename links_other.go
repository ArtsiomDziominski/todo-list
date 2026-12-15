//go:build !windows

package main

func registerLinkScheme(exe string) error  { return nil }
func linkSchemeRegistered(exe string) bool { return false }
