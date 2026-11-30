package curriculum

import (
	"fmt"
	"strings"
)

// Everything the child reads or hears is about Pokémon (README « Le
// principe »): a sentence or a word problem about a tricycle or a queen
// belongs to another game.

// themeWords are the words of the Pokémon world besides the Pokémon's own
// names: enough for a text to belong to it.
var themeWords = []string{
	"Pokémon", "Poké Ball", "Super Ball", "Pokédex", "Dresseur", "Sacha", "Pêcheur", "Professeur",
	"Champion", "Ligue", "arène", "badge", "baie", "évolu", "pierre d'évolution", "Tour de Combat",
}

// Themed reports whether a text is about Pokémon: it names one, or uses a
// word of their world.
func (c *Curriculum) Themed(text string) bool {
	lower := strings.ToLower(text)
	for _, w := range themeWords {
		if strings.Contains(lower, strings.ToLower(w)) {
			return true
		}
	}
	for _, p := range c.Roster() {
		if p.Name != "" && strings.Contains(text, p.Name) {
			return true
		}
	}
	return false
}

// validateTheme refuses a reading sentence or a calcul word problem that is
// not about Pokémon. A sentence pictured by a Pokémon is about it.
func (c *Curriculum) validateTheme() []error {
	var errs []error
	for _, ep := range c.Episodes {
		for _, s := range ep.Sentences {
			if s.Pokemon == 0 && !c.Themed(s.Text) {
				errs = append(errs, fmt.Errorf("%s: phrase %q : rien de Pokémon dedans (un Pokémon, un Dresseur, une baie…)", ep.ID, s.Text))
			}
		}
	}
	for _, ep := range c.Maths {
		for _, p := range ep.Problems {
			if !c.Themed(p.Text) {
				errs = append(errs, fmt.Errorf("%s: problème %q : rien de Pokémon dedans (un Pokémon, un Dresseur, une baie…)", ep.ID, p.Text))
			}
		}
		if !c.Themed(ep.Story) || !c.Themed(ep.Boss.Taunt) {
			errs = append(errs, fmt.Errorf("%s: l'histoire ou la réplique du boss ne nomme aucun Pokémon", ep.ID))
		}
	}
	return errs
}
