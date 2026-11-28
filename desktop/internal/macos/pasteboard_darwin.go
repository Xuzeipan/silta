//go:build darwin && !ios

package macos

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// ConcealedType is the pasteboard mark used by 1Password and other
// password managers. Items that carry it are not translated.
const ConcealedType = "org.nspasteboard.ConcealedType"

const maxBlob = 4 << 20

var (
	selGeneral     = objc.RegisterName("generalPasteboard")
	selChangeCount = objc.RegisterName("changeCount")
	selItems       = objc.RegisterName("pasteboardItems")
	selCount       = objc.RegisterName("count")
	selObjectAt    = objc.RegisterName("objectAtIndex:")
	selTypes       = objc.RegisterName("types")
	selDataForType = objc.RegisterName("dataForType:")
	selLength      = objc.RegisterName("length")
	selBytes       = objc.RegisterName("bytes")
	selUTF8        = objc.RegisterName("UTF8String")
	selClear       = objc.RegisterName("clearContents")
	selAlloc       = objc.RegisterName("alloc")
	selInit        = objc.RegisterName("init")
	selNew         = objc.RegisterName("new")
	selDrain       = objc.RegisterName("drain")
	selAdd         = objc.RegisterName("addObject:")
	selSetData     = objc.RegisterName("setData:forType:")
	selWrite       = objc.RegisterName("writeObjects:")
	selStringUTF8  = objc.RegisterName("stringWithUTF8String:")
	selDataBytes   = objc.RegisterName("dataWithBytes:length:")
)

func withPool(fn func()) {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(selDrain)
	fn()
}

func pasteboard() objc.ID {
	return objc.ID(objc.GetClass("NSPasteboard")).Send(selGeneral)
}

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	id := objc.ID(objc.GetClass("NSString")).Send(selStringUTF8, unsafe.Pointer(&b[0]))
	runtime.KeepAlive(b)
	return id
}

func nsUTF8(id objc.ID) string {
	if id == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](id, selUTF8)
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
		if n > 1<<20 {
			break
		}
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// ChangeCount is NSPasteboard.changeCount. It is cheap: one property read.
// Silta only polls it while waiting for a simulated copy, not on a timer.
func ChangeCount() int {
	var n int64
	withPool(func() {
		n = objc.Send[int64](pasteboard(), selChangeCount)
	})
	return int(n)
}

// Concealed reports whether any current pasteboard item is marked hidden.
// It looks at type names only and does not copy the item bytes.
func Concealed() bool {
	hidden := false
	withPool(func() {
		items := pasteboard().Send(selItems)
		n := objc.Send[uint64](items, selCount)
		for i := uint64(0); i < n; i++ {
			item := items.Send(selObjectAt, i)
			if itemConcealed(item) {
				hidden = true
				return
			}
		}
	})
	return hidden
}

func itemConcealed(item objc.ID) bool {
	types := item.Send(selTypes)
	n := objc.Send[uint64](types, selCount)
	for i := uint64(0); i < n; i++ {
		if nsUTF8(types.Send(selObjectAt, i)) == ConcealedType {
			return true
		}
	}
	return false
}

// Snap is a restore-only copy of the pasteboard. Wipe it after restore.
type Snap struct {
	items []snapItem
}

type snapItem struct {
	reps []snapRep
}

type snapRep struct {
	typ  string
	data []byte
}

// TakeSnapshot copies pasteboard items so a concealed or empty copy can
// be undone. The bytes are not logged and must be wiped by the caller.
func TakeSnapshot() *Snap {
	snap := &Snap{}
	withPool(func() {
		items := pasteboard().Send(selItems)
		n := objc.Send[uint64](items, selCount)
		for i := uint64(0); i < n && len(snap.items) < 16; i++ {
			item := items.Send(selObjectAt, i)
			types := item.Send(selTypes)
			tn := objc.Send[uint64](types, selCount)
			var stored snapItem
			for j := uint64(0); j < tn && len(stored.reps) < 24; j++ {
				typ := nsUTF8(types.Send(selObjectAt, j))
				if typ == "" {
					continue
				}
				data := item.Send(selDataForType, nsString(typ))
				if data == 0 {
					stored.reps = append(stored.reps, snapRep{typ: typ})
					continue
				}
				length := objc.Send[uint64](data, selLength)
				rep := snapRep{typ: typ}
				if length > 0 && length <= maxBlob {
					ptr := objc.Send[unsafe.Pointer](data, selBytes)
					if ptr != nil {
						rep.data = make([]byte, length)
						copy(rep.data, unsafe.Slice((*byte)(ptr), length))
					}
				}
				stored.reps = append(stored.reps, rep)
			}
			snap.items = append(snap.items, stored)
		}
	})
	return snap
}

// Restore writes the snapshot back. Concealed marks are part of the
// copied types, so a hidden item stays hidden.
func (s *Snap) Restore() error {
	if s == nil {
		return nil
	}
	withPool(func() {
		pb := pasteboard()
		pb.Send(selClear)
		arr := objc.ID(objc.GetClass("NSMutableArray")).Send(selNew)
		for _, item := range s.items {
			pbItem := objc.ID(objc.GetClass("NSPasteboardItem")).Send(selAlloc).Send(selInit)
			for _, rep := range item.reps {
				var empty byte
				ptr := unsafe.Pointer(&empty)
				n := uint64(0)
				if len(rep.data) > 0 {
					ptr = unsafe.Pointer(&rep.data[0])
					n = uint64(len(rep.data))
				}
				data := objc.ID(objc.GetClass("NSData")).Send(selDataBytes, ptr, n)
				runtime.KeepAlive(empty)
				pbItem.Send(selSetData, data, nsString(rep.typ))
			}
			arr.Send(selAdd, pbItem)
		}
		_ = objc.Send[bool](pb, selWrite, arr)
	})
	return nil
}

// Wipe zeros snapshot bytes so a concealed value does not linger in the
// process after the pasteboard has it again.
func (s *Snap) Wipe() {
	if s == nil {
		return
	}
	for i := range s.items {
		for j := range s.items[i].reps {
			b := s.items[i].reps[j].data
			for k := range b {
				b[k] = 0
			}
			s.items[i].reps[j].data = nil
		}
	}
	s.items = nil
}
