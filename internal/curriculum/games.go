package curriculum

import (
	"fmt"

	"github.com/adelvecchio/pokecole/internal/progress"
)

// GameUnlocks opens the mini-games one by one along the story: each opens
// when its episode is completed. Ids match Arcade.GAMES in web/app.js and
// web/games.js; README « Mini-jeux » owns the schedule.
var GameUnlocks = []struct{ Game, After string }{
	{"memory", "ep01"},
	{"chasse", "ep02"},
	{"livre", "ep03b"},
	{"ecriture", "ep04"},
	{"lecture", "ep05"},
	{"oreille", "ep06b"},
	{"atelier", "ep09"},
	{"mystere", "ep12"},
	{"paires", "ep15"},
	{"tambour", "ep18"},
	{"trou", "ep21b"},
}

// gameUnlocksBefore is the schedule the reading games had until they were
// spaced out (everything open by ep12b). KeptGames reads it once per save.
var gameUnlocksBefore = []struct{ Game, After string }{
	{"memory", "ep01"}, {"chasse", "ep02"}, {"livre", "ep02"}, {"lecture", "ep03"}, {"oreille", "ep03b"},
	{"atelier", "ep05"}, {"mystere", "ep06b"}, {"paires", "ep08"}, {"tambour", "ep09b"}, {"trou", "ep12b"},
}

// KeptGames lists the games a save had open under the earlier schedule and
// would lose under GameUnlocks: nothing a child plays is ever locked again.
func (c *Curriculum) KeptGames(st progress.State) []string {
	var out []string
	for _, g := range gameUnlocksBefore {
		if c.ReachedEpisode(g.After, st) && !c.GameEarned(g.Game, st) {
			out = append(out, g.Game)
		}
	}
	return out
}

// MathGameUnlocks opens the calcul adventure's own mini-games (web/
// calcul-games.js) along its routes, one every few routes.
var MathGameUnlocks = []struct{ Game, After string }{
	{"piste", "c02"},
	{"chiffres", "c03"},
	{"rangement", "c05"},
	{"cible", "c08b"},
	{"clavier", "c12b"},
	{"bulles", "c16b"},
	{"bingo", "c20b"},
}

// MathGame reports whether a mini-game belongs to the calcul adventure.
func MathGame(game string) bool {
	for _, g := range MathGameUnlocks {
		if g.Game == game {
			return true
		}
	}
	return false
}

// mathReached reports whether a calcul episode, or a later one, is done.
func (c *Curriculum) mathReached(id string, st progress.State) bool {
	idx := c.MathIndex(id)
	if idx < 0 {
		return false
	}
	for _, ep := range c.Maths[idx:] {
		if st.Episodes[ep.ID].Completions > 0 {
			return true
		}
	}
	return false
}

// TicketGames are the pure-fun games (no reading in them): each round costs
// a ticket, and tickets are earned by reading (README « Les tickets »).
var TicketGames = map[string]bool{"memory": true, "chasse": true}

// Voice lines of the tickets.
const (
	NoTicket  = "Il te faut un ticket ! Lis une route ou ton livre pour en gagner."
	TicketWon = "Tu gagnes un ticket de jeu !"
)

// GamesOpen lists the unlocked mini-games, in schedule order. A game stays
// open once any episode from its own onward is done (replay-as-new, skips).
func (c *Curriculum) GamesOpen(st progress.State) []string {
	var out []string
	for _, g := range GameUnlocks {
		if st.Settings.FreePlay || c.ReachedEpisode(g.After, st) || st.Settings.Has(GrantGame+g.Game) {
			out = append(out, g.Game)
		}
	}
	for _, g := range MathGameUnlocks {
		if c.GameEarned(g.Game, st) || st.Settings.Has(GrantGame+g.Game) {
			out = append(out, g.Game)
		}
	}
	return out
}

// GameEarned reports whether the story itself has opened a mini-game.
func (c *Curriculum) GameEarned(game string, st progress.State) bool {
	after := GameAfter(game)
	if MathGame(game) {
		return st.Settings.Rules(progress.WorldCalcul).FreePlay || c.mathReached(after, st)
	}
	return after != "" && (st.Settings.FreePlay || c.ReachedEpisode(after, st))
}

// Voice lines of an unlock handed out ahead of the story (README « Débloquer
// avant l'heure »): the rod is lent, then his for good once it is earned.
const (
	RodLentLine   = "Surprise ! Le Pêcheur te prête sa canne à pêche ! Touche l'eau sur la carte pour pêcher."
	RodFisherLent = "Je t'ai prêté ma canne ! Lis une route presque sans faute, et elle sera à toi pour toujours !"
	RodKeptLine   = "Bravo ! Tu as réussi le défi du Pêcheur ! Sa canne à pêche est à toi pour toujours !"
)

// MathGameHints are the spoken instructions of the calcul mini-games.
var MathGameHints = []string{
	"Touche la ligne, là où se trouve le nombre !",
	"Touche les nombres, du plus petit au plus grand !",
	"Touche deux Poké Balls pour faire le nombre de la cible !",
	"Calcule, tape le résultat, puis touche OK !",
	"Éclate les bulles qui font le nombre du haut !",
	"Calcule, et touche le résultat dans la grille !",
	TraceDigitHint,
}

// Voice lines of the writing games (web/trace.js).
const (
	TraceLetterHint = "Suis le modèle avec ton doigt pour écrire la lettre !"
	TraceDigitHint  = "Suis le modèle avec ton doigt pour écrire le chiffre !"
)

func init() {
	UIPhrases = append(UIPhrases, RodLentLine, RodFisherLent, RodKeptLine, TraceLetterHint)
	UIPhrases = append(UIPhrases, MathGameHints...)
}

// GameAfter is the episode that opens a game ("" if the game is unknown).
func GameAfter(game string) string {
	for _, g := range append(append([]struct{ Game, After string }(nil), GameUnlocks...), MathGameUnlocks...) {
		if g.Game == game {
			return g.After
		}
	}
	return ""
}

func (c *Curriculum) validateGames() []error {
	var errs []error
	for _, g := range GameUnlocks {
		if c.Index(g.After) < 0 {
			errs = append(errs, fmt.Errorf("mini-jeu %q : épisode %q inconnu", g.Game, g.After))
		}
	}
	for _, g := range MathGameUnlocks {
		if len(c.Maths) > 0 && c.MathIndex(g.After) < 0 {
			errs = append(errs, fmt.Errorf("mini-jeu %q : épisode de calcul %q inconnu", g.Game, g.After))
		}
	}
	return errs
}
