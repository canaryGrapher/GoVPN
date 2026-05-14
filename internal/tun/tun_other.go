//go:build !linux && !darwin

package tun

import "errors"

// openDevice is a stub for non-Linux platforms; the Linux backend is the only
// one implemented in this release. Adding macOS utun or Windows TAP-Win32
// support means dropping in a new file behind this same Device interface.
func openDevice(_ string) (Device, error) {
	return nil, errors.New("tun: this build only supports Linux")
}
