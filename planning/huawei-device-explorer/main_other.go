//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Huawei Device Explorer is a Windows GUI application. Other platforms only
// compile the shared logic and tests.
func main() {
	fmt.Fprintln(os.Stderr, "HuaweiDeviceExplorer is a Windows GUI application; build with GOOS=windows GOARCH=amd64")
	os.Exit(1)
}
