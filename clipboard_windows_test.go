//go:build windows
// +build windows

package clipboard

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWritePasswordSetsSecretFormats(t *testing.T) {
	ctx := t.Context()
	const want = "s3cr3t-win-pass\n"

	if err := WritePassword(ctx, []byte(want)); err != nil {
		t.Fatalf("WritePassword failed: %v", err)
	}

	got, err := ReadAll(ctx)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if string(got) != want {
		t.Fatalf("clipboard = %q, want %q", string(got), want)
	}

	globalSize := kernel32.NewProc("GlobalSize")
	ntdll := windows.NewLazySystemDLL("ntdll.dll")
	rtlMoveMemory := ntdll.NewProc("RtlMoveMemory")

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := waitOpenClipboard(); err != nil {
		t.Fatalf("waitOpenClipboard failed: %v", err)
	}
	defer func() {
		_, _, _ = closeClipboard.Call()
	}()

	for _, name := range secretClipboardFormats {
		namePtr, err := syscall.UTF16PtrFromString(name)
		if err != nil {
			t.Fatalf("UTF16PtrFromString(%q): %v", name, err)
		}
		formatID, _, err := registerClipboardFormat.Call(uintptr(unsafe.Pointer(namePtr)))
		if formatID == 0 {
			t.Fatalf("RegisterClipboardFormatW(%q) failed: %v", name, err)
		}

		avail, _, _ := isClipboardFormatAvailable.Call(formatID)
		if avail == 0 {
			t.Errorf("expected clipboard format %q to be present for WritePassword", name)

			continue
		}

		h, _, err := getClipboardData.Call(formatID)
		if h == 0 {
			t.Errorf("GetClipboardData(%q) failed: %v", name, err)

			continue
		}

		sz, _, _ := globalSize.Call(h)
		if sz < 4 {
			t.Errorf("GlobalSize(%q) = %d, want >= 4", name, sz)

			continue
		}

		l, _, err := globalLock.Call(h)
		if l == 0 {
			t.Errorf("GlobalLock(%q) failed: %v", name, err)

			continue
		}

		var val uint32
		_, _, _ = rtlMoveMemory.Call(uintptr(unsafe.Pointer(&val)), l, 4)
		_, _, _ = globalUnlock.Call(h)

		if val != 0 {
			t.Errorf("clipboard format %q DWORD = %d, want 0", name, val)
		}
	}
}

func TestWriteAllOmitsSecretFormats(t *testing.T) {
	ctx := t.Context()
	const want = "plain-win-text"

	if err := WriteAll(ctx, []byte(want)); err != nil {
		t.Fatalf("WriteAll failed: %v", err)
	}

	got, err := ReadAll(ctx)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if string(got) != want {
		t.Fatalf("clipboard = %q, want %q", string(got), want)
	}

	for _, name := range secretClipboardFormats {
		namePtr, err := syscall.UTF16PtrFromString(name)
		if err != nil {
			t.Fatalf("UTF16PtrFromString(%q): %v", name, err)
		}
		formatID, _, err := registerClipboardFormat.Call(uintptr(unsafe.Pointer(namePtr)))
		if formatID == 0 {
			t.Fatalf("RegisterClipboardFormatW(%q) failed: %v", name, err)
		}

		avail, _, _ := isClipboardFormatAvailable.Call(formatID)
		if avail != 0 {
			t.Errorf("expected clipboard format %q to be absent for WriteAll", name)
		}
	}
}
