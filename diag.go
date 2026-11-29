package main

import (
	"fmt"
	"os"
)

// diagEnabled turns on the runtime trace used when a field report needs a
// record of what the window did. It stays off unless LANMONITOR_DIAG is set, so
// the shipped GUI build writes nothing. Redirect stderr to keep the trace:
//
//	set LANMONITOR_DIAG=1
//	lanmonitor-v4.exe 2> diag.txt
var diagEnabled = os.Getenv("LANMONITOR_DIAG") != ""

func diagf(format string, args ...any) {
	if diagEnabled {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}
