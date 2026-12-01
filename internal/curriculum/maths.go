package curriculum

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/adelvecchio/pokecole/internal/progress"
	"github.com/adelvecchio/pokecole/internal/speech"
)

// The calcul adventure (README « Le monde du calcul »): a second course next
// to the reading one, data/maths/*.json. A maths episode declares skills, not
// questions — the questions are drawn at every session.

// SubjectMaths marks an episode of the calcul adventure.
const SubjectMaths = "calcul"

// Skill is one kind of exercise and the numbers it may use. Which fields
// matter depends on Kind — see the mathKinds table and README.
type Skill struct {
	Kind string `json:"kind"`
	// Min, Max bound the numbers in play (the total for an addition, the
	// starting number for a subtraction).
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
	// Step keeps every number on a grid: 10 for whole tens, 100 for hundreds.
	Step int `json:"step,omitempty"`
	// BMax caps the second operand: 34 + 5 rather than 34 + 25.
	BMax int `json:"b_max,omitempty"`
	// To is a complement's target: 3 + ? = 10.
	To int `json:"to,omitempty"`
	// Back counts a sequence down instead of up.
	Back bool `json:"back,omitempty"`
	// Tables are the multiplication tables (the divisors, for a division).
	Tables []int `json:"tables,omitempty"`
	// Decimals is how many digits follow the comma (1 or 2) in the decimal
	// kinds.
	Decimals int `json:"decimals,omitempty"`
	// Numbers is a fixed list to draw from. Required above 100 for the kinds
	// that say the number aloud: each one is a voice clip.
	Numbers []int `json:"numbers,omitempty"`
}

// Problem is a short word problem, read aloud to the child.
type Problem struct {
	Text    string `json:"text"`
	Answer  int    `json:"answer"`
	Pokemon int    `json:"pokemon,omitempty"`
}

// MathQ is what a maths question draws besides its answer tiles.
type MathQ struct {
	// Show is the written question: "3 + 2 = ?".
	Show string `json:"show,omitempty"`
	// Count Pokémon (Sprite) to count.
	Count  int    `json:"count,omitempty"`
	Sprite string `json:"sprite,omitempty"`
	// Blocks are base-ten blocks: thousands, hundreds, tens, units.
	Blocks []int `json:"blocks,omitempty"`
	// Seq is a number sequence with one "?" hole.
	Seq []string `json:"seq,omitempty"`
	// Frac is a bar cut in Frac[1] equal parts, Frac[0] of them coloured.
	Frac []int `json:"frac,omitempty"`
	// Listen: the question is only heard (the item's audio).
	Listen bool `json:"listen,omitempty"`
	// Say are the clips chained once the answer is found: "trois plus deux
	// égale cinq". Empty when a number has no clip.
	Say []string `json:"say,omitempty"`
	// Coins are the coins and notes to add up, in euros, biggest first.
	Coins []int `json:"coins,omitempty"`
	// Clock is a clock face: the hour (1–12) and the minutes.
	Clock []int `json:"clock,omitempty"`
	// Help draws the calculation as tokens, for after a wrong tile.
	Help *MathHelp `json:"help,omitempty"`
}

// mathKind describes one Skill.Kind.
type mathKind struct {
	title, instruction string
	gen                func(c *Curriculum, s Skill) (question, bool)
}

// Voice lines of the calcul adventure. The operators are respelled for the
// voice: a bare "plus" is read /ply/.
const (
	MathPlus   = "plusse"
	MathMinus  = "moins"
	MathTimes  = "fois"
	MathDiv    = "divisé par"
	MathEquals = "égale"

	MathFightHint  = "Trouve le bon résultat pour lancer l'attaque !"
	MathReviewHint = "On révise ! Trouve le bon résultat."
	MathProblem    = "Écoute le problème, puis touche la réponse."
	MathWorldIn    = "Bienvenue dans le monde du calcul !"
	MathWorldOut   = "Retour au monde de la lecture !"
	MathAlmost     = "Presque ! Compte encore."
	// The calcul world's grass and water (wild.go, web/world.js).
	MathWildHint   = "Trouve les bons résultats pour l'attraper !"
	MathNoBalls    = "Tu n'as plus de Poké Balls ! Termine une route pour en gagner."
	MathWildLocked = "Termine des routes de calcul pour le trouver !"
	MathRouteWhere = "Il t'attend sur une route du monde du calcul !"
	MathArenaWhere = "Il t'attend dans une arène du monde du calcul !"
)

var mathKinds = map[string]mathKind{
	"compte":         {"Compte", "Compte les Pokémon, puis touche le bon nombre.", genCompte},
	"nombre":         {"Écoute le nombre", "Écoute le nombre, puis touche-le.", genNombre},
	"grand":          {"Le plus grand", "Touche le plus grand nombre.", genGrand},
	"petit":          {"Le plus petit", "Touche le plus petit nombre.", genPetit},
	"suite":          {"La suite", "Quel nombre manque ? Touche-le.", genSuite},
	"addition":       {"L'addition", "Calcule l'addition, puis touche le résultat.", genAddition},
	"soustraction":   {"La soustraction", "Calcule la soustraction, puis touche le résultat.", genSoustraction},
	"complement":     {"Le nombre caché", "Trouve le nombre qui manque.", genComplement},
	"double":         {"Les doubles", "Calcule le double, puis touche le résultat.", genDouble},
	"moitie":         {"Les moitiés", "Trouve la moitié du nombre.", genMoitie},
	"dizaines":       {"Dizaines et unités", "Compte les barres et les cubes. Quel nombre est-ce ?", genDizaines},
	"multiplication": {"La multiplication", "Calcule la multiplication, puis touche le résultat.", genMultiplication},
	"division":       {"La division", "Calcule la division, puis touche le résultat.", genDivision},
	"monnaie":        {"La monnaie", "Compte les pièces et les billets. Combien d'euros y a-t-il ?", genMonnaie},
	"heure":          {"L'heure", "Regarde l'horloge. Quelle heure est-il ?", genHeure},

	// CM1 and CM2: fractions, decimals, remainders, percentages.
	"multiple":         {"Les multiples", "Touche le nombre qui est dans la table.", genMultiple},
	"division_reste":   {"La division avec reste", "Calcule la division, et trouve ce qui reste.", genDivisionReste},
	"fraction":         {"Les fractions", "Quelle fraction est coloriée ? Touche-la.", genFraction},
	"fraction_de":      {"La fraction d'un nombre", "Calcule la fraction du nombre.", genFractionDe},
	"fraction_add":     {"Additionner des fractions", "Additionne les fractions, puis touche le résultat.", genFractionAdd},
	"fraction_decimal": {"Fractions et décimaux", "Écris la fraction comme un nombre à virgule.", genFractionDecimal},
	"grand_decimal":    {"Le plus grand", "Touche le plus grand nombre.", genGrandDecimal},
	"petit_decimal":    {"Le plus petit", "Touche le plus petit nombre.", genPetitDecimal},
	"decimal_add":      {"Additionner des décimaux", "Calcule l'addition, puis touche le résultat.", genDecimalAdd},
	"decimal_sub":      {"Soustraire des décimaux", "Calcule la soustraction, puis touche le résultat.", genDecimalSub},
	"decimal_fois":     {"Multiplier par 10, 100, 1 000", "Calcule la multiplication, puis touche le résultat.", genDecimalFois},
	"decimal_div":      {"Diviser par 10, 100, 1 000", "Calcule la division, puis touche le résultat.", genDecimalDiv},
	"pourcent":         {"Les pourcentages", "Calcule le pourcentage du nombre.", genPourcent},
}

