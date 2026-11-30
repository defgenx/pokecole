package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

func stoneServer(t *testing.T) (*Server, *progress.Store) {
	t.Helper()
	cur, err := curriculum.Load(filepath.Join("../..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := progress.Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	store.ChoosePartner(4, 0)
	srv := New(cur, store, filepath.Join("../..", "web"), "/")
	srv.store = store
	return srv, store
}

func evolve(t *testing.T, srv *Server, species int, item string) (int, *partnerEvent) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"species": species, "item": item})
	rec := httptest.NewRecorder()
	srv.handleEvolve(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)))
	var res struct {
		Event *partnerEvent `json:"partner_event"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return rec.Code, res.Event
}

// A stone evolves a Pokémon no level will: the new form joins the
// collection at the same level and becomes the partner, the stone is spent,
// and the first form stays — one Évoli can become every one of its
// evolutions, a stone each.
func TestAStoneEvolvesAPokemon(t *testing.T) {
	srv, store := stoneServer(t)
	const evoli, aquali, voltali = 133, 134, 135
	store.Catch(evoli)
	store.SetActive(evoli, curriculum.XPForLevel(14))

	if code, _ := evolve(t, srv, evoli, "pierre-eau"); code != http.StatusConflict {
		t.Fatalf("evolved without the stone: %d", code)
	}
	store.AddItem("pierre-eau", 1)
	store.AddItem("pierre-foudre", 1)
	store.AddItem("peau-metal", 1)
	if code, _ := evolve(t, srv, evoli, "peau-metal"); code != http.StatusBadRequest {
		t.Fatalf("Peau Métal on Évoli: %d", code)
	}
	if code, _ := evolve(t, srv, 95, "peau-metal"); code != http.StatusBadRequest {
		t.Fatalf("evolved an Onix he does not have: %d", code)
	}

	// The team screen offers the two stones that fit Évoli.
	var offered []string
	for _, m := range srv.team(store.Snapshot()) {
		if m.Species == evoli {
			for _, st := range m.Stones {
				offered = append(offered, st.Item)
			}
		}
	}
	if len(offered) != 2 || offered[0] != "pierre-eau" || offered[1] != "pierre-foudre" {
		t.Fatalf("stones offered for Évoli: %v", offered)
	}

	code, ev := evolve(t, srv, evoli, "pierre-eau")
	if code != http.StatusOK || ev == nil || ev.From != evoli || ev.To != aquali || !ev.NewCatch || ev.Evolved == nil {
		t.Fatalf("evolution: %d %+v", code, ev)
	}
	st := store.Snapshot()
	if !contains(st.Pokedex, aquali) || !contains(st.Pokedex, evoli) || st.Bag["pierre-eau"] != 0 {
		t.Errorf("after the stone: pokédex %v, bag %v", st.Pokedex, st.Bag)
	}
	if p := srv.partnerView(st); p.Species != aquali || p.Level != 14 {
		t.Errorf("partner is #%d at level %d", p.Species, p.Level)
	}
	// Voltali is not in the Pokédex list: it joins the tall-grass collection.
	if code, ev := evolve(t, srv, evoli, "pierre-foudre"); code != http.StatusOK || ev.To != voltali {
		t.Fatalf("second evolution: %d %+v", code, ev)
	}
	if !contains(store.Snapshot().Wild, voltali) {
		t.Error("Voltali did not join the tall-grass collection")
	}
	// A Pokémon he already has is not offered again, even with the stone.
	store.AddItem("pierre-eau", 1)
	if code, _ := evolve(t, srv, evoli, "pierre-eau"); code != http.StatusConflict {
		t.Errorf("evolved into an Aquali he already has: %d", code)
	}
}

// A hidden object is a stone he can use first, then one that still has a
// Pokémon to give, never one already in the bag, and none once all are had.
func TestWhichStoneIsFound(t *testing.T) {
	srv, store := stoneServer(t)
	store.Catch(95) // Onix: Peau Métal can be used now
	for i := 0; i < 30; i++ {
		if got := srv.stoneToFind(store.Snapshot()); got != "peau-metal" {
			t.Fatalf("found %q with only an Onix to evolve", got)
		}
	}
	store.AddItem("peau-metal", 1)
	for i := 0; i < 30; i++ {
		if got := srv.stoneToFind(store.Snapshot()); got == "peau-metal" || got == "" {
			t.Fatalf("found %q with Peau Métal already in the bag", got)
		}
	}
	for _, stone := range srv.cur.Stones {
		for _, e := range stone.Evolves {
			if _, inDex := srv.cur.Pokemon[e.To]; inDex {
				store.Catch(e.To)
			} else {
				store.AddWild(e.To)
			}
		}
	}
	if got := srv.stoneToFind(store.Snapshot()); got != "" {
		t.Errorf("found %q with every stone evolution already his", got)
	}
}
