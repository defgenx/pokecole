package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

// The calcul adventure is a course of its own: open from its route 1 on a
// brand-new save, each route opening the next, its catches in the same
// Pokédex — and the reading course untouched by it.
func TestCalculAdventureIsItsOwnCourse(t *testing.T) {
	cur, err := curriculum.Load(filepath.Join("../..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := progress.Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	store.ChoosePartner(4, 0)
	srv := httptest.NewServer(New(cur, store, filepath.Join("../..", "web"), "/").Routes())
	t.Cleanup(srv.Close)

	get := func(path string, dst any) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %s", path, resp.Status)
		}
		if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
			t.Fatal(err)
		}
	}

	var st stateView
	get("/api/state", &st)
	if len(st.Maths) != len(cur.Maths) || st.MathsNext != cur.Maths[0].ID {
		t.Fatalf("%d calcul stops, next %q", len(st.Maths), st.MathsNext)
	}
	if !st.Maths[0].Unlocked || st.Maths[1].Unlocked {
		t.Fatal("a new save opens calcul route 1 and nothing after it")
	}
	if st.NextID != cur.Episodes[0].ID {
		t.Fatalf("reading starts at %q", st.NextID)
	}

	first := cur.Maths[0]
	var sess curriculum.Session
	get("/api/session/"+first.ID, &sess)
	if sess.EpisodeID != first.ID || len(sess.Activities) < 4 {
		t.Fatalf("session %q with %d screens", sess.EpisodeID, len(sess.Activities))
	}

	var items []map[string]any
	for _, a := range sess.Activities {
		for _, it := range a.Items {
			items = append(items, map[string]any{"id": it.ID, "correct": true, "ms": 2000})
		}
	}
	body, _ := json.Marshal(map[string]any{"items": items, "stars": 5, "completed": true})
	resp, err := http.Post(srv.URL+"/api/session/"+first.ID+"/result", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var res resultResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if len(res.NewCatches) != 1 || res.NewCatches[0] != first.RewardPokemon {
		t.Errorf("catches %v, want the route's %d", res.NewCatches, first.RewardPokemon)
	}
	if res.Balls == 0 || res.PartnerEvent == nil {
		t.Error("a calcul route pays no Poké Balls or no experience")
	}
	if res.State.MathsNext != cur.Maths[1].ID || !res.State.Maths[1].Unlocked {
		t.Errorf("next calcul stop %q", res.State.MathsNext)
	}
	if res.State.NextID != cur.Episodes[0].ID || res.State.Tower {
		t.Error("a calcul route moved the reading course")
	}
	if store.Snapshot().LessonsToday(time.Now()) != 1 {
		t.Error("a calcul route does not count as a lesson of the day")
	}
	// The answers feed the review boxes, by kind.
	if _, ok := store.Snapshot().Speed["cpt"]; !ok {
		t.Errorf("no usual time for counting: %v", store.Snapshot().Speed)
	}
}
