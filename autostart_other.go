//go:build !windows

package main

import "errors"

func readAutostart() (enabled, minimized, samePath bool, err error) { return false, false, false, nil }

func writeAutostart(enabled, minimized bool) error {
	return errors.New("автозапуск настраивается только в Windows")
}

const autostartSupported = false
