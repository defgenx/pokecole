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
	{"livre", "ep02"},
	{"lecture", "ep03"},
	{"oreille", "ep03b"},
	{"atelier", "ep05"},
	{"mystere", "ep06b"},
	{"paires", "ep08"},
	{"tambour", "ep09b"},
	{"trou", "ep12b"},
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
	return out
}

// GameEarned reports whether the story itself has opened a mini-game.
func (c *Curriculum) GameEarned(game string, st progress.State) bool {
	after := GameAfter(game)
	return after != "" && (st.Settings.FreePlay || c.ReachedEpisode(after, st))
}

// Voice lines of an unlock handed out ahead of the story (README « Débloquer
// avant l'heure »): the rod is lent, then his for good once it is earned.
const (
	RodLentLine   = "Surprise ! Le Pêcheur te prête sa canne à pêche ! Touche l'eau sur la carte pour pêcher."
	RodFisherLent = "Je t'ai prêté ma canne ! Lis une route presque sans faute, et elle sera à toi pour toujours !"
	RodKeptLine   = "Bravo ! Tu as réussi le défi du Pêcheur ! Sa canne à pêche est à toi pour toujours !"
)

func init() { UIPhrases = append(UIPhrases, RodLentLine, RodFisherLent, RodKeptLine) }

// GameAfter is the episode that opens a game ("" if the game is unknown).
func GameAfter(game string) string {
	for _, g := range GameUnlocks {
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
	return errs
}
