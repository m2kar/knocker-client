package main

import (
	"os"
	"syscall"
	"unsafe"
)

func init() {
	windowsStandaloneConsole = func() bool {
		var mode uint32
		if syscall.GetConsoleMode(syscall.Handle(os.Stdin.Fd()), &mode) != nil {
			return false
		}
		// Explorer starts the executable alone in a new console. A shell invoking
		// it from an existing console is already attached as a second process.
		proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
		var processes [2]uint32
		count, _, _ := proc.Call(uintptr(unsafe.Pointer(&processes[0])), uintptr(len(processes)))
		return count == 1 && processes[0] == uint32(os.Getpid())
	}
}
