package curriculum

import "fmt"

// MathHelp draws a calculation as tokens to count, shown once a wrong tile is
// tapped (README « Le coup de pouce »).
type MathHelp struct {
	// Cols is the width of a row: 5 with Tens, else the size of a group.
	Cols int `json:"cols"`
	// Tens: rows of five, two rows making a ten.
	Tens bool `json:"tens,omitempty"`
	// Cells, row after row: HelpA, HelpB, HelpGone or HelpEmpty.
	Cells []int `json:"cells"`
}

const (
	HelpEmpty = 0 // a place to fill: what is missing to reach the total
	HelpA     = 1 // a token of the first colour
	HelpB     = 2 // a token of the second colour
	HelpGone  = 3 // a token taken away

	helpMax    = 20 // tokens he can still count one by one
	helpGroups = 50 // tokens drawn as equal groups
)

// mathHelp is the drawing for a review key, nil when the numbers are too big
// to count or the question is not a calculation.
func mathHelp(id string) *MathHelp {
	var a, b int
	run := func(cols int, runs ...int) *MathHelp {
		h := &MathHelp{Cols: cols, Tens: true}
		for i := 0; i < len(runs); i += 2 {
			for range runs[i+1] {
				h.Cells = append(h.Cells, runs[i])
			}
		}
		return h
	}
	// groups draws rows of equal size, one colour then the other, wider than tall.
	groups := func(rows, size int) *MathHelp {
		if rows > size {
			rows, size = size, rows
		}
		if rows < 1 || size < 1 || size > 10 || rows*size > helpGroups {
			return nil
		}
		h := &MathHelp{Cols: size}
		for r := range rows {
			for range size {
				h.Cells = append(h.Cells, HelpA+r%2)
			}
		}
		return h
	}
	switch {
	case scan(id, "add:%d+%d", &a, &b) && a+b <= helpMax && a+b > 0:
		return run(5, HelpA, a, HelpB, b)
	case scan(id, "dbl:%d", &a) && a > 0 && 2*a <= helpMax:
		return run(5, HelpA, a, HelpB, a)
	case scan(id, "sub:%d-%d", &a, &b) && a <= helpMax && b <= a && a > 0:
		return run(5, HelpA, a-b, HelpGone, b)
	case scan(id, "cpl:%d>%d", &a, &b) && b <= helpMax && a <= b && b > 0:
		return run(5, HelpA, a, HelpEmpty, b-a)
	case scan(id, "moit:%d", &a) && a > 0 && a%2 == 0 && a <= helpMax:
		return groups(2, a/2)
	case scan(id, "mul:%dx%d", &a, &b):
		return groups(a, b)
	case scan(id, "div:%d/%d", &a, &b) && b > 0 && a%b == 0:
		return groups(a/b, b)
	}
	return nil
}

// scan reads a whole key: Sscanf alone accepts a prefix ("add:3+4" for "dadd").
func scan(id, format string, args ...any) bool {
	n, err := fmt.Sscanf(id, format, args...)
	if err != nil || n != len(args) {
		return false
	}
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = *a.(*int)
	}
	return fmt.Sprintf(format, vals...) == id
}
