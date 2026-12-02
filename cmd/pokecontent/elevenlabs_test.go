package main

import (
	"testing"

	"github.com/adelvecchio/pokecole/internal/speech"
)

// A lone word or a line of three words gets the French context; a sentence
// carries its own French, and a bare sound has its own context.
func TestShortLine(t *testing.T) {
	for _, tc := range []struct {
		text  string
		style speech.Style
		want  bool
	}{
		{"Pikachu", speech.StyleWord, true},
		{"Normal", speech.StyleWord, true},
		{"Super !", speech.StyleNormal, true},
		{"Niveau suivant !", speech.StyleNormal, true},
		{"Termine une route.", speech.StyleNormal, true},
		{"Otaria utilise Morsure.", speech.StyleNormal, true},
		{"Pikachu utilise Tonnerre sur Otaria.", speech.StyleNormal, false},
		{"pi", speech.StyleSyllable, false},
		{"o", speech.StyleSound, false},
	} {
		if got := shortLine(tc.text, tc.style); got != tc.want {
			t.Errorf("shortLine(%q, %s) = %v, want %v", tc.text, tc.style, got, tc.want)
		}
	}
}

func TestCircumflex(t *testing.T) {
	for in, want := range map[string]string{
		"o": "ô", "do": "dô", "Do": "Dô", "pi": "pî", "lu": "lû", "ta": "tâ", "pha": "phâ",
		"ou": "ou", "eau": "eau", "oi": "oi", "qui": "qui", "beu": "beu", "on": "on",
		"tac": "tac", "Mor": "Mor", "é": "é", "zà": "zà", "": "",
	} {
		if got := circumflex(in); got != want {
			t.Errorf("circumflex(%q) = %q, want %q", in, got, want)
		}
	}
}
