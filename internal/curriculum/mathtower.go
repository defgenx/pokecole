package curriculum

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/adelvecchio/pokecole/internal/progress"
	"github.com/adelvecchio/pokecole/internal/speech"
)

// The Tower and the map trainers of the calcul world (README « La Tour et
// les Dresseurs du calcul »): the same Tower, the same floors, the same
// trainers' rules — the rounds are calculations instead of words.

// MathTowerID is the Tower entered from a calcul map.
const MathTowerID = TowerID + "-calcul"

// MathRegionBase keys the calcul regions clear of the reading ones: a
// trainer of calcul region 2 is "102:n" (web/app.js World.key).
const MathRegionBase = 100

// Voice lines of the calcul Tower and trainers.
const (
	MathTowerTaunt         = "Bienvenue à la Tour de Combat ! Trouve tous les résultats pour monter d'un étage !"
	MathTowerGuardianTaunt = "Attention ! Un Pokémon légendaire garde cet étage. Trouve tous les résultats pour le battre !"
	MathTrainerTaunt       = "Un Dresseur veut se battre ! Calcule vite pour gagner !"
	MathTowerDoor          = "La Tour de Combat ! Monte les étages en calculant !"
)

func init() {
	UIPhrases = append(UIPhrases, MathTowerTaunt, MathTowerGuardianTaunt, MathTrainerTaunt, MathTowerDoor)
}

// MathOpen reports whether the calcul world's Tower, trainers, grass and
// water are open: its first route done, or free play.
func (c *Curriculum) MathOpen(st progress.State) bool { return c.mathDone(st) > 0 }

// mathRecent is what the calcul world asks outside its routes: the skills of
// the last routes he completed (route 1 before any, in free play), without
// the comparisons, which need their own line. Also those routes, and the
// number of tiles of the last one.
func (c *Curriculum) mathRecent(st progress.State) (skills []Skill, routes []Episode, nChoices int) {
	for _, ep := range c.Maths {
		if !ep.Legendary && st.Episodes[ep.ID].Completions > 0 {
			routes = append(routes, ep)
		}
	}
	if len(routes) == 0 && len(c.Maths) > 0 {
		routes = c.Maths[:1]
	}
	if len(routes) == 0 {
		return nil, nil, 0
	}
	routes = routes[max(0, len(routes)-mathWildRoutes):]
	for _, ep := range routes {
		for _, sk := range ep.Skills {
			if !comparison(sk.Kind) {
				skills = append(skills, sk)
			}
		}
	}
	return skills, routes, mathChoices(routes[len(routes)-1].Level)
}

// mathRounds draws n different calculations across those skills.
func (c *Curriculum) mathRounds(skills []Skill, n, nChoices int) []Item {
	var out []Item
	if len(skills) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for tries := 0; len(out) < n && tries < 20*n; tries++ {
		for _, q := range c.draw(skills[rand.IntN(len(skills))], 1) {
			if !seen[q.id] {
				seen[q.id] = true
				out = append(out, c.mathItem(q, nChoices))
			}
		}
	}
	return out
}

// BuildMathTower is the Tower floor as the calcul world plays it: the same
// floor, opponent and length as BuildTower, calculations for rounds.
func (c *Curriculum) BuildMathTower(st progress.State, floor int, now time.Time) (Session, bool) {
	if !c.MathOpen(st) {
		return Session{}, false
	}
	floor = max(1, floor)
	rounds := towerRounds(floor)
	if floor%GuardianEvery == 0 {
		rounds = min(rounds+2, 10)
	}
	skills, _, nChoices := c.mathRecent(st)
	items := c.mathRounds(skills, rounds, nChoices)
	if len(items) < 3 {
		return Session{}, false
	}
	boss, guardian := c.TowerOpponent(floor, st)
	taunt := MathTowerTaunt
	if guardian {
		taunt = MathTowerGuardianTaunt
	}
	return Session{
		EpisodeID: MathTowerID,
		Title:     fmt.Sprintf("Tour de Combat — Étage %d", floor),
		Legendary: true,
		Lives:     st.Settings.Rules(progress.WorldCalcul).BattleLives,
		UI:        UIAudio(),
		Tower:     &TowerInfo{Floor: floor, Rounds: len(items), Need: TowerNeed(len(items)), Guardian: guardian},
		Activities: []Activity{{
			Kind: "combat", Title: towerTitle(floor, guardian), Instruction: MathFightHint,
			Fight: &Fight{
				Pokemon: boss.ID, Name: boss.Name, Syllables: boss.Syllables,
				HP: len(items), Legendary: true, Gmax: GmaxArt(boss.ID),
				Taunt: taunt, TauntAudio: speech.URL(taunt, speech.StyleNormal),
				Rounds: items,
			},
		}},
	}, true
}

// BuildMathTrainer is a calcul map trainer's battle: three calculations
// against the Pokémon drawn for this trainer and this day. region is the
// keyed one (MathRegionBase and up).
func (c *Curriculum) BuildMathTrainer(st progress.State, region, n int, now time.Time) (Session, bool) {
	sess, ok := c.BuildMathTower(st, 1, now)
	if !ok {
		return Session{}, false
	}
	f := sess.Activities[0].Fight
	f.Rounds = f.Rounds[:min(3, len(f.Rounds))]
	f.HP = len(f.Rounds)

	p := c.TrainerPokemon(region, n, now)
	f.Pokemon, f.Name, f.Syllables = p.ID, p.Name, p.Syllables
	f.Legendary = false
	f.Gmax = GmaxArt(p.ID)
	f.Tera = true
	f.Taunt = MathTrainerTaunt
	f.TauntAudio = speech.URL(MathTrainerTaunt, speech.StyleNormal)

	sess.EpisodeID = fmt.Sprintf("%s%d-%d", TrainerPrefix, region, n)
	sess.Title = "Combat de Dresseur"
	sess.Legendary = false
	sess.Tower = nil
	sess.Trainer = &TrainerInfo{Region: region, N: n, Key: fmt.Sprintf("%d:%d", region, n)}
	sess.Activities[0].Title = "Combat de Dresseur"
	return sess, true
}
