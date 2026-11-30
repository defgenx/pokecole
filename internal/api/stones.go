package api

// Evolution stones (README « Les pierres d'évolution »): found on the map
// among the hidden objects, kept in the bag, used from the team screen.

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

// stoneView is a stone as the team screen shows it: in the bag (Count), or
// as a choice under a Pokémon it can evolve now (To).
type stoneView struct {
	Item   string `json:"item"`
	Name   string `json:"name"`
	Emoji  string `json:"emoji"`
	Count  int    `json:"count,omitempty"`
	To     int    `json:"to,omitempty"`
	ToName string `json:"to_name,omitempty"`
}

// owns reports whether a species is in one of his collections.
func owns(st progress.State, id int) bool {
	return contains(st.Pokedex, id) || contains(st.Wild, id)
}

// stoneBag lists the stones he holds, in stones.json order.
func (s *Server) stoneBag(st progress.State) []stoneView {
	out := []stoneView{}
	for _, stone := range s.cur.Stones {
		if n := st.Bag[stone.ID]; n > 0 {
			out = append(out, stoneView{Item: stone.ID, Name: stone.Name, Emoji: stone.Emoji, Count: n})
		}
	}
	return out
}

// stoneChoices are the stones in the bag that evolve this form into a
// Pokémon he does not have yet.
func (s *Server) stoneChoices(st progress.State, species int) []stoneView {
	var out []stoneView
	for _, stone := range s.cur.Stones {
		to, ok := stone.Evolution(species)
		if !ok || st.Bag[stone.ID] <= 0 || owns(st, to) {
			continue
		}
		name, _ := s.pokemonName(to)
		out = append(out, stoneView{Item: stone.ID, Name: stone.Name, Emoji: stone.Emoji, To: to, ToName: name})
	}
	return out
}

// stoneToFind draws the stone a hidden object turns out to be: one he can
// use on a Pokémon of his team now, else one that still has a Pokémon to
// give him, and none ("") once every stone evolution is in his collections.
// A stone already in the bag is not found a second time.
func (s *Server) stoneToFind(st progress.State) string {
	forms := map[int]bool{}
	for _, m := range s.team(st) {
		forms[m.Species] = true
	}
	var now, later []string
	for _, stone := range s.cur.Stones {
		if st.Bag[stone.ID] > 0 {
			continue
		}
		usable, useful := false, false
		for _, e := range stone.Evolves {
			if !owns(st, e.To) {
				useful = true
				usable = usable || forms[e.From]
			}
		}
		switch {
		case usable:
			now = append(now, stone.ID)
		case useful:
			later = append(later, stone.ID)
		}
	}
	if len(now) == 0 {
		now = later
	}
	if len(now) == 0 {
		return ""
	}
	return now[rand.IntN(len(now))]
}

// handleEvolve uses a stone on one of his Pokémon ({"species", "item"}).
// The new form joins his collection at the level of the one it came from
// and becomes the partner; the stone is spent.
func (s *Server) handleEvolve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Species int    `json:"species"`
		Item    string `json:"item"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "corps invalide", http.StatusBadRequest)
		return
	}
	st := s.store.Snapshot()
	stone, known := s.cur.Stone(req.Item)
	to, fits := stone.Evolution(req.Species)
	var from *memberView
	for _, m := range s.team(st) {
		if m.Species == req.Species {
			m := m
			from = &m
		}
	}
	switch {
	case !known || !fits:
		http.Error(w, "cette pierre ne fait pas évoluer ce Pokémon", http.StatusBadRequest)
		return
	case from == nil:
		http.Error(w, "ce Pokémon n'est pas dans ton équipe", http.StatusBadRequest)
		return
	case owns(st, to):
		http.Error(w, "tu as déjà ce Pokémon", http.StatusConflict)
		return
	case !s.store.AddItem(stone.ID, -1):
		http.Error(w, "tu n'as pas cette pierre", http.StatusConflict)
		return
	}

	fn, fs := s.pokemonName(req.Species)
	tn, ts := s.pokemonName(to)
	evolving := s.line(curriculum.PartnerEvolvingPhrase(fn), curriculum.PartnerEvolvingPhrase(fs))
	evolved := s.line(curriculum.PartnerEvolvedPhrase(fn, tn), curriculum.PartnerEvolvedPhrase(fs, ts))
	ev := &partnerEvent{
		FromLevel: from.Level, ToLevel: from.Level,
		From: req.Species, To: to, ToName: tn, Evolving: &evolving, Evolved: &evolved,
	}
	if _, inDex := s.cur.Pokemon[to]; inDex {
		ev.NewCatch = s.store.Catch(to)
	} else {
		ev.NewCatch = s.store.AddWild(to)
	}
	s.store.SetActive(s.cur.Base(to), curriculum.XPForLevel(from.Level))
	s.store.TrainerGain(catchTrainerXP)
	tev, m := s.settle()
	s.save()
	writeJSON(w, http.StatusOK, map[string]any{"partner_event": ev, "trainer_event": tev,
		"milestone": milestoneLine(s, m), "state": s.state()})
}
