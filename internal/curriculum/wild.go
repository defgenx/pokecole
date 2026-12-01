package curriculum

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/adelvecchio/pokecole/internal/progress"
)

// The tall grass ("les hautes herbes"): arcade Pokémon with a syllable split
// in data/arcade.json can be met and caught by reading their name. A name
// enters the grass at the first episode whose taught graphemes read it the
// way the full alphabet does — before that, greedy segmentation would teach a
// wrong reading (Loupio as l-o-u-p-i-o before "ou" exists).

// Wild reports whether an arcade Pokémon can appear in the tall grass.
func (p Pokemon) Wild() bool { return len(p.Syllables) > 0 && !p.Water }

// Fish reports whether an arcade Pokémon lives in the water: met only with
// the fishing rod (README « La pêche »). Same reading rules as the grass.
func (p Pokemon) Fish() bool { return len(p.Syllables) > 0 && p.Water }

// RodFrom is the first route that can earn the fishing rod; RodStars the
// stars needed on it or any later route — 4 is at least 90 % right first try.
const (
	RodFrom  = "ep13"
	RodStars = 4
)

// GrantRod is the fishing rod among the parent's early unlocks
// (progress.Settings.Granted); GrantGame prefixes a mini-game's id there.
const (
	GrantRod  = "rod"
	GrantGame = "game:"
)

// HasRod reports whether the child can fish: the rod earned, or lent ahead
// of the story by the parent.
func (c *Curriculum) HasRod(st progress.State) bool {
	return c.RodEarned(st) || st.Settings.Has(GrantRod)
}

// RodLent reports that he fishes with a rod he has not earned yet.
func (c *Curriculum) RodLent(st progress.State) bool {
	return st.Settings.Has(GrantRod) && !c.RodEarned(st)
}

// RodEarned reports whether the Pêcheur's challenge is met (free play: always).
func (c *Curriculum) RodEarned(st progress.State) bool {
	if st.Settings.FreePlay {
		return true
	}
	from := c.Index(RodFrom)
	if from < 0 {
		return false
	}
	for _, ep := range c.Episodes[from:] {
		if st.Episodes[ep.ID].BestStars >= RodStars {
			return true
		}
	}
	return false
}

// allGraphemes is every grapheme, longest first, as KnownGraphemes orders them.
func (c *Curriculum) allGraphemes() []string {
	return c.KnownGraphemes(len(c.Episodes) - 1)
}

// WildUnlock is the index of the first episode after which the name reads
// correctly, or -1 if no episode ever teaches it. The arcade roster is
// worked out once: every state request asks for all of it.
func (c *Curriculum) WildUnlock(p Pokemon) int {
	c.wildOnce.Do(func() {
		c.wildAt = make(map[string]int, len(c.Arcade))
		for _, a := range c.Arcade {
			c.wildAt[a.Name] = c.wildUnlock(a)
		}
	})
	if at, ok := c.wildAt[p.Name]; ok {
		return at
	}
	return c.wildUnlock(p)
}

func (c *Curriculum) wildUnlock(p Pokemon) int {
	full, err := Segment(p.Name, c.allGraphemes())
	if err != nil {
		return -1
	}
	for i := range c.Episodes {
		got, err := Segment(p.Name, c.KnownGraphemes(i))
		if err == nil && strings.Join(got, "|") == strings.Join(full, "|") {
			return i
		}
	}
	return -1
}

// WildPool is every tall-grass Pokémon readable once episode lastDone is done.
func (c *Curriculum) WildPool(lastDone int) []Pokemon {
	var out []Pokemon
	for _, p := range c.Arcade {
		if !p.Wild() {
			continue
		}
		if at := c.WildUnlock(p); at >= 0 && at <= lastDone {
			out = append(out, p)
		}
	}
	return out
}

// WildTotal counts the Pokémon the tall grass can ever offer.
func (c *Curriculum) WildTotal() int {
	n := 0
	for _, p := range c.Arcade {
		if p.Wild() && c.WildUnlock(p) >= 0 {
			n++
		}
	}
	return n
}

/* The calcul world's grass and water (README « Les herbes du calcul »): the
   same Pokémon, met by calculating instead of reading their name. */

const (
	// mathWildFirst is how many grass (and water) Pokémon the first calcul
	// route opens; the rest arrive evenly along the calcul course.
	mathWildFirst = 3
	// mathWildRoutes is how many of the last completed routes an encounter
	// draws its calculations from.
	mathWildRoutes = 4
	// MathWildRounds is the number of calculations of one encounter.
	MathWildRounds = 3
)

// mathDone counts the calcul stops completed (free play: all of them).
func (c *Curriculum) mathDone(st progress.State) int {
	if st.Settings.Rules(progress.WorldCalcul).FreePlay {
		return len(c.Maths)
	}
	n := 0
	for _, ep := range c.Maths {
		if st.Episodes[ep.ID].Completions > 0 {
			n++
		}
	}
	return n
}

// MathWild is the set of wild Pokémon the calcul world offers: none before
// its first route, then a share of the grass and of the water that grows
// with every calcul stop, in the order reading opens them.
func (c *Curriculum) MathWild(st progress.State) map[int]bool {
	out := map[int]bool{}
	done := c.mathDone(st)
	if done == 0 {
		return out
	}
	type entry struct {
		id, at int
	}
	var grass, water []entry
	for _, p := range c.Arcade {
		at := c.WildUnlock(p)
		switch {
		case at < 0:
		case p.Wild():
			grass = append(grass, entry{p.ID, at})
		case p.Fish():
			water = append(water, entry{p.ID, at})
		}
	}
	for _, group := range [][]entry{grass, water} {
		sort.SliceStable(group, func(i, j int) bool { return group[i].at < group[j].at })
		n := (len(group)*done + len(c.Maths) - 1) / len(c.Maths)
		for _, e := range group[:min(len(group), max(mathWildFirst, n))] {
			out[e.id] = true
		}
	}
	return out
}