func init() {
	kinds := make([]string, 0, len(mathKinds))
	for k := range mathKinds {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds) // a stable order: the voice plan lists them the same every run
	said := map[string]bool{}
	for _, k := range kinds {
		if line := mathKinds[k].instruction; !said[line] {
			said[line] = true
			UIPhrases = append(UIPhrases, line)
		}
	}
	UIPhrases = append(UIPhrases, MathFightHint, MathReviewHint, MathProblem, MathWorldIn, MathWorldOut, MathAlmost,
		MathWildHint, MathNoBalls, MathWildLocked)
}

// question is one drawn question, before it becomes an Item.
type question struct {
	id     string // review key, "add:3+2"
	answer int
	near   []int // plausible wrong answers, most tempting first
	q      MathQ
	say    []any  // the read-back: ints are numbers, strings operator words
	audio  string // what is heard (a number dictation, a problem)
	prompt string
	// tiles replaces the usual answer tiles (a comparison shows its numbers).
	tiles []int
	// label is an answer that is not a whole number ("3/4", "2,5", "3 reste
	// 2"), with its wrong tiles; it replaces answer, near and tiles.
	label      string
	nearLabels []string
}

// mathItemKinds are the review-key prefixes of the calcul questions.
var mathItemKinds = map[string]bool{
	"cpt": true, "nb": true, "cmp": true, "suite": true, "diz": true, "add": true, "sub": true,
	"cpl": true, "dbl": true, "moit": true, "mul": true, "div": true, "pb": true,
	"mult": true, "divr": true, "frac": true, "fde": true, "fadd": true, "fdec": true,
	"dcmp": true, "dadd": true, "dsub": true, "dmul": true, "ddiv": true, "pct": true,
	"mon": true, "hr": true,
	"piste": true, // the number line of the mini-game La piste des nombres
}

// MathRoute is the highest calcul route he has completed, 0 before the
// first: what the calcul mini-games size their numbers on.
func (c *Curriculum) MathRoute(st progress.State) int {
	route := 0
	for _, ep := range c.Maths {
		if st.Episodes[ep.ID].Completions > 0 {
			route = max(route, ep.Route)
		}
	}
	if st.Settings.Rules(progress.WorldCalcul).FreePlay && len(c.Maths) > 0 {
		route = max(route, 1)
	}
	return route
}

// NumberAudio is the clip of a number from 0 to 100.
func NumberAudio(n int) string { return numberURL(n) }

// WorldOfKind says which adventure a kind of question ("mot", "add") is from.
func WorldOfKind(kind string) string {
	if mathItemKinds[kind] {
		return progress.WorldCalcul
	}
	return progress.WorldLecture
}

// World is the adventure an episode belongs to.
func (e Episode) World() string {
	if e.Subject == SubjectMaths {
		return progress.WorldCalcul
	}
	return progress.WorldLecture
}

// loadMaths reads data/maths/*.json. A missing folder is a game without the
// calcul adventure, not an error.
func (c *Curriculum) loadMaths(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "maths", "*.json"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		var ep Episode
		if err := readJSON(f, &ep); err != nil {
			return err
		}
		ep.Subject = SubjectMaths
		c.Maths = append(c.Maths, ep)
	}
	c.mathNumbers = map[int]bool{}
	for h := 200; h <= 1000; h += 100 {
		c.mathNumbers[h] = true
	}
	for t := 2000; t <= 10000; t += 1000 {
		c.mathNumbers[t] = true
	}
	for i := range c.Maths {
		c.byID[c.Maths[i].ID] = &c.Maths[i]
		for _, s := range c.Maths[i].Skills {
			for _, n := range s.Numbers {
				c.mathNumbers[n] = true
			}
		}
	}
	return nil
}

// AllEpisodes is both courses: reading first, then calcul.
func (c *Curriculum) AllEpisodes() []Episode {
	return append(append([]Episode(nil), c.Episodes...), c.Maths...)
}

// MathIndex is the position of a calcul episode in its course, or -1.
func (c *Curriculum) MathIndex(id string) int {
	for i, ep := range c.Maths {
		if ep.ID == id {
			return i
		}
	}
	return -1
}

// speakable reports whether the voice has a clip for n.
func (c *Curriculum) speakable(n int) bool {
	return n >= 0 && (n <= 100 || c.mathNumbers[n])
}

func numberURL(n int) string { return speech.URL(NumberWords(n), speech.StyleWord) }

// sayURLs turns a read-back into clips, nil if a number has none.
func (c *Curriculum) sayURLs(parts []any) []string {
	var out []string
	for _, p := range parts {
		switch v := p.(type) {
		case int:
			if !c.speakable(v) {
				return nil
			}
			out = append(out, numberURL(v))
		case string:
			out = append(out, speech.URL(v, speech.StyleWord))
		}
	}
	return out
}

// voiced is a calcul line as the voice must say it: each Pokémon name
// replaced by its respelling ("Regice" → its say_as), the way its own name
// clip is made. The screen keeps the real spelling.
func (c *Curriculum) voiced(text string) string {
	if c.respell == nil {
		var pairs []string
		ids := append([]int(nil), c.PokemonOrder...)
		sort.Slice(ids, func(i, j int) bool { return len(c.Pokemon[ids[i]].Name) > len(c.Pokemon[ids[j]].Name) })
		for _, id := range ids {
			if p := c.Pokemon[id]; p.SayAs != "" {
				pairs = append(pairs, p.Name, p.SayAs)
			}
		}
		c.respell = strings.NewReplacer(pairs...)
	}
	return c.respell.Replace(text)
}

/* ------------------------------------------------------------ generators --- */

func (s Skill) step() int { return max(1, s.Step) }

