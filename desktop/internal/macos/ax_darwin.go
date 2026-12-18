//go:build darwin && !ios

package macos

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/Xuzeipan/silta/desktop/internal/capture"
	"github.com/Xuzeipan/silta/desktop/internal/geom"
	"github.com/ebitengine/purego"
)

// Quartz and Accessibility types. CFIndex and CGFloat are 64-bit on the
// Macs Silta runs on.
type cfRange struct {
	Location int64
	Length   int64
}

type cgPoint struct{ X, Y float64 }
type cgSize struct{ W, H float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

const (
	axOK           int32  = 0
	cfStringUTF8   uint32 = 0x08000100
	axValueCGRect  int32  = 3
	axValueCFRange int32  = 4
	cfNumberSInt64 int32  = 4
)

var (
	axOnce sync.Once
	axErr  error

	cfStringCreate     func(alloc uintptr, cstr unsafe.Pointer, encoding uint32) uintptr
	cfStringGetLength  func(s uintptr) int64
	cfStringGetMax     func(length int64, encoding uint32) int64
	cfStringGetCString func(s uintptr, buf unsafe.Pointer, size int64, encoding uint32) bool
	cfRelease          func(uintptr)
	cfNumberCreate     func(alloc uintptr, kind int32, value unsafe.Pointer) uintptr
	cfNumberGetValue   func(number uintptr, kind int32, value unsafe.Pointer) bool
	cfDictCreate       func(alloc, keys, values uintptr, count int64, keyCB, valueCB uintptr) uintptr

	axTrusted           func() bool
	axTrustedOptions    func(opts uintptr) bool
	axSystemWide        func() uintptr
	axCopyAttr          func(el, attr uintptr, out *uintptr) int32
	axCopyParam         func(el, attr, param uintptr, out *uintptr) int32
	axSetTimeout        func(el uintptr, seconds float32) int32
	axValueGet          func(value uintptr, kind int32, out unsafe.Pointer) bool
	axValueCreate       func(kind int32, value unsafe.Pointer) uintptr
	kCFBooleanTrue      uintptr
	kCFTypeKeyCallBacks uintptr
	kCFTypeValCallBacks uintptr
)

func ensureAX() error {
	axOnce.Do(func() {
		axErr = bindAX()
	})
	return axErr
}

func bindAX() error {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	app, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		app, err = purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/Frameworks/HIServices.framework/HIServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return err
		}
	}
	binds := []struct {
		lib  uintptr
		name string
		fn   any
	}{
		{cf, "CFStringCreateWithCString", &cfStringCreate},
		{cf, "CFStringGetLength", &cfStringGetLength},
		{cf, "CFStringGetMaximumSizeForEncoding", &cfStringGetMax},
		{cf, "CFStringGetCString", &cfStringGetCString},
		{cf, "CFRelease", &cfRelease},
		{cf, "CFNumberCreate", &cfNumberCreate},
		{cf, "CFNumberGetValue", &cfNumberGetValue},
		{cf, "CFDictionaryCreate", &cfDictCreate},
		{app, "AXIsProcessTrusted", &axTrusted},
		{app, "AXIsProcessTrustedWithOptions", &axTrustedOptions},
		{app, "AXUIElementCreateSystemWide", &axSystemWide},
		{app, "AXUIElementCopyAttributeValue", &axCopyAttr},
		{app, "AXUIElementCopyParameterizedAttributeValue", &axCopyParam},
		{app, "AXUIElementSetMessagingTimeout", &axSetTimeout},
		{app, "AXValueGetValue", &axValueGet},
		{app, "AXValueCreate", &axValueCreate},
	}
	for _, b := range binds {
		if err := bind(b.lib, b.name, b.fn); err != nil {
			return err
		}
	}
	if sym, err := purego.Dlsym(cf, "kCFBooleanTrue"); err == nil {
		kCFBooleanTrue = *(*uintptr)(unsafe.Pointer(sym))
	}
	if sym, err := purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks"); err == nil {
		kCFTypeKeyCallBacks = sym
	}
	if sym, err := purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks"); err == nil {
		kCFTypeValCallBacks = sym
	}
	return nil
}

