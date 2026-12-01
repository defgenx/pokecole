package curriculum

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adelvecchio/pokecole/internal/progress"
)

func TestNumberWords(t *testing.T) {
	for n, want := range map[int]string{
		0: "zéro", 7: "sept", 16: "seize", 17: "dix-sept", 20: "vingt", 21: "vingt et un",
		34: "trente-quatre", 70: "soixante-dix", 71: "soixante et onze", 77: "soixante-dix-sept",
		80: "quatre-vingts", 81: "quatre-vingt-un", 90: "quatre-vingt-dix", 99: "quatre-vingt-dix-neuf",
		100: "cent", 101: "cent un", 200: "deux cents", 234: "deux cent trente-quatre",
		580: "cinq cent quatre-vingts", 1000: "mille", 2050: "deux mille cinquante",
		9999: "neuf mille neuf cent quatre-vingt-dix-neuf", 10000: "dix mille",
	} {
		if got := NumberWords(n); got != want {
			t.Errorf("NumberWords(%d) = %q, want %q", n, got, want)
		}
	}
	if got := Digits(12345); got != "12 345" {
		t.Errorf("Digits(12345) = %q", got)
	}
}

// number reads a whole-number label back ("2 345" → 2345).
func number(t *testing.T, label string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.ReplaceAll(label, " ", ""))
	if err != nil {
		t.Fatalf("label %q is not a number", label)
	}
	return n
}

// value reads any number the game writes — "2 345", "2,5", "3/4" — as an
// exact fraction.
func value(s string) (*big.Rat, bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", ".")
	return new(big.Rat).SetString(s)
}

// solve computes a written calculation, whatever its numbers: "3 + ? = 10",
// "moitié de 8 = ?", "1/5 + 2/5 = ?", "3/4 de 20 = ?", "25 % de 80 = ?",
// "3/10 = ?". ok is false for a form it does not know.
func solve(show string) (*big.Rat, bool) {
	// The thin space inside a number would split it in two fields.
	f := strings.Fields(strings.ReplaceAll(show, "\u202f", ""))
	half := big.NewRat(1, 2)
	switch {
	case len(f) == 5 && f[0] == "moitié":
		n, ok := value(f[2])
		return n.Mul(n, half), ok
	case len(f) == 5 && f[1] == "de": // 3/4 de 20 = ?
		a, ok1 := value(f[0])
		b, ok2 := value(f[2])
		return a.Mul(a, b), ok1 && ok2
	case len(f) == 6 && f[1] == "%": // 25 % de 80 = ?
		p, ok1 := value(f[0])
		w, ok2 := value(f[3])
		return p.Mul(p, w).Mul(p, big.NewRat(1, 100)), ok1 && ok2
	case len(f) == 3 && f[1] == "=": // 3/10 = ?
		return value(f[0])
	case len(f) != 5 || f[3] != "=":
		return nil, false
	}
	a, okA := value(f[0])
	if f[2] == "?" { // a + ? = c
		c, okC := value(f[4])
		return c.Sub(c, a), okA && okC && f[1] == "+"
	}
	b, okB := value(f[2])
	if !okA || !okB {
		return nil, false
	}
	switch f[1] {
	case "+":
		return a.Add(a, b), true
	case "−":
		return a.Sub(a, b), true
	case "×":
		return a.Mul(a, b), true
	case "÷":
		return a.Quo(a, b), b.Sign() != 0
	}
	return nil, false
}

// Every calcul session is playable: each question has exactly one right
// tile among different numbers, the right tile is the true result, every
// instruction has a voice line, and there is a fight to win.
func TestMathSessionsAreSound(t *testing.T) {
	c := loadCur(t)
	if len(c.Maths) == 0 {
		t.Fatal("no calcul episode in data/maths")
	}
	spoken := map[string]bool{}
	for _, p := range UIPhrases {
		spoken[p] = true
	}
	for i := range c.Maths {
		ep := &c.Maths[i]
		for round := 0; round < 25; round++ {
			s := c.BuildMathSession(ep, emptyState(), testNow)
			var fight *Fight
			drills := 0
			for _, a := range s.Activities {
				if a.Instruction != "" && !spoken[a.Instruction] {
					t.Fatalf("%s: consigne %q absente de UIPhrases", ep.ID, a.Instruction)
				}
				items := a.Items
				if a.Fight != nil {
					fight, items = a.Fight, a.Fight.Rounds
				} else if a.Kind == "calcul" {
					drills++
				}
				for _, it := range items {
					checkMathItem(t, ep.ID, it)
					if a.Fight != nil && (strings.HasPrefix(it.ID, "cmp:") || strings.HasPrefix(it.ID, "dcmp:")) {
						t.Fatalf("%s: the fight asks a comparison, which its one instruction cannot explain", ep.ID)
					}
				}
			}
			if drills == 0 {
				t.Fatalf("%s: no question screen", ep.ID)
			}
			if fight == nil || len(fight.Rounds) < fight.HP {
				t.Fatalf("%s: fight missing or shorter than its hit points", ep.ID)
			}
			if last := s.Activities[len(s.Activities)-1].Kind; last != "recompense" && last != "badge" {
				t.Fatalf("%s: ends on %q", ep.ID, last)
			}
		}
	}
}