// lo is the smallest number in play: Min, or one step.
func (s Skill) lo() int { return max(s.Min, s.step()) }

// pick draws a multiple of the skill's step in [lo, hi]; ok is false when
// the range is empty.
func (s Skill) pick(lo, hi int) (int, bool) {
	st := s.step()
	lo = (lo + st - 1) / st * st
	hi = hi / st * st
	if hi < lo {
		return 0, false
	}
	return lo + st*rand.IntN((hi-lo)/st+1), true
}

// from draws from Numbers when the skill lists them, else from [Min, Max].
func (s Skill) from() (int, bool) {
	if len(s.Numbers) > 0 {
		return s.Numbers[rand.IntN(len(s.Numbers))], true
	}
	return s.pick(s.Min, s.Max)
}

func genCompte(c *Curriculum, s Skill) (question, bool) {
	n, ok := s.pick(max(1, s.Min), s.Max)
	if !ok {
		return question{}, false
	}
	mon := c.PokemonOrder[rand.IntN(len(c.PokemonOrder))]
	return question{
		id: fmt.Sprintf("cpt:%d", n), answer: n, near: []int{n + 1, n - 1, n + 2, n - 2},
		q:   MathQ{Count: n, Sprite: fmt.Sprintf("sprites/art/%d.png", mon)},
		say: []any{n},
	}, true
}

func genNombre(c *Curriculum, s Skill) (question, bool) {
	n, ok := s.from()
	if !ok || !c.speakable(n) {
		return question{}, false
	}
	return question{
		id: fmt.Sprintf("nb:%d", n), answer: n, near: lookAlikeNumbers(n),
		q: MathQ{Listen: true}, audio: numberURL(n), prompt: Digits(n),
	}, true
}

// lookAlikeNumbers are the numbers a child confuses with n: its digits
// swapped (34/43), the sixties and seventies (64/74), a neighbour.
func lookAlikeNumbers(n int) []int {
	var out []int
	d := strconv.Itoa(n)
	if len(d) >= 2 {
		r := []byte(d)
		r[len(r)-1], r[len(r)-2] = r[len(r)-2], r[len(r)-1]
		if sw, _ := strconv.Atoi(string(r)); len(strconv.Itoa(sw)) == len(d) {
			out = append(out, sw)
		}
	}
	switch tens := n / 10 % 10; tens {
	case 6, 8:
		out = append(out, n+10)
	case 7, 9:
		out = append(out, n-10)
	}
	if n >= 100 {
		out = append(out, n+100, n-100, n+10, n-10)
	}
	if n >= 10 {
		out = append(out, n+10, n-10)
	}
	return append(out, n+1, n-1, n+2)
}

func genGrand(c *Curriculum, s Skill) (question, bool) { return genCompare(s, true) }
func genPetit(c *Curriculum, s Skill) (question, bool) { return genCompare(s, false) }

// genCompare shows two numbers up to 10, three beyond, and at least one
// look-alike of the first so the size of the number has to be read.
func genCompare(s Skill, biggest bool) (question, bool) {
	a, ok := s.from()
	if !ok {
		return question{}, false
	}
	want := 3
	if s.Max <= 10 && len(s.Numbers) == 0 {
		want = 2
	}
	hi := s.Max
	for _, n := range s.Numbers {
		hi = max(hi, n)
	}
	tiles := []int{a}
	has := func(n int) bool {
		for _, t := range tiles {
			if t == n {
				return true
			}
		}
		return false
	}
	for _, n := range lookAlikeNumbers(a) {
		// Look-alikes are for numbers read digit by digit; on a grid of
		// millions the draws themselves are close enough.
		if len(tiles) < 2 && s.step() == 1 && n >= s.Min && n <= hi && n >= 0 && !has(n) && a >= 10 {
			tiles = append(tiles, n)
		}
	}
	for tries := 0; len(tiles) < want && tries < 40; tries++ {
		if n, ok := s.from(); ok && !has(n) {
			tiles = append(tiles, n)
		}
	}
	if len(tiles) < 2 {
		return question{}, false
	}
	ans := tiles[0]
	for _, t := range tiles {
		if (biggest && t > ans) || (!biggest && t < ans) {
			ans = t
		}
	}
	sorted := append([]int(nil), tiles...)
	sort.Ints(sorted)
	kind := "max"
	if !biggest {
		kind = "min"
	}
	rand.Shuffle(len(tiles), func(i, j int) { tiles[i], tiles[j] = tiles[j], tiles[i] })
	return question{
		id:     "cmp:" + kind + strings.Trim(strings.ReplaceAll(fmt.Sprint(sorted), " ", ","), "[]"),
		answer: ans, tiles: tiles, say: []any{ans},
	}, true
}

func genSuite(c *Curriculum, s Skill) (question, bool) {
	const length = 4
	st := s.step()
	start, ok := s.pick(s.Min, s.Max-(length-1)*st)
	if !ok {
		return question{}, false
	}
	hole := rand.IntN(length)
	seq := make([]string, length)
	nums := make([]int, length)
	for i := range length {
		n := start + i*st
		if s.Back {
			n = start + (length-1-i)*st
		}
		nums[i] = n
		seq[i] = Digits(n)
	}
	ans := nums[hole]
	seq[hole] = "?"
	return question{
		id:     fmt.Sprintf("suite:%d,%d,%d", nums[0], nums[1], hole),
		answer: ans, near: []int{ans + st, ans - st, ans + 1, ans - 1, ans + 2*st},
		q: MathQ{Seq: seq}, say: []any{ans},
	}, true
}

// around lists the tempting wrong answers next to n on a grid of st: one and
// two steps away, then ten steps (a slip of a whole ten, a whole hundred).
func around(n, st int) []int {
	return []int{n + st, n - st, n + 10*st, n - 10*st, n + 2*st, n - 2*st}
}

// grid is the largest power of ten dividing n: 1 for 37, 100 for 5 400.
// (pick() keeps a skill's numbers on its own step; this reads it off a result.)
func grid(n int) int {
	g := 1
	for n > 0 && n%(g*10) == 0 {
		g *= 10
	}
	return g
}

func genAddition(c *Curriculum, s Skill) (question, bool) {
	lo := s.lo()
	a, ok := s.pick(lo, s.Max-lo)
	if !ok {
		return question{}, false
	}
	hi := s.Max - a
	if s.BMax > 0 {
		hi = min(hi, s.BMax)
	}
	b, ok := s.pick(s.step(), hi)
	if !ok {
		return question{}, false
	}
	if s.BMax == 0 && rand.IntN(2) == 0 {
		a, b = b, a
	}
	sum := a + b
	return question{
		id: fmt.Sprintf("add:%d+%d", a, b), answer: sum,
		near: append(around(sum, s.step()), max(a, b)-min(a, b)),
		q:    MathQ{Show: fmt.Sprintf("%s + %s = ?", Digits(a), Digits(b))},
		say:  []any{a, MathPlus, b, MathEquals, sum},
	}, true
}

