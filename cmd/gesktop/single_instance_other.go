//go:build !windows

package main

import (
	"fmt"
	"os"
)

func acquireSingleInstance() bool { return true }

func notifyAlreadyRunning() {
	fmt.Fprintln(os.Stderr, "Gesktop 已在运行。")
}
