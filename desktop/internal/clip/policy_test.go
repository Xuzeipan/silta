package clip

import "testing"

func TestDecideKeepsSelection(t *testing.T) {
	d := Decide(State{Text: "nil pointer dereference"}, true)
	if d.Kind != Text || d.Restore || d.Text != "nil pointer dereference" {
		t.Fatalf("%+v", d)
	}
}

func TestDecideSkipsConcealedAndRestores(t *testing.T) {
	d := Decide(State{Concealed: true, Text: "should-not-be-here"}, true)
	if d.Kind != Concealed || !d.Restore || d.Text != "" {
		t.Fatalf("concealed decision leaked text: %+v", d)
	}
}

func TestDecideIgnoresUnchangedClipboard(t *testing.T) {
	d := Decide(State{Text: "previous clipboard"}, false)
	if d.Kind != Empty || d.Restore || d.Text != "" {
		t.Fatalf("unchanged clipboard was treated as a selection: %+v", d)
	}
}

func TestDecideRestoresEmptyCopy(t *testing.T) {
	d := Decide(State{}, true)
	if d.Kind != Empty || !d.Restore {
		t.Fatalf("%+v", d)
	}
}