func genSoustraction(c *Curriculum, s Skill) (question, bool) {
	a, ok := s.pick(max(s.lo(), 2*s.step()), s.Max)
	if !ok {
		return question{}, false
	}
	hi := a
	if s.BMax > 0 {
		hi = min(hi, s.BMax)
	}
	b, ok := s.pick(s.step(), hi)
	if !ok {
		return question{}, false
	}
	d := a - b
	return question{
		id: fmt.Sprintf("sub:%d-%d", a, b), answer: d,
		near: append(around(d, s.step()), a+b),
		q:    MathQ{Show: fmt.Sprintf("%s − %s = ?", Digits(a), Digits(b))},
		say:  []any{a, MathMinus, b, MathEquals, d},
	}, true
}

func genComplement(c *Curriculum, s Skill) (question, bool) {
	st := s.step()
	a, ok := s.pick(max(s.Min, st), s.To-st)
	if !ok {
		return question{}, false
	}
	d := s.To - a
	return question{
		id: fmt.Sprintf("cpl:%d>%d", a, s.To), answer: d,
		near: append(around(d, st), a),
		q:    MathQ{Show: fmt.Sprintf("%s + ? = %s", Digits(a), Digits(s.To))},
		say:  []any{a, MathPlus, d, MathEquals, s.To},
	}, true
}

func genDouble(c *Curriculum, s Skill) (question, bool) {
	n, ok := s.pick(s.lo(), s.Max)
	if !ok {
		return question{}, false
	}
	return question{
		id: fmt.Sprintf("dbl:%d", n), answer: 2 * n,
		near: []int{2*n + 1, 2*n - 1, 2*n + 2, 2*n - 2, n + 1, 2*n + 10},
		q:    MathQ{Show: fmt.Sprintf("%s + %s = ?", Digits(n), Digits(n))},
		say:  []any{n, MathPlus, n, MathEquals, 2 * n},
	}, true
}

func genMoitie(c *Curriculum, s Skill) (question, bool) {
	h, ok := s.pick(s.lo(), s.Max/2)
	if !ok {
		return question{}, false
	}
	n := 2 * h
	return question{
		id: fmt.Sprintf("moit:%d", n), answer: h,
		near: []int{h + 1, h - 1, h + 2, n, h + 10, h - 2},
		q:    MathQ{Show: fmt.Sprintf("moitié de %s = ?", Digits(n))},
		say:  []any{h, MathPlus, h, MathEquals, n},
	}, true
}

func genDizaines(c *Curriculum, s Skill) (question, bool) {
	n, ok := s.from()
	if !ok || n > 9999 {
		return question{}, false
	}
	return question{
		id: fmt.Sprintf("diz:%d", n), answer: n, near: lookAlikeNumbers(n),
		q:   MathQ{Blocks: []int{n / 1000, n / 100 % 10, n / 10 % 10, n % 10}},
		say: []any{n},
	}, true
}

func genMultiplication(c *Curriculum, s Skill) (question, bool) {
	if len(s.Tables) == 0 {
		return question{}, false
	}
	t := s.Tables[rand.IntN(len(s.Tables))]
	k, ok := s.pick(max(1, s.Min), max(10, s.Max))
	if !ok {
		return question{}, false
	}
	a, b := t, k
	if rand.IntN(2) == 0 {
		a, b = k, t
	}
	p := t * k
	return question{
		id: fmt.Sprintf("mul:%dx%d", t, k), answer: p,
		near: []int{t * (k + 1), t * (k - 1), p + 1, t + k, p - 1, p + 10, p - 10},
		q:    MathQ{Show: fmt.Sprintf("%s × %s = ?", Digits(a), Digits(b))},
		say:  []any{a, MathTimes, b, MathEquals, p},
	}, true
}

func genDivision(c *Curriculum, s Skill) (question, bool) {
	if len(s.Tables) == 0 {
		return question{}, false
	}
	t := s.Tables[rand.IntN(len(s.Tables))]
	k, ok := s.pick(max(1, s.Min), max(10, s.Max))
	if !ok {
		return question{}, false
	}
	n := t * k
	return question{
		id: fmt.Sprintf("div:%d/%d", n, t), answer: k,
		near: []int{k + 1, k - 1, k + 2, t, k - 2, k + 10},
		q:    MathQ{Show: fmt.Sprintf("%s ÷ %s = ?", Digits(n), Digits(t))},
		say:  []any{n, MathDiv, t, MathEquals, k},
	}, true
}

/* ------------------------------------------------- CM1, CM2 generators --- */

// table draws one of the skill's tables, or of def when it lists none.
func (s Skill) table(def ...int) int {
	t := s.Tables
	if len(t) == 0 {
		t = def
	}
	return t[rand.IntN(len(t))]
}

// decimals is the skill's digits after the comma (1 by default), and the
// thousandths one step of that grid is worth: 100 for tenths, 10 for
// hundredths.
func (s Skill) decimals() (digits, grid int) {
	if s.Decimals >= 2 {
		return 2, 10
	}
	return 1, 100
}

// decimal draws a number with the skill's decimals in ]0, Max] (10 by
// default), in thousandths. Its last digit is never 0: 2,5 not 2,50.
func (s Skill) decimal() int {
	_, grid := s.decimals()
	top := max(1, s.Max)
	if s.Max == 0 {
		top = 10
	}
	for {
		m := grid * (1 + rand.IntN(top*1000/grid-1))
		if m/grid%10 != 0 {
			return m
		}
	}
}

func fracLabel(n, d int) string { return fmt.Sprintf("%d/%d", n, d) }

func genMultiple(c *Curriculum, s Skill) (question, bool) {
	if len(s.Tables) == 0 {
		return question{}, false
	}
	t := s.table()
	ans := t * (2 + rand.IntN(9))
	tiles := []int{ans}
	for _, n := range []int{ans + 1, ans - 1, ans + 2, ans - 2, ans + t/2 + 1, ans + 3} {
		if len(tiles) < 4 && n > 0 && n%t != 0 {
			tiles = append(tiles, n)
		}
	}
	rand.Shuffle(len(tiles), func(i, j int) { tiles[i], tiles[j] = tiles[j], tiles[i] })
	return question{
		id: fmt.Sprintf("mult:%d,%d", t, ans), answer: ans, tiles: tiles,
		q: MathQ{Show: fmt.Sprintf("table de %d : ?", t)},
	}, len(tiles) >= 3
}

