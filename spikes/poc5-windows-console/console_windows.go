//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	pWriteConsoleInput   = kernel32.NewProc("WriteConsoleInputW")
	pFlushConsoleInput   = kernel32.NewProc("FlushConsoleInputBuffer")
	pGetNumInputEvents   = kernel32.NewProc("GetNumberOfConsoleInputEvents")
	pGetConsoleMode      = kernel32.NewProc("GetConsoleMode")
	pSetStdHandle        = kernel32.NewProc("SetStdHandle")
	pGenerateCtrlEvent   = kernel32.NewProc("GenerateConsoleCtrlEvent")
	pGetConsoleWindow    = kernel32.NewProc("GetConsoleWindow")
	pGetClassName        = user32.NewProc("GetClassNameW")
	pGetWindow           = user32.NewProc("GetWindow")
	pRtlGetVersion       = ntdll.NewProc("RtlGetVersion")
	pGetConsoleProcesses = kernel32.NewProc("GetConsoleProcessList")
)

const (
	stdInputHandle = ^uintptr(9) // STD_INPUT_HANDLE = -10

	keyEvent = 0x0001

	leftCtrlPressed = 0x0008

	vkReturn  = 0x0D
	vkControl = 0x11
)

// inputRecord is INPUT_RECORD restricted to KEY_EVENT (20 bytes).
type inputRecord struct {
	EventType uint16
	_         uint16
	KeyDown   int32
	Repeat    uint16
	VK        uint16
	Scan      uint16
	Char      uint16
	Ctrl      uint32
}

// openConin gives this process a real console input handle and makes it the
// process standard input, exactly as the runtime does for os.Stdin.
func openConin() (syscall.Handle, error) {
	name, _ := syscall.UTF16PtrFromString("CONIN$")
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, err
	}
	if r, _, e := pSetStdHandle.Call(stdInputHandle, uintptr(h)); r == 0 {
		return 0, e
	}
	os.Stdin = os.NewFile(uintptr(h), "/dev/stdin")
	return h, nil
}

func writeRecords(h syscall.Handle, recs []inputRecord) error {
	if len(recs) == 0 {
		return nil
	}
	var written uint32
	r, _, e := pWriteConsoleInput.Call(uintptr(h), uintptr(unsafe.Pointer(&recs[0])), uintptr(len(recs)), uintptr(unsafe.Pointer(&written)))
	if r == 0 {
		return e
	}
	if int(written) != len(recs) {
		return fmt.Errorf("wrote %d of %d records", written, len(recs))
	}
	return nil
}

func charRecords(c uint16, vk uint16, ctrl uint32) []inputRecord {
	return []inputRecord{
		{EventType: keyEvent, KeyDown: 1, Repeat: 1, VK: vk, Scan: 0, Char: c, Ctrl: ctrl},
		{EventType: keyEvent, KeyDown: 0, Repeat: 1, VK: vk, Scan: 0, Char: c, Ctrl: ctrl},
	}
}

// keysFor builds key events for text; '\r' is the Enter key, 0x1A is Ctrl+Z,
// 0x03 is Ctrl+C (VK 'C' with the left Ctrl modifier).
func keysFor(s string) []inputRecord {
	var out []inputRecord
	for _, r := range s {
		switch r {
		case '\r':
			out = append(out, charRecords('\r', vkReturn, 0)...)
		case 0x1A:
			out = append(out, charRecords(0x1A, 'Z', leftCtrlPressed)...)
		case 0x03:
			out = append(out, charRecords(0x03, 'C', leftCtrlPressed)...)
		default:
			out = append(out, charRecords(uint16(r), vkFor(r), 0)...)
		}
	}
	return out
}

func inject(h syscall.Handle, s string) error { return writeRecords(h, keysFor(s)) }

func flushInput(h syscall.Handle) error {
	if r, _, e := pFlushConsoleInput.Call(uintptr(h)); r == 0 {
		return e
	}
	return nil
}

func pendingEvents(h syscall.Handle) (uint32, error) {
	var n uint32
	if r, _, e := pGetNumInputEvents.Call(uintptr(h), uintptr(unsafe.Pointer(&n))); r == 0 {
		return 0, e
	}
	return n, nil
}

func consoleMode(h syscall.Handle) (uint32, error) {
	var m uint32
	if r, _, e := pGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, e
	}
	return m, nil
}

func ctrlC() error {
	if r, _, e := pGenerateCtrlEvent.Call(0, 0); r == 0 { // CTRL_C_EVENT, this console
		return e
	}
	return nil
}

func windowsVersion() string {
	var v struct {
		Size, Major, Minor, Build, Platform uint32
		CSD                                 [128]uint16
	}
	v.Size = uint32(unsafe.Sizeof(v))
	pRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	return fmt.Sprintf("%d.%d build %d", v.Major, v.Minor, v.Build)
}

func className(hwnd uintptr) string {
	if hwnd == 0 {
		return "(none)"
	}
	buf := make([]uint16, 256)
	n, _, _ := pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// hostInfo describes the window that hosts this console: the classic conhost
// window, or a pseudo console owned by another terminal.
func hostInfo() string {
	hwnd, _, _ := pGetConsoleWindow.Call()
	owner, _, _ := pGetWindow.Call(hwnd, 4) // GW_OWNER
	return fmt.Sprintf("console window class=%s, owner window class=%s", className(hwnd), className(owner))
}

func consoleProcessCount() uint32 {
	ids := make([]uint32, 16)
	n, _, _ := pGetConsoleProcesses.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return uint32(n)
}

// vkFor returns a virtual-key code that does not collide with a function key
// (a wrong code such as 0x70 for 'p' is VK_F1 and the cooked line editor acts on it).
func vkFor(r rune) uint16 {
	switch {
	case r >= 'a' && r <= 'z':
		return uint16(r - 'a' + 'A')
	case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return uint16(r)
	}
	return 0
}

var pSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")

// enableCtrlC clears an inherited "ignore Ctrl+C" flag (SetConsoleCtrlHandler(NULL, FALSE)).
func enableCtrlC() { pSetConsoleCtrlHandler.Call(0, 0) }
