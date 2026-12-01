package curriculum

import (
	"fmt"
	"math/rand/v2"
	"sort"
)

// Money and the clock (README « La monnaie et l'heure »): coins and notes to
// add up, a clock face to read.

// euroPieces are the coins and notes in play, in euros.
var euroPieces = []int{50, 20, 10, 5, 2, 1}

// maxPieces is how many coins and notes one question shows.
const maxPieces = 7

// euros writes an amount as its tile shows it.
func euros(n int) string { return Digits(n) + " €" }

// purse splits an amount into coins and notes, biggest first: a draw among
// the two biggest that fit, never the amount as a single piece when two can
// make it.
func purse(n int) []int {
	for range 20 {
		var out []int
		left := n
		for left > 0 && len(out) <= maxPieces {
			var fit []int
			for _, p := range euroPieces {
				if p <= left && (p < n || n == 1) && len(fit) < 2 {
					fit = append(fit, p)
				}
			}
			p := fit[rand.IntN(len(fit))]
			out = append(out, p)
			left -= p
		}
		if left == 0 && len(out) <= maxPieces {
			sort.Sort(sort.Reverse(sort.IntSlice(out)))
			return out
		}
	}
	return nil
}

func genMonnaie(c *Curriculum, s Skill) (question, bool) {
	n, ok := s.pick(max(1, s.Min), s.Max)
	if !ok {
		return question{}, false
	}
	pieces := purse(n)
	if pieces == nil {
		return question{}, false
	}
	// The mistakes: one coin off, the pieces counted instead of added.
	// Drawn in any order: the tiles take the first ones, and the right amount
	// must not always sit between its two neighbours.
	var near []string
	for _, v := range []int{len(pieces), n + 1, n - 1, n + 2, n - 2, n + 10, n + 5} {
		if v > 0 && v != n {
			near = append(near, euros(v))
		}
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("mon:%d", n), label: euros(n), nearLabels: near,
		q:   MathQ{Coins: pieces},
		say: []any{n},
	}, true
}

// clockLabel writes an hour as its tile shows it: "3 h", "3 h 30".
func clockLabel(h, m int) string {
	h = (h+11)%12 + 1
	if m == 0 {
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %02d", h, m)
}

// genHeure draws an hour on the grid of Skill.Step minutes (60: o'clock
// only, 30: half hours, 15: quarters, 5).
func genHeure(c *Curriculum, s Skill) (question, bool) {
	step := s.Step
	if step <= 0 || step > 60 || 60%step != 0 {
		step = 60
	}
	h := 1 + rand.IntN(12)
	m := step * rand.IntN(60/step)
	// The mistakes: the two hands swapped, the hour before or after (at half
	// past, the short hand sits between two numbers), the minutes misread.
	// Every wrong tile stays on the skill's grid: no "12 h 35" while he only
	// reads o'clock.
	swapped := clockLabel(m/5, 0)
	if h%12*5%step == 0 {
		swapped = clockLabel(m/5, h%12*5)
	}
	near := []string{
		swapped, clockLabel(h+1, m), clockLabel(h-1, m),
		clockLabel(h, (m+30)%60/step*step), clockLabel(h, (m+step)%60), clockLabel(h+2, m),
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("hr:%d:%02d", h, m), label: clockLabel(h, m), nearLabels: near,
		q: MathQ{Clock: []int{h, m}},
	}, true
}