func genDivisionReste(c *Curriculum, s Skill) (question, bool) {
	if len(s.Tables) == 0 {
		return question{}, false
	}
	t := s.table()
	if t < 2 {
		return question{}, false
	}
	k, ok := s.pick(max(1, s.Min), max(10, s.Max))
	if !ok {
		return question{}, false
	}
	r := 1 + rand.IntN(t-1)
	n := t*k + r
	rest := func(q, r int) string { return fmt.Sprintf("%d reste %d", q, r) }
	near := []string{rest(k+1, r), rest(k, (r%(t-1))+1), rest(k-1, r+t), rest(k, r+1)}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("divr:%d/%d", n, t), label: rest(k, r), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s ÷ %s = ?", Digits(n), Digits(t))},
	}, true
}

func genFraction(c *Curriculum, s Skill) (question, bool) {
	d := s.table(2, 3, 4, 5, 6, 8, 10)
	if d < 2 {
		return question{}, false
	}
	n := 1 + rand.IntN(d-1)
	near := []string{fracLabel(d-n, d), fracLabel(n, d+1), fracLabel(n+1, d), fracLabel(n, d+2), fracLabel(d, n)}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("frac:%d/%d", n, d), label: fracLabel(n, d), nearLabels: near,
		q: MathQ{Frac: []int{n, d}},
	}, true
}

// genFractionDe: a fraction of a whole number, always a whole result. BMax
// is the largest numerator (1: unit fractions only).
func genFractionDe(c *Curriculum, s Skill) (question, bool) {
	d := s.table(2, 3, 4, 5, 10)
	if d < 2 {
		return question{}, false
	}
	n := 1 + rand.IntN(max(1, min(d-1, s.BMax)))
	k := 1 + rand.IntN(max(2, min(10, max(s.Max, 10*d)/d)))
	whole, ans := d*k, n*k
	return question{
		id: fmt.Sprintf("fde:%d/%d*%d", n, d, whole), answer: ans,
		near: []int{ans + n, ans - n, whole - ans, ans + 1, k * d / max(1, n), ans + 2, ans - 1},
		q:    MathQ{Show: fmt.Sprintf("%s de %s = ?", fracLabel(n, d), Digits(whole))},
	}, true
}

func genFractionAdd(c *Curriculum, s Skill) (question, bool) {
	d := s.table(4, 5, 6, 8, 10)
	if d < 4 {
		return question{}, false
	}
	sum := 2 + rand.IntN(d-2) // below a whole: nothing to simplify to 1
	a := 1 + rand.IntN(sum-1)
	b := sum - a
	near := []string{fracLabel(sum, 2*d), fracLabel(sum+1, d), fracLabel(sum-1, d), fracLabel(a*b, d), fracLabel(sum, d+1)}
	rand.Shuffle(len(near[1:]), func(i, j int) { near[i+1], near[j+1] = near[j+1], near[i+1] })
	return question{
		id: fmt.Sprintf("fadd:%d+%d/%d", a, b, d), label: fracLabel(sum, d), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s + %s = ?", fracLabel(a, d), fracLabel(b, d))},
	}, true
}

// genFractionDecimal: a fraction written as a decimal. Tables are the
// denominators: 10 and 100, and the 2, 4 and 5 that divide them.
func genFractionDecimal(c *Curriculum, s Skill) (question, bool) {
	d := s.table(10, 100)
	if d < 2 || 1000%d != 0 {
		return question{}, false
	}
	n := 1 + rand.IntN(d-1)
	if d == 100 && n%10 == 0 {
		n++
	}
	v := n * 1000 / d
	near := []string{Decimal(v * 10), Decimal(v / 10), fmt.Sprintf("%d,%d", n, d), Decimal(v + 1000), Decimal(n * 1000)}
	if v%10 != 0 || v < 10 {
		near[1] = fmt.Sprintf("0,0%d", n)
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("fdec:%d/%d", n, d), label: Decimal(v), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s = ?", fracLabel(n, d))},
	}, true
}

func genGrandDecimal(c *Curriculum, s Skill) (question, bool) { return genDecimalCompare(s, true) }
func genPetitDecimal(c *Curriculum, s Skill) (question, bool) { return genDecimalCompare(s, false) }

// genDecimalCompare shows three decimals of one whole part where the longest
// is not the biggest: 0,5 · 0,45 · 0,08.
func genDecimalCompare(s Skill, biggest bool) (question, bool) {
	whole := 1000 * rand.IntN(max(1, s.Max)+1)
	t := 2 + rand.IntN(8) // tenths, 2–9
	u := 1 + rand.IntN(9)
	vals := []int{whole + t*100, whole + (t-1)*100 + u*10, whole + u*10}
	if rand.IntN(2) == 0 {
		vals[2] = whole + t*100 + u*10
	}
	ans := vals[0]
	for _, v := range vals {
		if (biggest && v > ans) || (!biggest && v < ans) {
			ans = v
		}
	}
	sorted := append([]int(nil), vals...)
	sort.Ints(sorted)
	var near []string
	for _, v := range vals {
		if v != ans {
			near = append(near, Decimal(v))
		}
	}
	kind := "max"
	if !biggest {
		kind = "min"
	}
	return question{
		id:    "dcmp:" + kind + strings.Trim(strings.ReplaceAll(fmt.Sprint(sorted), " ", ","), "[]"),
		label: Decimal(ans), nearLabels: near,
	}, len(near) == 2
}

func genDecimalAdd(c *Curriculum, s Skill) (question, bool) {
	_, grid := s.decimals()
	a, b := s.decimal(), s.decimal()
	sum := a + b
	// The classic slip: each side of the comma added on its own (1,5 + 2,7 → 3,12).
	// It is only wrong when the decimals carry into the units.
	slip := ""
	if a%1000+b%1000 >= 1000 {
		slip = fmt.Sprintf("%d,%d", a/1000+b/1000, (a%1000+b%1000)/grid)
	}
	near := []string{slip, Decimal(sum + grid), Decimal(sum - grid), Decimal(sum + 1000), Decimal(sum + 10*grid)}
	rand.Shuffle(len(near[1:]), func(i, j int) { near[i+1], near[j+1] = near[j+1], near[i+1] })
	return question{
		id: fmt.Sprintf("dadd:%d+%d", a, b), label: Decimal(sum), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s + %s = ?", Decimal(a), Decimal(b))},
	}, true
}