func checkMathItem(t *testing.T, ep string, it Item) {
	t.Helper()
	if it.Math == nil || it.ID == "" {
		t.Fatalf("%s: item %q is not a calcul question", ep, it.ID)
	}
	seen, right := map[string]bool{}, ""
	for _, ch := range it.Choices {
		if seen[ch.Label] || ch.Label == "" {
			t.Fatalf("%s %s: tile %q twice or empty", ep, it.ID, ch.Label)
		}
		seen[ch.Label] = true
		if ch.Correct {
			if right != "" {
				t.Fatalf("%s %s: two right tiles", ep, it.ID)
			}
			right = ch.Label
		}
	}
	if right == "" || len(it.Choices) < 2 {
		t.Fatalf("%s %s: %d tile(s), right one missing", ep, it.ID, len(it.Choices))
	}
	// No wrong tile is worth the right one (0,5 next to 0,50), and none is negative.
	rightVal, isNumber := value(right)
	for _, ch := range it.Choices {
		if v, ok := value(ch.Label); ok && v.Sign() < 0 {
			t.Fatalf("%s %s: negative tile %s", ep, it.ID, ch.Label)
		} else if ok && isNumber && !ch.Correct && v.Cmp(rightVal) == 0 {
			t.Fatalf("%s %s: wrong tile %s is worth the right one %s", ep, it.ID, ch.Label, right)
		}
	}
	m, kind := it.Math, strings.SplitN(it.ID, ":", 2)[0]
	switch {
	case kind == "divr": // 17 ÷ 5 = ? → "3 reste 2"
		var n, d, q, r int
		show := strings.ReplaceAll(m.Show, " ", "")
		if _, err := fmt.Sscanf(show, "%d ÷ %d = ?", &n, &d); err != nil {
			t.Fatalf("%s %s: %q", ep, it.ID, m.Show)
		}
		if _, err := fmt.Sscanf(right, "%d reste %d", &q, &r); err != nil || d*q+r != n || r < 0 || r >= d {
			t.Fatalf("%s %s: %q is not %s", ep, it.ID, m.Show, right)
		}
	case kind == "mult": // table de 6 : ? → the only multiple among the tiles
		var table int
		if _, err := fmt.Sscanf(m.Show, "table de %d : ?", &table); err != nil {
			t.Fatalf("%s %s: %q", ep, it.ID, m.Show)
		}
		for _, ch := range it.Choices {
			if (number(t, ch.Label)%table == 0) != ch.Correct {
				t.Fatalf("%s %s: tile %s in the table of %d", ep, it.ID, ch.Label, table)
			}
		}
	case m.Show != "":
		if want, ok := solve(m.Show); !ok || !isNumber || want.Cmp(rightVal) != 0 {
			t.Fatalf("%s %s: %q answers %v, the right tile says %s", ep, it.ID, m.Show, want, right)
		}
	case m.Count > 0:
		if m.Count != number(t, right) || m.Sprite == "" {
			t.Fatalf("%s %s: %d Pokémon shown, right tile %s", ep, it.ID, m.Count, right)
		}
	case m.Blocks != nil:
		if n := m.Blocks[0]*1000 + m.Blocks[1]*100 + m.Blocks[2]*10 + m.Blocks[3]; n != number(t, right) {
			t.Fatalf("%s %s: blocks show %d, right tile %s", ep, it.ID, n, right)
		}
	case m.Frac != nil:
		if len(m.Frac) != 2 || m.Frac[0] < 1 || m.Frac[0] >= m.Frac[1] || right != fracLabel(m.Frac[0], m.Frac[1]) {
			t.Fatalf("%s %s: bar %v, right tile %s", ep, it.ID, m.Frac, right)
		}
	case m.Coins != nil:
		sum := 0
		for _, p := range m.Coins {
			sum += p
		}
		if len(m.Coins) > maxPieces || right != euros(sum) {
			t.Fatalf("%s %s: %v make %d €, right tile %s", ep, it.ID, m.Coins, sum, right)
		}
	case m.Clock != nil:
		if len(m.Clock) != 2 || m.Clock[0] < 1 || m.Clock[0] > 12 || m.Clock[1] < 0 || m.Clock[1] > 59 || right != clockLabel(m.Clock[0], m.Clock[1]) {
			t.Fatalf("%s %s: clock %v, right tile %s", ep, it.ID, m.Clock, right)
		}
	case m.Seq != nil:
		checkSequence(t, ep, it, number(t, right))
	case m.Listen:
		if it.Audio == "" {
			t.Fatalf("%s %s: nothing to listen to", ep, it.ID)
		}
	case kind == "cmp" || kind == "dcmp":
		biggest := strings.HasPrefix(strings.SplitN(it.ID, ":", 2)[1], "max")
		for _, ch := range it.Choices {
			v, ok := value(ch.Label)
			if !ok || (biggest && v.Cmp(rightVal) > 0) || (!biggest && v.Cmp(rightVal) < 0) {
				t.Fatalf("%s %s: %s beats the right tile %s", ep, it.ID, ch.Label, right)
			}
		}
	default:
		t.Fatalf("%s %s: nothing is shown", ep, it.ID)
	}
}

