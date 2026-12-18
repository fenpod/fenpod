package vminput

import "testing"

func TestParseKeyCombo(t *testing.T) {
	codes, err := ParseKeyCombo("ctrl-alt-delete")
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 3 || codes[0] != "ctrl" || codes[2] != "delete" {
		t.Fatalf("%v", codes)
	}
	codes, err = ParseKeyCombo("win+r")
	if err != nil || codes[0] != "meta_l" || codes[1] != "r" {
		t.Fatalf("%v %v", codes, err)
	}
}

func TestTextToKeyChords(t *testing.T) {
	chords, err := TextToKeyChords("Ab!")
	if err != nil {
		t.Fatal(err)
	}
	if len(chords) != 3 || chords[0][0] != "shift" || chords[2][0] != "shift" {
		t.Fatalf("%v", chords)
	}
}

func TestPixelToAbs(t *testing.T) {
	v, err := PixelToAbs(0, 100)
	if err != nil || v < 0 {
		t.Fatalf("%d %v", v, err)
	}
}