func genDecimalSub(c *Curriculum, s Skill) (question, bool) {
	_, grid := s.decimals()
	a, b := s.decimal(), s.decimal()
	if a < b {
		a, b = b, a
	}
	if a == b {
		return question{}, false
	}
	d := a - b
	near := []string{Decimal(d + grid), Decimal(d + 1000), Decimal(a + b), Decimal(d + 10*grid), Decimal(d + 2*grid)}
	if d > grid {
		near = append(near, Decimal(d-grid))
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("dsub:%d-%d", a, b), label: Decimal(d), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s − %s = ?", Decimal(a), Decimal(b))},
	}, true
}

// genDecimalFois: a decimal times a table — 10, 100, 1 000 by default (the
// comma moves), or whole numbers for "2,5 × 4".
func genDecimalFois(c *Curriculum, s Skill) (question, bool) {
	a, t := s.decimal(), s.table(10, 100, 1000)
	p := a * t
	near := []string{Decimal(p * 10), Decimal(a), Decimal(a) + "0", Decimal(p + 1000), Decimal(a + t*1000)}
	if p%10 == 0 {
		near[0], near[1] = Decimal(p/10), Decimal(p*10)
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("dmul:%dx%d", a, t), label: Decimal(p), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s × %s = ?", Decimal(a), Digits(t))},
	}, true
}

