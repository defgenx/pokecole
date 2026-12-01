package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

func adminPost(t *testing.T, h func(http.ResponseWriter, *http.Request), body string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body))))
	return rec.Code
}

// The parent lends the fishing rod before the story gives it: he can fish at
// once, the map announces it once, the Pêcheur keeps his challenge — and
// meeting it makes the rod his for good.
func TestTheRodLentAheadOfTheStory(t *testing.T) {
	srv, store := stoneServer(t)
	store.CompleteEpisode("ep01", 3, time.Now())
	if st := srv.state(); st.Rod || st.RodLent || len(st.Gifts) != 0 {
		t.Fatalf("before the grant: rod %v, lent %v, gifts %v", st.Rod, st.RodLent, st.Gifts)
	}
	if code := adminPost(t, srv.handleAdminGrant, `{"id":"rod","on":true}`); code != http.StatusOK {
		t.Fatalf("grant: %d", code)
	}
	st := srv.state()
	if !st.Rod || !st.RodLent || len(st.Gifts) != 1 || st.Gifts[0].ID != "rod" || st.Gifts[0].Line.Text != curriculum.RodLentLine {
		t.Fatalf("after the grant: rod %v, lent %v, gifts %+v", st.Rod, st.RodLent, st.Gifts)
	}
	// There are fish to read from the very first route.
	fish := 0
	for _, v := range srv.wildViews(store.Snapshot(), progress.WorldLecture) {
		if v.Water && v.Available {
			fish++
		}
	}
	if fish == 0 {
		t.Error("the rod is lent but no fish can be read yet")
	}
	// Told once.
	if code := adminPost(t, srv.handleTold, `{"id":"rod"}`); code != http.StatusOK {
		t.Fatalf("told: %d", code)
	}
	if st := srv.state(); len(st.Gifts) != 0 || !st.RodLent {
		t.Fatalf("after telling: gifts %+v, lent %v", st.Gifts, st.RodLent)
	}
	if code := adminPost(t, srv.handleTold, `{"id":"game:trou"}`); code != http.StatusBadRequest {
		t.Errorf("told an unlock that was never granted: %d", code)
	}

	// The Pêcheur's challenge, met with the rod already in hand.
	for _, ep := range srv.cur.Episodes {
		store.CompleteEpisode(ep.ID, 3, time.Now())
		if ep.ID == "ep12b" {
			break
		}
	}
	body, _ := json.Marshal(map[string]any{"stars": 5, "completed": true})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/session/ep13/result", bytes.NewReader(body))
	req.SetPathValue("id", "ep13")
	srv.handleResult(rec, req)
	var res resultResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.RodWon || !res.RodKept || res.State.RodLent || !res.State.Rod {
		t.Errorf("challenge met: won %v, kept %v, lent %v", res.RodWon, res.RodKept, res.State.RodLent)
	}
	// Taking the grant back changes nothing now: the story has given it.
	adminPost(t, srv.handleAdminGrant, `{"id":"rod","on":false}`)
	if !srv.state().Rod {
		t.Error("an earned rod was taken back")
	}
}

// A mini-game opened ahead of the story, taken back, and told again.
func TestAMiniGameOpenedAheadOfTheStory(t *testing.T) {
	srv, store := stoneServer(t)
	store.CompleteEpisode("ep01", 3, time.Now())
	has := func(game string) bool {
		for _, g := range srv.state().Games {
			if g == game {
				return true
			}
		}
		return false
	}
	if has("trou") {
		t.Fatal("« Le son manquant » is open after route 1")
	}
	adminPost(t, srv.handleAdminGrant, `{"id":"game:trou","on":true}`)
	if st := srv.state(); !has("trou") || len(st.Gifts) != 1 || st.Gifts[0].Line.Text != curriculum.NewGame {
		t.Fatalf("granted: open %v, gifts %+v", has("trou"), st.Gifts)
	}
	adminPost(t, srv.handleTold, `{"id":"game:trou"}`)
	adminPost(t, srv.handleAdminGrant, `{"id":"game:trou","on":false}`)
	if has("trou") {
		t.Error("the game stayed open after the grant was taken back")
	}
	adminPost(t, srv.handleAdminGrant, `{"id":"game:trou","on":true}`)
	if len(srv.state().Gifts) != 1 {
		t.Error("granted again, it is not announced again")
	}
	// A game the story has already opened is no news, and cannot be granted twice over.
	adminPost(t, srv.handleAdminGrant, `{"id":"game:memory","on":true}`)
	for _, g := range srv.state().Gifts {
		if g.ID == "game:memory" {
			t.Error("announced a game he already had")
		}
	}
	if code := adminPost(t, srv.handleAdminGrant, `{"id":"game:nope","on":true}`); code != http.StatusNotFound {
		t.Errorf("unknown unlock: %d", code)
	}
}

// The parent puts any object in the bag.
func TestTheParentGivesObjects(t *testing.T) {
	srv, store := stoneServer(t)
	balls := store.Snapshot().Balls
	for _, item := range []string{"balls", "superball", "berry", "ticket", "peau-metal"} {
		if code := adminPost(t, srv.handleAdminGive, `{"item":"`+item+`"}`); code != http.StatusOK {
			t.Errorf("give %s: %d", item, code)
		}
	}
	st := store.Snapshot()
	if st.Balls != balls+1 || st.Bag["superball"] != 1 || st.Bag["berry"] != 1 || st.Bag["peau-metal"] != 1 || st.Bag["ticket"] < 1 {
		t.Errorf("bag %v, balls %d", st.Bag, st.Balls)
	}
	if code := adminPost(t, srv.handleAdminGive, `{"item":"sword"}`); code != http.StatusNotFound {
		t.Errorf("unknown object: %d", code)
	}
}

// A save from before the reading games were spaced out keeps the games it
// had: carried over once, without an announcement, and never again.
func TestASaveKeepsTheGamesItHad(t *testing.T) {
	srv, store := stoneServer(t)
	for _, id := range []string{"ep01", "ep02", "ep03", "ep03b"} {
		store.CompleteEpisode(id, 3, time.Now())
	}
	st := srv.state()
	open := map[string]bool{}
	for _, g := range st.Games {
		open[g] = true
	}
	// Under the earlier schedule ep03b had opened these five.
	for _, g := range []string{"memory", "chasse", "livre", "lecture", "oreille"} {
		if !open[g] {
			t.Errorf("%s was open before and is closed now", g)
		}
	}
	if open["atelier"] || len(st.Gifts) != 0 {
		t.Errorf("atelier open %v, announcements %+v", open["atelier"], st.Gifts)
	}
	// A new save gets the new, slower schedule: nothing is carried over later.
	srv2, store2 := stoneServer(t)
	srv2.state() // the carry-over runs on an empty save
	for _, id := range []string{"ep01", "ep02", "ep03", "ep03b"} {
		store2.CompleteEpisode(id, 3, time.Now())
	}
	got := srv2.state().Games
	if len(got) != 3 {
		t.Errorf("a new save after ep03b has %v", got)
	}
}
