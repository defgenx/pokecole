package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adelvecchio/pokecole/internal/curriculum"
)

// rewardShiny builds a route's session and reports whether its reward came out shiny.
func rewardShiny(t *testing.T, srv *httptest.Server, id string) bool {
	t.Helper()
	var s curriculum.Session
	if c := getJSON(t, srv.URL+"/api/session/"+id, &s); c != http.StatusOK {
		t.Fatalf("session %s: %d", id, c)
	}
	for _, a := range s.Activities {
		if a.Reward != nil {
			return a.Reward.Shiny
		}
	}
	t.Fatalf("%s has no reward", id)
	return false
}

// A Pokémon shows shiny only once it was caught shiny: never on its first
// catch, never by beating it in the Tower.
func TestShinyOnlyWhenCaughtShiny(t *testing.T) {
	cur, err := curriculum.Load(filepath.Join("../..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	srv, store := serverAt(t, "ep05")
	ep, _ := cur.Episode("ep01")
	reward := ep.RewardPokemon

	// ep01 is done, but its reward is not in the Pokédex: a first catch.
	store.Uncatch(reward)
	for range 60 {
		if rewardShiny(t, srv, "ep01") {
			t.Fatal("a Pokémon caught for the first time came out shiny")
		}
	}
	// Already his: a replay can bring the shiny (1 in 6).
	store.Catch(reward)
	shiny := false
	for range 200 {
		if shiny = rewardShiny(t, srv, "ep01"); shiny {
			break
		}
	}
	if !shiny {
		t.Fatal("200 replays of a Pokémon he has, never a shiny")
	}

	// A guardian floor beaten with the guardian in the Pokédex: it stays normal.
	for f := 1; f < curriculum.GuardianEvery; f++ {
		store.ClearFloor(f)
	}
	guard, ok := cur.TowerOpponent(curriculum.GuardianEvery, store.Snapshot())
	if !ok {
		t.Fatal("no guardian on the tenth floor")
	}
	store.Catch(guard.ID)
	b, _ := json.Marshal(map[string]any{"floor": curriculum.GuardianEvery, "rounds": 8, "points": 16})
	resp, err := http.Post(srv.URL+"/api/session/"+curriculum.TowerID+"/result", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if st := store.Snapshot(); st.TowerFloor != curriculum.GuardianEvery || slices.Contains(st.Shiny, guard.ID) {
		t.Fatalf("floor %d, shiny %v: a beaten guardian turned shiny", st.TowerFloor, st.Shiny)
	}

	// The admin puts a shiny back in its normal form, still caught.
	store.MarkShiny(reward)
	store.Unshiny(reward)
	if st := store.Snapshot(); slices.Contains(st.Shiny, reward) || !slices.Contains(st.Pokedex, reward) {
		t.Fatalf("after Unshiny: shiny %v, caught %v", st.Shiny, slices.Contains(st.Pokedex, reward))
	}
}