// genDecimalDiv: a number divided by 10, 100 or 1 000, down to thousandths.
func genDecimalDiv(c *Curriculum, s Skill) (question, bool) {
	t := s.table(10, 100)
	top := max(2, s.Max)
	if s.Max == 0 {
		top = 100
	}
	// The result is drawn first, on the finest grid the table leaves room for.
	r := 1 + rand.IntN(top*1000/t-1)
	if r%10 == 0 && t < 1000 {
		r++
	}
	a := r * t
	near := []string{Decimal(a * t), Decimal(r * 10), Decimal(a), Decimal(r + 1000), Decimal(r * 100)}
	if r%10 == 0 {
		near = append(near, Decimal(r/10))
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	return question{
		id: fmt.Sprintf("ddiv:%d/%d", a, t), label: Decimal(r), nearLabels: near,
		q: MathQ{Show: fmt.Sprintf("%s ÷ %s = ?", Decimal(a), Digits(t))},
	}, true
}

// genPourcent: a percentage of a whole number, always a whole result.
func genPourcent(c *Curriculum, s Skill) (question, bool) {
	p := s.table(50, 25, 10)
	if p <= 0 || p >= 100 {
		return question{}, false
	}
	unit := 100 / gcd(p, 100) // the smallest whole with a whole result
	top := s.Max
	if top == 0 {
		top = 200
	}
	if unit < 10 { // round wholes read better: 50 % de 80, not de 78
		unit = unit * 10 / gcd(unit, 10)
	}
	if top < unit {
		return question{}, false
	}
	whole := unit * (1 + rand.IntN(top/unit))
	ans := whole * p / 100
	return question{
		id: fmt.Sprintf("pct:%d%%%d", p, whole), answer: ans,
		near: append(around(ans, grid(ans)), whole-ans, p, whole/p),
		q:    MathQ{Show: fmt.Sprintf("%d %% de %s = ?", p, Digits(whole))},
	}, whole*p%100 == 0
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

/* ------------------------------------------------------------------ items --- */

// mathChoices is how many answer tiles a level shows.
func mathChoices(level string) int {
	if level == "CP" {
		return 3
	}
	return 4
}

// item turns a drawn question into what the client plays.
func (c *Curriculum) mathItem(q question, nChoices int) Item {
	values := q.tiles
	if values == nil {
		values = []int{q.answer}
		seen := map[int]bool{q.answer: true}
		add := func(n int) {
			if n >= 0 && !seen[n] && len(values) < nChoices {
				seen[n] = true
				values = append(values, n)
			}
		}
		// The two most tempting mistakes, then a draw among the others.
		for i, n := range q.near {
			if i < 2 {
				add(n)
			}
		}
		rest := append([]int(nil), q.near...)
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		for _, n := range rest {
			add(n)
		}
		for n := q.answer + 3; len(values) < nChoices; n++ {
			add(n)
		}
		rand.Shuffle(len(values), func(i, j int) { values[i], values[j] = values[j], values[i] })
	}
	it := Item{ID: q.id, Prompt: q.prompt, Audio: q.audio, Math: &q.q}
	it.Math.Say = c.sayURLs(q.say)
	it.Math.Help = mathHelp(q.id)
	if q.label != "" {
		labels := []string{q.label}
		seen := map[string]bool{q.label: true}
		for _, l := range q.nearLabels {
			if l != "" && !seen[l] && len(labels) < nChoices {
				seen[l] = true
				labels = append(labels, l)
			}
		}
		rand.Shuffle(len(labels), func(i, j int) { labels[i], labels[j] = labels[j], labels[i] })
		for _, l := range labels {
			it.Choices = append(it.Choices, Choice{Label: l, Correct: l == q.label})
		}
		return it
	}
	for _, v := range values {
		it.Choices = append(it.Choices, Choice{Label: Digits(v), Correct: v == q.answer})
	}
	return it
}

// draw makes up to n different questions of one skill.
func (c *Curriculum) draw(s Skill, n int) []question {
	k, ok := mathKinds[s.Kind]
	if !ok {
		return nil
	}
	var out []question
	seen := map[string]bool{}
	for tries := 0; len(out) < n && tries < 60*n; tries++ {
		q, ok := k.gen(c, s)
		if !ok || seen[q.id] || q.answer < 0 || (q.label != "" && len(q.nearLabels) == 0) {
			continue
		}
		seen[q.id] = true
		out = append(out, q)
	}
	return out
}

func (c *Curriculum) problemItem(ep *Episode, i int, nChoices int) Item {
	p := ep.Problems[i]
	q := question{
		id: fmt.Sprintf("pb:%s-%d", ep.ID, i+1), answer: p.Answer,
		near:   around(p.Answer, grid(p.Answer)),
		audio:  speech.URL(c.voiced(p.Text), speech.StyleNormal),
		prompt: p.Text, say: []any{p.Answer},
		q: MathQ{Listen: true},
	}
	it := c.mathItem(q, nChoices)
	if p.Pokemon != 0 {
		it.Sprite = fmt.Sprintf("sprites/art/%d.png", p.Pokemon)
	}
	return it
}

/* ---------------------------------------------------------------- session --- */

const (
	mathItems        = 5 // questions per skill screen
	mathArenaItems   = 4
	mathArenaSkills  = 4
	mathReview       = 4
	mathProblemsShow = 2
)

// mathSkills is what an episode practises: its own skills, or for an arena
// (which declares none) those of the routes since the arena before it.
func (c *Curriculum) mathSkills(ep *Episode) []Skill {
	if len(ep.Skills) > 0 || !ep.Legendary {
		return ep.Skills
	}
	idx := c.MathIndex(ep.ID)
	var out []Skill
	for i := idx - 1; i >= 0 && !c.Maths[i].Legendary; i-- {
		out = append(c.Maths[i].Skills, out...)
	}
	return out
}

// mathReviewItems brings back the due calculation facts of earlier sessions,
// weakest box first. Only facts whose question can be rebuilt from its key.
func (c *Curriculum) mathReviewItems(ep *Episode, st progress.State, now time.Time) []Item {
	var ids []string
	for id, rec := range st.Items {
		if rec.Due(now) && rec.Box < 3 && !strings.HasPrefix(id, "pb:") {
			if _, ok := c.questionOf(id); ok {
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	sort.SliceStable(ids, func(i, j int) bool { return st.Items[ids[i]].Box < st.Items[ids[j]].Box })
	var out []Item
	for _, id := range ids {
		if len(out) == mathReview {
			break
		}
		q, _ := c.questionOf(id)
		out = append(out, c.mathItem(q, mathChoices(ep.Level)))
	}
	return out
}

// questionOf rebuilds a calculation from its review key ("add:3+2").
func (c *Curriculum) questionOf(id string) (question, bool) {
	kind, rest, _ := strings.Cut(id, ":")
	var a, b int
	scan := func(format string) bool {
		n, err := fmt.Sscanf(rest, format, &a, &b)
		return err == nil && n == 2
	}
	switch kind {
	case "add":
		if scan("%d+%d") {
			sum := a + b
			return question{id: id, answer: sum,
				near: []int{sum + 1, sum - 1, sum + 10, sum - 10, sum + 2},
				q:    MathQ{Show: fmt.Sprintf("%s + %s = ?", Digits(a), Digits(b))},
				say:  []any{a, MathPlus, b, MathEquals, sum}}, true
		}
	case "sub":
		if scan("%d-%d") && a >= b {
			d := a - b
			return question{id: id, answer: d,
				near: []int{d + 1, d - 1, d + 10, a + b, d + 2},
				q:    MathQ{Show: fmt.Sprintf("%s − %s = ?", Digits(a), Digits(b))},
				say:  []any{a, MathMinus, b, MathEquals, d}}, true
		}
	case "mul":
		if scan("%dx%d") {
			p := a * b
			return question{id: id, answer: p,
				near: []int{a * (b + 1), a * (b - 1), p + 1, a + b, p - 1},
				q:    MathQ{Show: fmt.Sprintf("%s × %s = ?", Digits(a), Digits(b))},
				say:  []any{a, MathTimes, b, MathEquals, p}}, true
		}
	case "div":
		if scan("%d/%d") && b > 0 && a%b == 0 {
			k := a / b
			return question{id: id, answer: k,
				near: []int{k + 1, k - 1, k + 2, b, k - 2},
				q:    MathQ{Show: fmt.Sprintf("%s ÷ %s = ?", Digits(a), Digits(b))},
				say:  []any{a, MathDiv, b, MathEquals, k}}, true
		}
	case "cpl":
		if scan("%d>%d") && b > a {
			d := b - a
			return question{id: id, answer: d,
				near: []int{d + 1, d - 1, a, d + 10, d + 2},
				q:    MathQ{Show: fmt.Sprintf("%s + ? = %s", Digits(a), Digits(b))},
				say:  []any{a, MathPlus, d, MathEquals, b}}, true
		}
	}
	return question{}, false
}

// BuildMathSession turns a calcul episode into its screens: the story, a
// warm-up of due facts, one screen per skill, the problems, the fight, the
// catch and the badge.
func (c *Curriculum) BuildMathSession(ep *Episode, st progress.State, now time.Time) Session {
	nChoices := mathChoices(ep.Level)
	s := Session{
		EpisodeID:     ep.ID,
		Route:         ep.Route,
		Title:         ep.Title,
		RewardPokemon: ep.RewardPokemon,
		Legendary:     ep.Legendary,
		Lives:         st.Settings.Rules(progress.WorldCalcul).BattleLives,
		UI:            UIAudio(),
	}
	if ep.Story != "" {
		s.Activities = append(s.Activities, Activity{
			Kind: "story", Title: ep.Title, Text: ep.Story,
			Audio: speech.URL(c.voiced(ep.Story), speech.StyleNormal),
			Peek:  c.TowerPeek(st, now),
		})
	}
	if items := c.mathReviewItems(ep, st, now); len(items) > 0 && c.MathIndex(ep.ID) > 0 {
		s.Activities = append(s.Activities, Activity{
			Kind: "calcul", Title: "Échauffement", Instruction: MathReviewHint, Items: items,
		})
	}

	skills := c.mathSkills(ep)
	per := mathItems
	if ep.Legendary {
		// An arena reviews a whole region: fewer questions on more skills.
		rand.Shuffle(len(skills), func(i, j int) { skills[i], skills[j] = skills[j], skills[i] })
		seen := map[string]bool{}
		var kept []Skill
		for _, sk := range skills {
			if !seen[sk.Kind] && len(kept) < mathArenaSkills {
				seen[sk.Kind] = true
				kept = append(kept, sk)
			}
		}
		skills, per = kept, mathArenaItems
	}
	var pool []question
	for _, sk := range skills {
		qs := c.draw(sk, per)
		if len(qs) == 0 {
			continue
		}
		k := mathKinds[sk.Kind]
		act := Activity{Kind: "calcul", Title: k.title, Instruction: k.instruction}
		for _, q := range qs {
			act.Items = append(act.Items, c.mathItem(q, nChoices))
		}
		s.Activities = append(s.Activities, act)
		// A comparison needs its own instruction (the biggest? the smallest?):
		// the fight, which has one line for every round, leaves it out.
		if !comparison(sk.Kind) {
			pool = append(pool, c.draw(sk, per)...)
		}
	}

	if n := len(ep.Problems); n > 0 {
		order := rand.Perm(n)
		act := Activity{Kind: "calcul", Title: "Le problème", Instruction: MathProblem}
		for _, i := range order[:min(n, mathProblemsShow)] {
			act.Items = append(act.Items, c.problemItem(ep, i, nChoices))
		}
		s.Activities = append(s.Activities, act)
	}

	if f := c.mathFight(ep, pool, nChoices); f != nil {
		s.Activities = append(s.Activities, Activity{
			Kind: "combat", Title: "Combat !", Instruction: MathFightHint, Fight: f,
		})
	}
	if r := c.reward(ep.RewardPokemon); r != nil {
		if st.Episodes[ep.ID].Completions > 0 && rand.IntN(6) == 0 {
			r.Shiny = true
		}
		s.Activities = append(s.Activities, Activity{Kind: "recompense", Title: "Tu l'as attrapé !", Reward: r})
	}
	if ep.Badge != nil {
		s.Activities = append(s.Activities, Activity{
			Kind: "badge", Title: ep.Badge.Name,
			Badge: &BadgeCard{ID: ep.Badge.ID, Name: ep.Badge.Name,
				Audio: speech.URL(badgePhrase(*ep.Badge), speech.StyleNormal)},
		})
	}
	return s
}

// comparison reports a skill that asks for the biggest or the smallest.
func comparison(kind string) bool {
	return strings.HasPrefix(kind, "grand") || strings.HasPrefix(kind, "petit")
}

// mathFight is the boss: one question per round, drawn across the episode's
// skills, each right answer an attack.
func (c *Curriculum) mathFight(ep *Episode, pool []question, nChoices int) *Fight {
	boss, ok := c.Pokemon[ep.Boss.Pokemon]
	if !ok || len(pool) == 0 {
		return nil
	}
	hp := ep.Boss.HP
	if hp == 0 {
		hp = 3
	}
	rounds := max(hp, 4)
	if ep.Legendary {
		rounds = max(hp, maxLegendaryRounds)
	}
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	f := &Fight{
		Pokemon: boss.ID, Name: boss.Name, Syllables: boss.Syllables,
		HP: hp, Legendary: ep.Legendary, Gmax: GmaxArt(boss.ID),
		Taunt: ep.Boss.Taunt, TauntAudio: speech.URL(c.voiced(ep.Boss.Taunt), speech.StyleNormal),
	}
	seen := map[string]bool{}
	for _, q := range pool {
		if seen[q.id] || len(f.Rounds) == rounds {
			continue
		}
		seen[q.id] = true
		f.Rounds = append(f.Rounds, c.mathItem(q, nChoices))
	}
	f.HP = min(f.HP, len(f.Rounds))
	return f
}

/* ------------------------------------------------------------- validation --- */

// MathLevels are the school years of the calcul adventure, in order.
var MathLevels = []string{"CP", "CE1", "CE2", "CM1", "CM2"}

// validateMaths checks the calcul course: every skill can draw enough
// different questions, every number said aloud has a clip, the Pokémon and
// badges exist.
func (c *Curriculum) validateMaths() []error {
	var errs []error
	fail := func(ep Episode, format string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: "+format, append([]any{ep.ID}, a...)...))
	}
	levels := map[string]int{}
	for i, l := range MathLevels {
		levels[l] = i
	}
	seen, level, route := map[string]bool{}, 0, 0
	for i, ep := range c.Maths {
		if seen[ep.ID] || c.Index(ep.ID) >= 0 {
			fail(ep, "identifiant déjà utilisé")
		}
		seen[ep.ID] = true
		if l, ok := levels[ep.Level]; !ok {
			fail(ep, "niveau %q inconnu (%s)", ep.Level, strings.Join(MathLevels, ", "))
		} else if l < level {
			fail(ep, "niveau %s après un niveau plus élevé", ep.Level)
		} else {
			level = l
		}
		if ep.Region == "" || ep.Title == "" || ep.Story == "" {
			fail(ep, "il faut une région, un titre et une histoire")
		}
		switch {
		case ep.Legendary && len(ep.Skills) > 0:
			fail(ep, "une arène ne déclare pas de compétences : elle révise sa région")
		case ep.Legendary && len(c.mathSkills(&c.Maths[i])) == 0:
			fail(ep, "arène sans route avant elle")
		case !ep.Legendary && len(ep.Skills) == 0:
			fail(ep, "aucune compétence")
		case !ep.Legendary && ep.Route != route+1:
			fail(ep, "route %d : la suite attend la route %d", ep.Route, route+1)
		}
		if !ep.Legendary {
			route = ep.Route
		}
		for _, sk := range ep.Skills {
			if _, ok := mathKinds[sk.Kind]; !ok {
				fail(ep, "compétence inconnue %q", sk.Kind)
				continue
			}
			if got := len(c.draw(sk, mathItems)); got < mathItems {
				fail(ep, "%s : seulement %d question(s) différente(s), il en faut %d — élargis les nombres", sk.Kind, got, mathItems)
			}
			if sk.Kind == "nombre" && sk.Max > 100 && len(sk.Numbers) == 0 {
				fail(ep, "nombre : au-delà de 100, liste les nombres (\"numbers\") — chacun est un clip de voix")
			}
			if sk.Kind == "compte" && sk.Max > 20 {
				fail(ep, "compte : 20 Pokémon au plus à l'écran")
			}
		}
		for n, p := range ep.Problems {
			if strings.TrimSpace(p.Text) == "" || p.Answer < 0 {
				fail(ep, "problème %d : il faut un texte et une réponse positive", n+1)
			}
			if p.Pokemon != 0 {
				if _, ok := c.Pokemon[p.Pokemon]; !ok {
					fail(ep, "problème %d : pokémon #%d absent de pokemon.json", n+1, p.Pokemon)
				}
			}
		}
		for _, id := range []int{ep.RewardPokemon, ep.Boss.Pokemon} {
			if _, ok := c.Pokemon[id]; !ok {
				fail(ep, "pokémon #%d absent de pokemon.json", id)
			}
		}
		if ep.Boss.Taunt == "" {
			fail(ep, "le boss n'a pas de réplique")
		}
		if ep.Badge != nil && (!Badges[ep.Badge.ID] || ep.Badge.Name == "") {
			fail(ep, "badge inconnu ou sans nom %q", ep.Badge.ID)
		}
	}
	return errs
}

// mathSpeech lists the voice lines of the calcul adventure.
func (c *Curriculum) mathSpeech(add func(string, speech.Style)) {
	if len(c.Maths) == 0 {
		return
	}
	for _, ep := range c.Maths {
		add(c.voiced(ep.Story), speech.StyleNormal)
		add(c.voiced(ep.Boss.Taunt), speech.StyleNormal)
		if ep.Badge != nil {
			add(badgePhrase(*ep.Badge), speech.StyleNormal)
		}
		for _, p := range ep.Problems {
			add(c.voiced(p.Text), speech.StyleNormal)
		}
	}
	for n := 0; n <= 100; n++ {
		add(NumberWords(n), speech.StyleWord)
	}
	extra := make([]int, 0, len(c.mathNumbers))
	for n := range c.mathNumbers {
		extra = append(extra, n)
	}
	sort.Ints(extra)
	for _, n := range extra {
		add(NumberWords(n), speech.StyleWord)
	}
	for _, w := range []string{MathPlus, MathMinus, MathTimes, MathDiv, MathEquals} {
		add(w, speech.StyleWord)
	}
}
