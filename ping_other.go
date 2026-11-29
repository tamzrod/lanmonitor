//go:build !windows

package main

import "errors"

// errNoLocalPinger is the local execution error reported on non-Windows builds.
// The GUI only runs on Windows; this stub keeps the shared code testable.
var errNoLocalPinger = errors.New("ICMP probing is only available on Windows")

func newPlatformPinger() (pinger, error) { return nil, errNoLocalPinger }
