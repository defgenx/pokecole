package curriculum

import (
	"fmt"
	"os"
	"path/filepath"

	"errors"
)

// Evolution stones (data/stones.json, README « Les pierres d'évolution »): an
// object found on the map that evolves a Pokémon no level ever will — Évoli
// into Aquali, Onix into Steelix.

// Stone is one evolution object and the evolutions it triggers.
type Stone struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Emoji   string     `json:"emoji"`
	Evolves []StoneEvo `json:"evolves"`
}

// StoneEvo is one evolution: the form it applies to, the form it gives.
type StoneEvo struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Voice lines of the stones.
const (
	FoundStone = "Ouah ! Une pierre d'évolution ! Ouvre ton équipe pour t'en servir."
	StoneHint  = "Tu as une pierre d'évolution ! Touche-la pour faire évoluer ton Pokémon."
)

func (c *Curriculum) loadStones(dir string) error {
	err := readJSON(filepath.Join(dir, "stones.json"), &c.Stones)
	if err != nil && os.IsNotExist(errors.Unwrap(err)) {
		return nil // a game without stones
	}
	return err
}

// Stone returns a stone by id.
func (c *Curriculum) Stone(id string) (Stone, bool) {
	for _, s := range c.Stones {
		if s.ID == id {
			return s, true
		}
	}
	return Stone{}, false
}

// Evolution is what a stone does to a form, if anything.
func (s Stone) Evolution(from int) (to int, ok bool) {
	for _, e := range s.Evolves {
		if e.From == from {
			return e.To, true
		}
	}
	return 0, false
}

// validateStones: every stone is named and drawn, its Pokémon exist, and no
// form is the result of two evolutions — by stone or by level.
func (c *Curriculum) validateStones() []error {
	var errs []error
	ids, results := map[string]bool{}, map[int]string{}
	for _, s := range c.Stones {
		if s.ID == "" || s.Name == "" || s.Emoji == "" || len(s.Evolves) == 0 {
			errs = append(errs, fmt.Errorf("stones.json: %q: il faut un id, un nom, un emoji et une évolution", s.ID))
		}
		if ids[s.ID] {
			errs = append(errs, fmt.Errorf("stones.json: %q en double", s.ID))
		}
		ids[s.ID] = true
		for _, e := range s.Evolves {
			for _, id := range []int{e.From, e.To} {
				if _, ok := c.AnyPokemon(id); !ok {
					errs = append(errs, fmt.Errorf("stones.json: %s: #%d absent de pokemon.json et d'arcade.json", s.ID, id))
				}
			}
			if prev, dup := results[e.To]; dup {
				errs = append(errs, fmt.Errorf("stones.json: #%d est déjà donné par %s", e.To, prev))
			}
			results[e.To] = s.ID
			// The new form becomes a team member of its own: it must not be a
			// later stage of a level line, or it would show as that line's.
			if c.Base(e.To) != e.To {
				errs = append(errs, fmt.Errorf("stones.json: %s: #%d est déjà une évolution par niveau", s.ID, e.To))
			}
			if e.From == e.To {
				errs = append(errs, fmt.Errorf("stones.json: %s: #%d évolue en lui-même", s.ID, e.From))
			}
		}
	}
	return errs
}

// stoneSpeech lists the stones' voice lines: the two hints, and the pair of
// evolution lines of each evolution.
func (c *Curriculum) stoneSpeech() []string {
	if len(c.Stones) == 0 {
		return nil
	}
	name := func(id int) string { p, _ := c.AnyPokemon(id); return p.Spoken() }
	out := []string{FoundStone, StoneHint}
	for _, s := range c.Stones {
		for _, e := range s.Evolves {
			out = append(out, PartnerEvolvingPhrase(name(e.From)), PartnerEvolvedPhrase(name(e.From), name(e.To)), PartnerLevelPhrase(name(e.To)))
		}
	}
	return out
}
