package curriculum

import "testing"

func TestMathHelpDrawsTheCalculation(t *testing.T) {
	count := func(h *MathHelp, kinds ...int) int {
		n := 0
		for _, c := range h.Cells {
			for _, k := range kinds {
				if c == k {
					n++
				}
			}
		}
		return n
	}
	cases := []struct {
		id     string
		cols   int
		answer int   // what he counts
		kinds  []int // the cells that make the answer
		total  int
	}{
		{"add:3+4", 5, 7, []int{HelpA, HelpB}, 7},
		{"dbl:6", 5, 12, []int{HelpA, HelpB}, 12},
		{"sub:9-3", 5, 6, []int{HelpA}, 9},
		{"cpl:6>10", 5, 4, []int{HelpEmpty}, 10},
		{"moit:8", 4, 4, []int{HelpA}, 8},
		{"mul:3x4", 4, 12, []int{HelpA, HelpB}, 12},
		{"div:12/3", 4, 12, []int{HelpA, HelpB}, 12},
	}
	for _, tc := range cases {
		h := mathHelp(tc.id)
		if h == nil {
			t.Errorf("%s: no drawing", tc.id)
			continue
		}
		if h.Cols != tc.cols || len(h.Cells) != tc.total || count(h, tc.kinds...) != tc.answer {
			t.Errorf("%s: cols %d, %d cells, %d counted; want %d, %d, %d",
				tc.id, h.Cols, len(h.Cells), count(h, tc.kinds...), tc.cols, tc.total, tc.answer)
		}
	}
	// Too big to count, or not a calculation to count: nothing is drawn.
	for _, id := range []string{"add:34+5", "sub:45-8", "cpl:40>100", "mul:8x9", "mul:1x12", "dadd:3+4", "nb:7", "pb:c05-1", "add:0+0"} {
		if h := mathHelp(id); h != nil {
			t.Errorf("%s: drawn (%v), want nothing", id, h)
		}
	}
}

// A drill or a fight question carries its drawing; a problem never does.
func TestMathItemsCarryTheirHelp(t *testing.T) {
	c := loadCur(t)
	seen := false
	for i := range c.Maths {
		ep := &c.Maths[i]
		for _, a := range c.BuildMathSession(ep, emptyState(), testNow).Activities {
			for _, it := range a.Items {
				if it.Math == nil {
					continue
				}
				if want := mathHelp(it.ID); (want == nil) != (it.Math.Help == nil) {
					t.Fatalf("%s %s: help %v, want %v", ep.ID, it.ID, it.Math.Help, want)
				}
				seen = seen || it.Math.Help != nil
			}
		}
	}
	if !seen {
		t.Fatal("no calcul item carries a drawing")
	}
}
