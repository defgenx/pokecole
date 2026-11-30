package api

// Unlocks the parent hands out ahead of the story (README « Débloquer avant
// l'heure »): the fishing rod, any mini-game, and objects for the bag.

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

// giftView is an early unlock the child has not been told about yet: the map
// announces it once.
type giftView struct {
	ID    string    `json:"id"`
	Emoji string    `json:"emoji"`
	Title string    `json:"title"`
	Line  voiceLine `json:"line"`
}

// gifts lists the granted unlocks still to announce — only those that
// change something for him: one the story has opened since is not news.
func (s *Server) gifts(st progress.State) []giftView {
	told := map[string]bool{}
	for _, t := range st.Told {
		told[t] = true
	}
	out := []giftView{}
	for _, id := range st.Settings.Granted {
		if told[id] {
			continue
		}
		switch game, isGame := strings.CutPrefix(id, curriculum.GrantGame); {
		case id == curriculum.GrantRod && s.cur.RodLent(st):
			out = append(out, giftView{ID: id, Emoji: "🎣", Title: "La canne à pêche",
				Line: s.line(curriculum.RodLentLine, curriculum.RodLentLine)})
		case isGame && !s.cur.GameEarned(game, st):
			out = append(out, giftView{ID: id, Emoji: "🎮", Title: "Un nouveau mini-jeu",
				Line: s.line(curriculum.NewGame, curriculum.NewGame)})
		}
	}
	return out
}

// handleTold records that the map announced an early unlock ({"id"}).
func (s *Server) handleTold(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !s.store.Snapshot().Settings.Has(req.ID) {
		http.Error(w, "cadeau inconnu", http.StatusBadRequest)
		return
	}
	s.store.Tell(req.ID)
	s.save()
	writeJSON(w, http.StatusOK, map[string]any{"state": s.state()})
}

// unlockView is one thing the story opens, as the admin shows it: open by
// the story (Earned), or by the parent (Granted).
type unlockView struct {
	ID      string `json:"id"` // "rod", "game:memory"
	Earned  bool   `json:"earned"`
	Granted bool   `json:"granted"`
	// After is the episode that opens a mini-game in the story.
	After string `json:"after,omitempty"`
}

func (s *Server) unlocks(st progress.State) []unlockView {
	out := []unlockView{{ID: curriculum.GrantRod, Earned: s.cur.RodEarned(st), Granted: st.Settings.Has(curriculum.GrantRod)}}
	for _, g := range append(append([]struct{ Game, After string }(nil), curriculum.GameUnlocks...), curriculum.MathGameUnlocks...) {
		id := curriculum.GrantGame + g.Game
		v := unlockView{ID: id, Earned: s.cur.GameEarned(g.Game, st), Granted: st.Settings.Has(id)}
		if ep, ok := s.cur.Episode(g.After); ok {
			v.After = ep.Title
		}
		out = append(out, v)
	}
	return out
}

// handleAdminGrant opens an unlock now, or takes it back ({"id", "on"}).
// Taking back what the story has opened changes nothing: it stays open.
func (s *Server) handleAdminGrant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
		On bool   `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "requête invalide", http.StatusBadRequest)
		return
	}
	known := false
	for _, u := range s.unlocks(s.store.Snapshot()) {
		known = known || u.ID == req.ID
	}
	if !known {
		http.Error(w, "déblocage inconnu", http.StatusNotFound)
		return
	}
	s.store.Grant(req.ID, req.On)
	s.adminDone(w)
}

// bagItems are the objects a parent can put in the bag, besides the stones.
var bagItems = map[string]bool{"balls": true, "superball": true, "berry": true, "ticket": true}

// handleAdminGive puts one object in the bag ({"item"}): a Poké Ball, a
// Super Ball, a berry, a game ticket or an evolution stone.
func (s *Server) handleAdminGive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Item string `json:"item"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "requête invalide", http.StatusBadRequest)
		return
	}
	_, stone := s.cur.Stone(req.Item)
	switch {
	case req.Item == "balls":
		s.store.AddBalls(1)
	case bagItems[req.Item] || stone:
		s.store.AddItem(req.Item, 1)
	default:
		http.Error(w, "objet inconnu", http.StatusNotFound)
		return
	}
	s.adminDone(w)
}
