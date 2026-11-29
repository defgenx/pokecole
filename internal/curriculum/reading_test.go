package curriculum

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// web/reading.js decides what the child sees greyed and how words are cut
// into coloured syllables. Its pure functions run under node: skipped where
// node is not installed.
func TestReadingRules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	const script = `
const { muteMask, readPieces } = require("../../web/reading.js");
const grey = (w) => { const m = muteMask(w); return [...w].map((c, i) => (m[i] ? "[" + c + "]" : c)).join(""); };
const cut = (w) => readPieces(w).map((p) => (p.sep ? "<" + p.t + ">" : p.t)).join("-");
const input = JSON.parse(process.argv[1]);
console.log(JSON.stringify({ grey: input.grey.map(grey), cut: input.cut.map(cut) }));`
	grey := map[string]string{
		// A final e after a sounded vowel; the little words keep theirs.
		"Rage": "Rag[e]", "Fée": "Fé[e]", "Ailes": "Ail[e][s]", "une": "un[e]", "le": "le", "que": "que", "les": "les",
		// h is silent unless it makes ch, ph or sh — in th and rh too.
		"Huit": "[H]uit", "Électhor": "Élect[h]or", "Rhinocorne": "R[h]inocorn[e]", "Pikachu": "Pikachu", "Photo": "Photo", "Qwilfish": "Qwilfish",
		// Silent endings are a list; most names say their last consonant.
		"Aspicot": "Aspico[t]", "Roucoups": "Roucou[p][s]", "Feunard": "Feunar[d]", "Osselait": "Osselai[t]",
		"Caninos": "Caninos", "Onix": "Onix", "Parasect": "Parasect", "Wattouat": "Wattouat", "Chanter": "Chanter",
	}
	cut := map[string]string{
		"utilise": "u-ti-li-se", "Pikachu": "Pi-ka-chu", "pluie": "pluie", "queue": "queue", "chien": "chien",
		"évolution": "é-vo-lu-tion", "l'arbre": "l'ar-bre", "aujourd'hui": "au-jour-d'hui", "Rayquaza": "Ray-qua-za",
		"Tonnerre": "To-nne-rre", "Embrylex": "Em-bry-lex", "Cizayox": "Ci-za-yox",
		"Pikachu adore Sacha.": "Pi-ka-chu-< >-a-do-re-< >-Sa-cha-<.>", "Ho-Oh": "Ho-<->-Oh",
	}
	in := struct {
		Grey []string `json:"grey"`
		Cut  []string `json:"cut"`
	}{}
	for w := range grey {
		in.Grey = append(in.Grey, w)
	}
	for w := range cut {
		in.Cut = append(in.Cut, w)
	}
	arg, _ := json.Marshal(in)
	out, err := exec.Command(node, "-e", script, string(arg)).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got struct {
		Grey []string `json:"grey"`
		Cut  []string `json:"cut"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for i, w := range in.Grey {
		if got.Grey[i] != grey[w] {
			t.Errorf("silent letters of %q: %s, want %s", w, got.Grey[i], grey[w])
		}
	}
	for i, w := range in.Cut {
		if got.Cut[i] != cut[w] {
			t.Errorf("syllables of %q: %s, want %s", w, got.Cut[i], cut[w])
		}
	}
}