// WildMathItems draws the calculations of one calcul-world encounter from
// the skills of the last routes he completed (route 1 before any, in free
// play), and ends on one of their word problems. Comparisons stay out, as
// in the fight: they need their own line.
func (c *Curriculum) WildMathItems(st progress.State) []Item {
	var routes []Episode
	for _, ep := range c.Maths {
		if !ep.Legendary && st.Episodes[ep.ID].Completions > 0 {
			routes = append(routes, ep)
		}
	}
	if len(routes) == 0 && len(c.Maths) > 0 {
		routes = c.Maths[:1]
	}
	if len(routes) == 0 {
		return nil
	}
	routes = routes[max(0, len(routes)-mathWildRoutes):]
	var skills []Skill
	for _, ep := range routes {
		for _, sk := range ep.Skills {
			if !comparison(sk.Kind) {
				skills = append(skills, sk)
			}
		}
	}
	if len(skills) == 0 {
		return nil
	}
	nChoices := mathChoices(routes[len(routes)-1].Level)
	var out []Item
	seen := map[string]bool{}
	for tries := 0; len(out) < MathWildRounds && tries < 20*MathWildRounds; tries++ {
		for _, q := range c.draw(skills[rand.IntN(len(skills))], 1) {
			if !seen[q.id] {
				seen[q.id] = true
				out = append(out, c.mathItem(q, nChoices))
			}
		}
	}
	// The last round is a word problem of one of those routes, read aloud.
	var withProblems []Episode
	for _, ep := range routes {
		if len(ep.Problems) > 0 {
			withProblems = append(withProblems, ep)
		}
	}
	if len(withProblems) > 0 && len(out) == MathWildRounds {
		ep := withProblems[rand.IntN(len(withProblems))]
		out[len(out)-1] = c.problemItem(&ep, rand.IntN(len(ep.Problems)), nChoices)
	}
	return out
}

var vowelGraphemes = map[string]bool{
	"a": true, "i": true, "o": true, "u": true, "é": true, "è": true, "ê": true, "e": true, "y": true,
	"ou": true, "oo": true, "oi": true, "on": true, "om": true, "an": true, "am": true, "en": true,
	"in": true, "ain": true, "oin": true, "ien": true, "ui": true, "au": true, "eau": true, "eu": true,
	"ai": true, "ei": true, "er": true, "ge": true, "gi": true, "ce": true, "ci": true,
}

var nasalGraphemes = map[string]bool{
	"on": true, "om": true, "an": true, "am": true, "en": true, "in": true, "ain": true, "oin": true, "ien": true,
}

// readingTraps lists why a correctly segmented name would still be read
// wrong: the classes of mistakes the decodability check cannot see.
func readingTraps(gs []string) []string {
	var out []string
	for k, g := range gs {
		var prev, next string
		if k > 0 {
			prev = gs[k-1]
		}
		if k+1 < len(gs) {
			next = gs[k+1]
		}
		switch {
		case nasalGraphemes[g] && next != "" && (vowelGraphemes[next] || strings.ContainsAny(next[:1], "aeiouy")):
			out = append(out, "nasale suivie d'une voyelle ("+g+next+")")
		case g == "er" && next != "":
			out = append(out, "er au milieu du mot")
		case g == "s" && vowelGraphemes[prev] && vowelGraphemes[next]:
			out = append(out, "s entre deux voyelles (= z)")
		case (g == "c" || g == "g") && next != "" && strings.ContainsAny(next, "eiyéèê") && strings.IndexAny(next, "eiyéèê") == 0:
			out = append(out, g+" devant e/i")
		case g == "y" && vowelGraphemes[prev]:
			out = append(out, "y après une voyelle")
		}
	}
	return out
}

func (c *Curriculum) validateWild() []error {
	var errs []error
	all := c.allGraphemes()
	for _, p := range c.Arcade {
		if !p.Wild() && !p.Fish() {
			continue
		}
		where := fmt.Sprintf("arcade.json: %s (#%d)", p.Name, p.ID)
		if strings.ToLower(strings.Join(p.Syllables, "")) != strings.ToLower(p.Name) {
			errs = append(errs, fmt.Errorf("%s: découpage %v ne recompose pas le nom", where, p.Syllables))
		}
		// A say_as that only spells a mute e out ("Mateuloutre") keeps the
		// reading: the voice swallows that e, the child does not.
		if p.SayAs != "" && !strings.EqualFold(strings.ReplaceAll(p.SayAs, "eu", "e"), p.Name) {
			errs = append(errs, fmt.Errorf("%s: un nom qui a besoin d'un say_as ne se lit pas tel quel, retire ses syllabes", where))
		}
		gs, err := Segment(p.Name, all)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %v", where, err))
			continue
		}
		for _, t := range readingTraps(gs) {
			errs = append(errs, fmt.Errorf("%s: piège de lecture — %s", where, t))
		}
	}
	return errs
}

// LastDone is the index of the furthest completed episode, -1 if none. The
// admin's free play counts the whole course as done: every place on the map
// (Tower, trainers, grass, mini-games' material, exams) opens with it.
func (c *Curriculum) LastDone(st progress.State) int {
	if st.Settings.FreePlay {
		return len(c.Episodes) - 1
	}
	last := -1
	for i, ep := range c.Episodes {
		if st.Episodes[ep.ID].Completions > 0 {
			last = i
		}
	}
	return last
}
