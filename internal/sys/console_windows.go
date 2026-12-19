//go:build windows

package sys

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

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
