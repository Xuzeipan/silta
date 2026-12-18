package capture

import (
	"testing"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/clip"
	"github.com/Xuzeipan/silta/desktop/internal/geom"
)

type fakeAX struct {
	trusted bool
	sel     Selection
	err     error
	calls   int
}

func (f *fakeAX) Trusted() bool { return f.trusted }
func (f *fakeAX) Focused() (Selection, error) {
	f.calls++
	return f.sel, f.err
}

type memorySnap struct {
	secret []byte
	wiped  bool
}

func (s *memorySnap) Wipe() {
	for i := range s.secret {
		s.secret[i] = 0
	}
	s.wiped = true
}

type fakeBoard struct {
	count    int
	state    clip.State
	text     string
	writes   []string
	restores int
	snap     *memorySnap
	copied   bool
}

func (b *fakeBoard) ChangeCount() int { return b.count }
func (b *fakeBoard) State() clip.State {
	if b.state.Concealed {
		return clip.State{Concealed: true}
	}
	return clip.State{Text: b.state.Text}
}
func (b *fakeBoard) Snapshot() Snapshot {
	b.snap = &memorySnap{secret: []byte("previous-secret")}
	return b.snap
}
func (b *fakeBoard) Restore(Snapshot) error {
	b.restores++
	return nil
}
func (b *fakeBoard) WriteText(s string) error {
	b.writes = append(b.writes, s)
	b.text = s
	return nil
}

func TestAccessibilityKeepsOriginalAndSkipsCopy(t *testing.T) {
	ax := &fakeAX{trusted: true, sel: Selection{
		Text: "context deadline exceeded", Context: "ctx.Err()",
		HasBounds: true, Bounds: geom.Rect{X: 10, Y: 20, W: 80, H: 16},
	}}
	board := &fakeBoard{}
	copies := 0
	got := Grab(ax, board, func() error { copies++; return nil }, nil)
	if got.Kind != clip.Text || got.Via != Accessibility || got.Text != "context deadline exceeded" {
		t.Fatalf("%+v", got)
	}
	if copies != 0 {
		t.Fatalf("copy was simulated")
	}
	if len(board.writes) != 1 || board.writes[0] != "context deadline exceeded" {
		t.Fatalf("clipboard writes = %v", board.writes)
	}
	if !got.HasBounds {
		t.Fatal("bounds dropped")
	}
}

func TestConcealedCopyIsRestoredAndNotReturned(t *testing.T) {
	ax := &fakeAX{trusted: true}
	board := &fakeBoard{count: 3, state: clip.State{Concealed: true, Text: "hunter2"}}
	got := Grab(ax, board, func() error {
		board.count++
		return nil
	}, func(time.Duration) {})
	if got.Kind != clip.Concealed || got.Text != "" {
		t.Fatalf("%+v", got)
	}
	if board.restores != 1 {
		t.Fatalf("restores = %d", board.restores)
	}
	if board.snap == nil || !board.snap.wiped {
		t.Fatal("snapshot was not wiped")
	}
	for _, b := range board.snap.secret {
		if b != 0 {
			t.Fatal("secret bytes remain")
		}
	}
}

func TestUnchangedClipboardIsNotTranslated(t *testing.T) {
	ax := &fakeAX{trusted: true}
	board := &fakeBoard{count: 4, state: clip.State{Text: "already on the clipboard"}}
	got := Grab(ax, board, func() error { return nil }, func(time.Duration) {})
	if got.Kind != clip.Empty || got.Text != "" {
		t.Fatalf("%+v", got)
	}
	if board.restores != 0 {
		t.Fatalf("restored an unchanged clipboard")
	}
}

func TestSuccessfulCopyStaysOnClipboard(t *testing.T) {
	ax := &fakeAX{trusted: false}
	board := &fakeBoard{count: 1}
	got := Grab(ax, board, func() error {
		board.count = 2
		board.state = clip.State{Text: "nil pointer dereference"}
		return nil
	}, func(time.Duration) {})
	if got.Kind != clip.Text || got.Text != "nil pointer dereference" || got.Via != Clipboard {
		t.Fatalf("%+v", got)
	}
	if board.restores != 0 {
		t.Fatal("selection was restored away")
	}
}

func TestUntrustedEmptyAsksForPermission(t *testing.T) {
	got := Grab(&fakeAX{}, &fakeBoard{count: 1}, func() error { return nil }, func(time.Duration) {})
	if got.Kind != Permission {
		t.Fatalf("%+v", got)
	}
}