// A sequence keeps one step from end to end once its hole is filled.
func checkSequence(t *testing.T, ep string, it Item, right int) {
	t.Helper()
	var nums []int
	holes := 0
	for _, s := range it.Math.Seq {
		if s == "?" {
			holes++
			nums = append(nums, right)
		} else {
			nums = append(nums, number(t, s))
		}
	}
	if holes != 1 || len(nums) < 3 {
		t.Fatalf("%s %s: sequence %v", ep, it.ID, it.Math.Seq)
	}
	for i := 2; i < len(nums); i++ {
		if nums[i]-nums[i-1] != nums[1]-nums[0] || nums[1] == nums[0] {
			t.Fatalf("%s %s: %v is not a regular sequence", ep, it.ID, nums)
		}
	}
}

// A missed calculation comes back in the next session's warm-up, rebuilt
// from its review key alone.
func TestMissedCalculationsComeBack(t *testing.T) {
	c := loadCur(t)
	st := emptyState()
	long := testNow.Add(-48 * time.Hour)
	ids := []string{"add:3+4", "sub:9-2", "mul:6x7", "div:42/6", "cpl:3>10"}
	answers := map[string]int{"add:3+4": 7, "sub:9-2": 7, "mul:6x7": 42, "div:42/6": 7, "cpl:3>10": 7}
	for _, id := range ids {
		st.Items[id] = progress.Item{Box: 0, Seen: 1, LastSeen: long}
		q, ok := c.questionOf(id)
		if !ok || q.answer != answers[id] || q.id != id {
			t.Errorf("questionOf(%s) = %+v, %v", id, q.answer, ok)
		}
	}
	// What the reading course tracks never leaks into a calcul warm-up.
	st.Items["mot:Otaria"] = progress.Item{Box: 0, Seen: 1, LastSeen: long}
	s := c.BuildMathSession(&c.Maths[5], st, testNow)
	var warm *Activity
	for i, a := range s.Activities {
		if a.Instruction == MathReviewHint {
			warm = &s.Activities[i]
		}
	}
	if warm == nil || len(warm.Items) != mathReview {
		t.Fatalf("no warm-up of %d due calculations: %+v", mathReview, warm)
	}
	for _, it := range warm.Items {
		if _, known := answers[it.ID]; !known {
			t.Errorf("warm-up asks %s", it.ID)
		}
	}
	// The very first route has nothing to warm up with.
	for _, a := range c.BuildMathSession(&c.Maths[0], st, testNow).Activities {
		if a.Instruction == MathReviewHint {
			t.Error("route 1 opens on a warm-up")
		}
	}
}

