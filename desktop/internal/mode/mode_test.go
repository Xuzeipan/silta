package mode

import "strings"
import "testing"

func TestLabelsAgreeAndDoNotMix(t *testing.T) {
	online := Present(Online)
	if online.Tray != online.Corner {
		t.Fatalf("tray %q and corner %q disagree", online.Tray, online.Corner)
	}
	for _, s := range []string{online.Tray, online.Corner, online.Channel} {
		if strings.Contains(s, "本地") {
			t.Fatalf("online label %q mentions 本地", s)
		}
	}
	local := Present(Local)
	if local.Tray != local.Corner {
		t.Fatalf("tray %q and corner %q disagree", local.Tray, local.Corner)
	}
	for _, s := range []string{local.Tray, local.Corner, local.Channel} {
		if strings.Contains(s, "在线") {
			t.Fatalf("local label %q mentions 在线", s)
		}
	}
	if local.Channel != "本地 Ollama" || online.Channel != "在线" {
		t.Fatalf("channels local=%q online=%q", local.Channel, online.Channel)
	}
}

func TestNormalize(t *testing.T) {
	if Normalize("online") != Online || Normalize("local") != Local || Normalize("nope") != Local {
		t.Fatal(Normalize("online"), Normalize("local"), Normalize("nope"))
	}
}
