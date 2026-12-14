package console

import (
	"os"

	"golang.org/x/sys/windows"
)

const attachParentProcess = uintptr(^uint32(0))

// AttachParent sends standard output and standard error that were not redirected to the console of the program
// that started this one. A program started from Explorer has no such console, and they stay unconnected.
func AttachParent() {
	if isConnected(os.Stdout) && isConnected(os.Stderr) {
		return
	}

	if err := attachConsole(attachParentProcess); err != nil {
		return
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return
	}
	if !isConnected(os.Stdout) {
		os.Stdout = out
	}
	if !isConnected(os.Stderr) {
		os.Stderr = out
	}
}

func isConnected(file *os.File) bool {
	handle := windows.Handle(file.Fd())
	return handle != 0 && handle != windows.InvalidHandle
}

// attachConsole fails when the process already has a console or the program it names has none.
func attachConsole(pid uintptr) error {
	attached, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(pid)
	if attached == 0 {
		return err
	}
	return nil
}
