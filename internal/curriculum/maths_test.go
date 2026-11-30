package curriculum

import (
	"fmt"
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

// number reads a label back ("2 345" → 2345).
func number(t *testing.T, label string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.ReplaceAll(label, " ", ""))
	if err != nil {
		t.Fatalf("label %q is not a number", label)
	}
	return n
}

// solve computes a written calculation: "3 + ? = 10" → 7, "moitié de 8 = ?" → 4.
func solve(t *testing.T, show string) (int, bool) {
	t.Helper()
	f := strings.Fields(strings.ReplaceAll(show, " ", ""))
	if len(f) == 5 && f[0] == "moitié" {
		n, _ := strconv.Atoi(f[2])
		return n / 2, true
	}
	if len(f) != 5 || f[3] != "=" {
		return 0, false
	}
	val := func(s string) int { n, _ := strconv.Atoi(s); return n }
	a, op, b, c := val(f[0]), f[1], val(f[2]), val(f[4])
	if f[2] == "?" { // a + ? = c
		return c - a, op == "+"
	}
	switch op {
	case "+":
		return a + b, true
	case "−":
		return a - b, true
	case "×":
		return a * b, true
	case "÷":
		return a / b, a%b == 0
	}
	return 0, false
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
					if a.Fight != nil && strings.HasPrefix(it.ID, "cmp:") {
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
	seen, right := map[string]bool{}, -1
	for _, ch := range it.Choices {
		if seen[ch.Label] {
			t.Fatalf("%s %s: tile %q twice", ep, it.ID, ch.Label)
		}
		seen[ch.Label] = true
		if n := number(t, ch.Label); n < 0 {
			t.Fatalf("%s %s: negative tile %d", ep, it.ID, n)
		} else if ch.Correct {
			if right >= 0 {
				t.Fatalf("%s %s: two right tiles", ep, it.ID)
			}
			right = n
		}
	}
	if right < 0 || len(it.Choices) < 2 {
		t.Fatalf("%s %s: %d tile(s), right one missing", ep, it.ID, len(it.Choices))
	}
	m := it.Math
	switch {
	case m.Show != "":
		if want, ok := solve(t, m.Show); !ok || want != right {
			t.Fatalf("%s %s: %q answers %d, the right tile says %d", ep, it.ID, m.Show, want, right)
		}
	case m.Count > 0:
		if m.Count != right || m.Sprite == "" {
			t.Fatalf("%s %s: %d Pokémon shown, right tile %d", ep, it.ID, m.Count, right)
		}
	case m.Blocks != nil:
		if n := m.Blocks[0]*1000 + m.Blocks[1]*100 + m.Blocks[2]*10 + m.Blocks[3]; n != right {
			t.Fatalf("%s %s: blocks show %d, right tile %d", ep, it.ID, n, right)
		}
	case m.Seq != nil:
		checkSequence(t, ep, it, right)
	case m.Listen:
		if it.Audio == "" {
			t.Fatalf("%s %s: nothing to listen to", ep, it.ID)
		}
	case strings.HasPrefix(it.ID, "cmp:"):
		for _, ch := range it.Choices {
			n := number(t, ch.Label)
			if (strings.HasPrefix(it.ID, "cmp:max") && n > right) || (strings.HasPrefix(it.ID, "cmp:min") && n < right) {
				t.Fatalf("%s %s: %d beats the right tile %d", ep, it.ID, n, right)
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
