//go:build windows

package sys

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procSetConsoleCP       = kernel32.NewProc("SetConsoleCP")
	procSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleTitleW   = kernel32.NewProc("SetConsoleTitleW")
)

// InitConsole configures UTF-8 (code page 65001), sets the CMD window title, and enables ANSI VT colors.
func InitConsole(title string) bool {
	_, _, _ = procSetConsoleCP.Call(65001)
	_, _, _ = procSetConsoleOutputCP.Call(65001)
	if title != "" {
		if ptr, err := windows.UTF16PtrFromString(title); err == nil {
			_, _, _ = procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(ptr)))
		}
	}
	return EnableVTProcessing()
}

// ReadConsolePassword reads a line from stdin without echoing characters on Windows consoles.
func ReadConsolePassword(prompt string) (string, error) {
	fmt.Print(prompt)
	h, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE)
	if err == nil {
		var oldMode uint32
		if err := windows.GetConsoleMode(h, &oldMode); err == nil {
			_ = windows.SetConsoleMode(h, oldMode&^windows.ENABLE_ECHO_INPUT)
			defer func() {
				_ = windows.SetConsoleMode(h, oldMode)
				fmt.Println()
			}()
		}
	}
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
