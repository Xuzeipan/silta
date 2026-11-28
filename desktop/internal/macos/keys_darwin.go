//go:build darwin && !ios

package macos

import (
	"errors"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// Command is the Quartz flag for the Command key.
const commandFlag uint64 = 0x00100000

// Annotated session tap, so the front app receives the key as user input.
const annotatedTap uint32 = 2

// ANSI C, which with Command is Copy.
const keyC uint16 = 0x08

var (
	cgOnce sync.Once
	cgErr  error

	cgEventCreate   func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags func(event uintptr, flags uint64)
	cgEventPost     func(tap uint32, event uintptr)
)

func ensureCG() error {
	cgOnce.Do(func() {
		cgErr = bindCG()
	})
	return cgErr
}

func bindCG() error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	if err := bind(lib, "CGEventCreateKeyboardEvent", &cgEventCreate); err != nil {
		return err
	}
	if err := bind(lib, "CGEventSetFlags", &cgEventSetFlags); err != nil {
		return err
	}
	return bind(lib, "CGEventPost", &cgEventPost)
}

// PostCopy simulates ⌘C. MyGo's Clipboard does not send keys. The front
// app performs the copy, which is why the pasteboard is checked afterwards
// and why Accessibility permission is required on current macOS.
func PostCopy() error {
	if err := ensureAX(); err != nil || cfRelease == nil {
		return err
	}
	if err := ensureCG(); err != nil {
		return err
	}
	if err := postKey(true); err != nil {
		return err
	}
	time.Sleep(12 * time.Millisecond)
	return postKey(false)
}

func postKey(down bool) error {
	ev := cgEventCreate(0, keyC, down)
	if ev == 0 {
		return errors.New("cannot create a keyboard event")
	}
	cgEventSetFlags(ev, commandFlag)
	cgEventPost(annotatedTap, ev)
	cfRelease(ev)
	return nil
}