func bind(lib uintptr, name string, fn any) error {
	sym, err := purego.Dlsym(lib, name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	purego.RegisterFunc(fn, sym)
	return nil
}

// Trusted reports whether this process may use Accessibility.
func Trusted() bool {
	if err := ensureAX(); err != nil || axTrusted == nil {
		return false
	}
	return axTrusted()
}

// PromptTrust asks macOS to show its Accessibility prompt once. The
// settings window is the guide the user can follow when that prompt is
// dismissed.
func PromptTrust() {
	if err := ensureAX(); err != nil || axTrustedOptions == nil || cfDictCreate == nil || kCFBooleanTrue == 0 || kCFTypeKeyCallBacks == 0 || kCFTypeValCallBacks == 0 {
		return
	}
	key := cfString("AXTrustedCheckOptionPrompt")
	if key == 0 {
		return
	}
	defer cfRelease(key)
	keys := [1]uintptr{key}
	vals := [1]uintptr{kCFBooleanTrue}
	dict := cfDictCreate(0, uintptr(unsafe.Pointer(&keys[0])), uintptr(unsafe.Pointer(&vals[0])), 1, kCFTypeKeyCallBacks, kCFTypeValCallBacks)
	if dict == 0 {
		return
	}
	defer cfRelease(dict)
	_ = axTrustedOptions(dict)
}

// FocusedSelection reads the focused control: selected text, a little
// surrounding text, the selection's screen rectangle, and the next line
// when the control can report it. Coordinates come back in MyGo's
// top-left space. primaryHeight is the primary display's height in points.
func FocusedSelection(primaryHeight float64) (capture.Selection, error) {
	if err := ensureAX(); err != nil {
		return capture.Selection{}, err
	}
	if axTrusted != nil && !axTrusted() {
		return capture.Selection{}, errors.New("accessibility is not enabled")
	}
	sys := axSystemWide()
	if sys == 0 {
		return capture.Selection{}, errors.New("accessibility is unavailable")
	}
	defer cfRelease(sys)
	axSetTimeout(sys, 0.3)
	focused, err := copyAttr(sys, "AXFocusedUIElement")
	if err != axOK || focused == 0 {
		return capture.Selection{}, errors.New("no focused control")
	}
	defer cfRelease(focused)
	axSetTimeout(focused, 0.3)

	textRef, err := copyAttr(focused, "AXSelectedText")
	if err != axOK || textRef == 0 {
		return capture.Selection{}, errors.New("no selected text")
	}
	text := cfToGo(textRef)
	cfRelease(textRef)
	text = strings.TrimSpace(text)
	if text == "" {
		return capture.Selection{}, errors.New("empty selection")
	}

	var sel capture.Selection
	sel.Text = text
	rg, hasRange := selectedRange(focused)
	var raw geom.Rect
	var hasBox bool
	if hasRange {
		raw, hasBox = boundsForRange(focused, rg)
		sel.Context = contextAround(focused, rg)
	}
	if hasBox && primaryHeight > 0 {
		top := geom.QuartzToTopLeft(raw.X, raw.Y, raw.W, raw.H, primaryHeight)
		sel.Bounds = top
		sel.HasBounds = top.W > 0 && top.H > 0
		if next, ok := nextLine(focused, rg, primaryHeight); ok {
			sel.NextLine = &next
		} else if more, ok := hasMoreText(focused, rg); ok && more && sel.HasBounds {
			h := top.H
			if strings.Contains(text, "\n") || h > 40 {
				h = 18
			}
			if h < 8 {
				h = 18
			}
			w := top.W
			if w < 80 {
				w = 80
			}
			n := geom.Rect{X: top.X, Y: top.Y + top.H, W: w, H: h}
			sel.NextLine = &n
		}
	}
	return sel, nil
}

func selectedRange(el uintptr) (cfRange, bool) {
	v, err := copyAttr(el, "AXSelectedTextRange")
	if err != axOK || v == 0 {
		return cfRange{}, false
	}
	defer cfRelease(v)
	return valueRange(v)
}

func valueRange(v uintptr) (cfRange, bool) {
	var rg cfRange
	if !axValueGet(v, axValueCFRange, unsafe.Pointer(&rg)) {
		return cfRange{}, false
	}
	if rg.Length < 0 || rg.Location < 0 {
		return cfRange{}, false
	}
	return rg, true
}

func boundsForRange(el uintptr, rg cfRange) (geom.Rect, bool) {
	param := axValueCreate(axValueCFRange, unsafe.Pointer(&rg))
	if param == 0 {
		return geom.Rect{}, false
	}
	defer cfRelease(param)
	out, err := copyParam(el, "AXBoundsForRange", param)
	if err != axOK || out == 0 {
		return geom.Rect{}, false
	}
	defer cfRelease(out)
	var rect cgRect
	if !axValueGet(out, axValueCGRect, unsafe.Pointer(&rect)) {
		return geom.Rect{}, false
	}
	if rect.Size.W < 0 || rect.Size.H < 0 || math.IsNaN(rect.Origin.X) || math.IsNaN(rect.Origin.Y) {
		return geom.Rect{}, false
	}
	return geom.Rect{X: rect.Origin.X, Y: rect.Origin.Y, W: rect.Size.W, H: rect.Size.H}, true
}

func contextAround(el uintptr, rg cfRange) string {
	start := rg.Location - 240
	if start < 0 {
		start = 0
	}
	length := rg.Length + (rg.Location - start) + 240
	wide := cfRange{Location: start, Length: length}
	ref, err := copyParamValue(el, "AXStringForRange", wide)
	if err != axOK || ref == 0 {
		return ""
	}
	defer cfRelease(ref)
	return strings.TrimSpace(cfToGo(ref))
}

func copyParamValue(el uintptr, name string, rg cfRange) (uintptr, int32) {
	param := axValueCreate(axValueCFRange, unsafe.Pointer(&rg))
	if param == 0 {
		return 0, -1
	}
	defer cfRelease(param)
	return copyParam(el, name, param)
}

func nextLine(el uintptr, rg cfRange, primaryHeight float64) (geom.Rect, bool) {
	index := rg.Location
	if rg.Length > 0 {
		index = rg.Location + rg.Length - 1
	}
	line, ok := numberParam(el, "AXLineForIndex", index)
	if !ok {
		return geom.Rect{}, false
	}
	next := cfRange{}
	param := cfNumber(line + 1)
	if param == 0 {
		return geom.Rect{}, false
	}
	defer cfRelease(param)
	out, err := copyParam(el, "AXRangeForLine", param)
	if err != axOK || out == 0 {
		return geom.Rect{}, false
	}
	defer cfRelease(out)
	next, ok = valueRange(out)
	if !ok || next.Length <= 0 {
		return geom.Rect{}, false
	}
	box, ok := boundsForRange(el, next)
	if !ok || primaryHeight <= 0 {
		return geom.Rect{}, false
	}
	top := geom.QuartzToTopLeft(box.X, box.Y, box.W, box.H, primaryHeight)
	if top.H <= 0 {
		return geom.Rect{}, false
	}
	return top, true
}

func hasMoreText(el uintptr, rg cfRange) (bool, bool) {
	n, ok := numberAttr(el, "AXNumberOfCharacters")
	if !ok {
		return false, false
	}
	return rg.Location+rg.Length < n, true
}

func numberAttr(el uintptr, name string) (int64, bool) {
	v, err := copyAttr(el, name)
	if err != axOK || v == 0 {
		return 0, false
	}
	defer cfRelease(v)
	return numberValue(v)
}

func numberParam(el uintptr, name string, index int64) (int64, bool) {
	param := cfNumber(index)
	if param == 0 {
		return 0, false
	}
	defer cfRelease(param)
	v, err := copyParam(el, name, param)
	if err != axOK || v == 0 {
		return 0, false
	}
	defer cfRelease(v)
	return numberValue(v)
}

func numberValue(v uintptr) (int64, bool) {
	var n int64
	if cfNumberGetValue != nil && cfNumberGetValue(v, cfNumberSInt64, unsafe.Pointer(&n)) {
		return n, true
	}
	return 0, false
}

func cfNumber(n int64) uintptr {
	if cfNumberCreate == nil {
		return 0
	}
	return cfNumberCreate(0, cfNumberSInt64, unsafe.Pointer(&n))
}

func copyAttr(el uintptr, name string) (uintptr, int32) {
	attr := cfString(name)
	if attr == 0 {
		return 0, -1
	}
	defer cfRelease(attr)
	var out uintptr
	status := axCopyAttr(el, attr, &out)
	return out, status
}

func copyParam(el uintptr, name string, param uintptr) (uintptr, int32) {
	attr := cfString(name)
	if attr == 0 {
		return 0, -1
	}
	defer cfRelease(attr)
	var out uintptr
	status := axCopyParam(el, attr, param, &out)
	return out, status
}

func cfString(s string) uintptr {
	if cfStringCreate == nil {
		return 0
	}
	b := append([]byte(s), 0)
	ref := cfStringCreate(0, unsafe.Pointer(&b[0]), cfStringUTF8)
	runtime.KeepAlive(b)
	return ref
}

func cfToGo(s uintptr) string {
	if s == 0 || cfStringGetLength == nil || cfStringGetCString == nil {
		return ""
	}
	n := cfStringGetLength(s)
	if n <= 0 {
		return ""
	}
	size := n*4 + 1
	if cfStringGetMax != nil {
		size = cfStringGetMax(n, cfStringUTF8) + 1
	}
	if size <= 1 || size > 8<<20 {
		return ""
	}
	buf := make([]byte, size)
	if !cfStringGetCString(s, unsafe.Pointer(&buf[0]), size, cfStringUTF8) {
		return ""
	}
	i := 0
	for i < len(buf) && buf[i] != 0 {
		i++
	}
	return string(buf[:i])
}