// An arena declares nothing: it asks the skills of its own region's routes.
func TestArenaReviewsItsRegion(t *testing.T) {
	c := loadCur(t)
	for i := range c.Maths {
		ep := &c.Maths[i]
		if !ep.Legendary {
			continue
		}
		kinds := map[string]bool{}
		for j := i - 1; j >= 0 && !c.Maths[j].Legendary; j-- {
			if c.Maths[j].Region != ep.Region {
				t.Errorf("%s reviews %s, a route of %s", ep.ID, c.Maths[j].ID, c.Maths[j].Region)
			}
			for _, sk := range c.Maths[j].Skills {
				kinds[mathKinds[sk.Kind].title] = true
			}
		}
		for _, a := range c.BuildMathSession(ep, emptyState(), testNow).Activities {
			if a.Kind == "calcul" && !kinds[a.Title] {
				t.Errorf("%s asks %q, not taught in %s", ep.ID, a.Title, ep.Region)
			}
		}
		if ep.Badge == nil {
			t.Errorf("%s: an arena without a badge", ep.ID)
		}
	}
}

// The voice says a Pokémon's name in a story the way its own clip does.
func TestVoicedRespellsPokemonNames(t *testing.T) {
	c := loadCur(t)
	got := c.voiced("Regice et Regigigas regardent Pikachu.")
	want := fmt.Sprintf("%s et %s regardent %s.", c.Pokemon[378].SayAs, c.Pokemon[486].SayAs, c.Pokemon[25].SayAs)
	if got != want {
		t.Errorf("voiced = %q, want %q", got, want)
	}
}

// Both adventures keep their catches findable: every calcul Pokémon has a
// "where" line of the calcul world.
func TestCalculPokemonSayWhere(t *testing.T) {
	c := loadCur(t)
	for _, ep := range c.Maths {
		want := MathRouteWhere
		if ep.Legendary {
			want = MathArenaWhere
		}
		if got := c.Where(ep.RewardPokemon); got != want {
			t.Errorf("%s: Where(%d) = %q", ep.ID, ep.RewardPokemon, got)
		}
	}
}

func TestNumberWordsBeyondTenThousand(t *testing.T) {
	for n, want := range map[int]string{
		13000: "treize mille", 80000: "quatre-vingt mille", 200000: "deux cent mille",
		203000: "deux cent trois mille", 306000: "trois cent six mille", 110000: "cent dix mille",
		250400: "deux cent cinquante mille quatre cents", 1000000: "un million",
		2500000: "deux millions cinq cent mille", 1000000000: "un milliard",
		3200000000: "trois milliards deux cents millions",
	} {
		if got := NumberWords(n); got != want {
			t.Errorf("NumberWords(%d) = %q, want %q", n, got, want)
		}
	}
}

// The calcul world's grass: closed before its first route, then it only
// grows, and holds every wild Pokémon once the course is done. Its
// encounters are calculations of the routes done, never a comparison.
func TestCalculGrassFollowsTheCalculCourse(t *testing.T) {
	c, err := Load("../../data")
	if err != nil {
		t.Fatal(err)
	}
	st := emptyState()
	if n := len(c.MathWild(st)); n != 0 {
		t.Fatalf("%d wild Pokémon in the calcul world before its first route", n)
	}
	prev := 0
	for _, ep := range c.Maths {
		st.Episodes[ep.ID] = progress.EpisodeStat{Completions: 1}
		pool := c.MathWild(st)
		if len(pool) < prev || len(pool) == 0 {
			t.Fatalf("after %s: %d wild Pokémon, %d before", ep.ID, len(pool), prev)
		}
		prev = len(pool)
		for range 10 {
			items := c.WildMathItems(st)
			if len(items) != MathWildRounds {
				t.Fatalf("after %s: %d calculations in an encounter", ep.ID, len(items))
			}
			if last := items[len(items)-1]; len(ep.Problems) > 0 && (!strings.HasPrefix(last.ID, "pb:") || last.Prompt == "" || last.Audio == "") {
				t.Fatalf("after %s: the encounter does not end on a word problem: %+v", ep.ID, last)
			}
			for _, it := range items {
				kind, _, _ := strings.Cut(it.ID, ":")
				right := 0
				for _, ch := range it.Choices {
					if ch.Correct {
						right++
					}
				}
				if it.Math == nil || right != 1 || kind == "cmp" || kind == "dcmp" {
					t.Fatalf("after %s: encounter question %+v", ep.ID, it)
				}
			}
		}
	}
	all := 0
	for _, p := range c.Arcade {
		if (p.Wild() || p.Fish()) && c.WildUnlock(p) >= 0 {
			all++
		}
	}
	if prev != all {
		t.Fatalf("the finished calcul course offers %d of the %d wild Pokémon", prev, all)
	}
}
