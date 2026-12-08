package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// discardInput drops the console input records not read yet (S-11, plan
// §6.4). It fails harmlessly when f is not a console.
func discardInput(f *os.File) {
	_ = windows.FlushConsoleInputBuffer(windows.Handle(f.Fd()))
}
