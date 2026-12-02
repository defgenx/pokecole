package api

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// The parent sets each world apart: calcul's own rules, its lessons of the
// day, and statistics that add up to the day's.
func TestAdminSeesAndSetsEachWorld(t *testing.T) {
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
	srv.store = store // what play() and adminPlay() bind for a request
	call := func(h func(http.ResponseWriter, *http.Request), body string, dst any) int {
		t.Helper()
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(body))))
		if dst != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
				t.Fatalf("%v: %s", err, rec.Body)
			}
		}
		return rec.Code
	}

	if code := call(srv.handleAdminSettings, `{"world":"calcul","min_stars":2,"free_play":true,"battle_lives":-1}`, nil); code != http.StatusOK {
		t.Fatalf("calcul rules: %d", code)
	}
	if code := call(srv.handleAdminSettings, `{"min_stars":4,"battle_lives":3,"daily_limit":true,"daily_lessons":1,"daily_missions":1,"calcul_lessons":1}`, nil); code != http.StatusOK {
		t.Fatalf("reading rules: %d", code)
	}
	now := time.Now()
	store.LogSession(120000, progress.WorldLecture, now)
	store.LogSession(60000, progress.WorldCalcul, now)
	store.LogAnswer("mot:Otaria", true, 2000, now)
	store.LogAnswer("add:3+2", true, 4000, now)
	store.LogAnswer("add:3+2", false, 0, now)
	store.Answer("add:3+2", false, now)

	var sum adminSummary
	call(srv.handleAdminSummary, ``, &sum)
	if r := sum.Rules[progress.WorldCalcul]; r.MinStars != 2 || !r.FreePlay || r.BattleLives != -1 {
		t.Errorf("calcul rules %+v", r)
	}
	if r := sum.Rules[progress.WorldLecture]; r.MinStars != 4 || r.FreePlay || r.BattleLives != 3 {
		t.Errorf("reading rules %+v", r)
	}
	if sum.DailyGoals[progress.WorldLecture] != 1 || sum.DailyGoals[progress.WorldCalcul] != 1 {
		t.Errorf("daily goals %v", sum.DailyGoals)
	}
	day := sum.Days[len(sum.Days)-1]
	lec, cal := day.Worlds[progress.WorldLecture], day.Worlds[progress.WorldCalcul]
	if lec.PlayMin+cal.PlayMin != day.PlayMin || lec.Sessions+cal.Sessions != day.Sessions || lec.Answers+cal.Answers != day.Answers {
		t.Errorf("the worlds do not add up to the day: %+v + %+v vs %+v", lec, cal, day)
	}
	if cal.PlayMin != 1 || cal.Answers != 2 || cal.Right != 1 || cal.AvgMS != 4000 || lec.Answers != 1 || lec.AvgMS != 2000 {
		t.Errorf("lecture %+v, calcul %+v", lec, cal)
	}
	if day.Kinds["add"].World != progress.WorldCalcul || day.Kinds["mot"].World != progress.WorldLecture {
		t.Errorf("kinds %+v", day.Kinds)
	}
	worlds := map[string]string{}
	for _, it := range sum.Items {
		worlds[it.ID] = it.World
	}
	if worlds["add:3+2"] != progress.WorldCalcul {
		t.Errorf("items %v", worlds)
	}
	for _, e := range sum.Episodes {
		if want := map[bool]string{true: progress.WorldCalcul, false: progress.WorldLecture}[e.Subject != ""]; e.World != want {
			t.Fatalf("%s is in %q", e.ID, e.World)
		}
	}

	// In the game: calcul is in free play, reading is not; a calcul fight
	// has unlimited hearts; and each world closes on its own lesson.
	st := srv.state()
	if !st.Maths[len(st.Maths)-1].Unlocked || st.Episodes[1].Unlocked {
		t.Error("free play is calcul's alone")
	}
	if got := cur.BuildMathSession(&cur.Maths[0], store.Snapshot(), now).Lives; got != -1 {
		t.Errorf("calcul fight with %d hearts", got)
	}
	store.AddLesson(progress.WorldCalcul, now, nil)
	st = srv.state()
	if st.Daily == nil {
		t.Fatal("no daily view")
	}
	if c, l := st.Daily.Worlds[progress.WorldCalcul], st.Daily.Worlds[progress.WorldLecture]; !c.LessonsOver || c.Goal != 1 || c.Done != 1 || l.LessonsOver || l.Done != 0 {
		t.Errorf("daily %+v", st.Daily)
	}
}

// In the calcul world a wild Pokémon is met by calculating, and who is out
// follows the calcul course: nothing to do with what he can read.
func TestCalculGrassAsksCalculations(t *testing.T) {
	cur, err := curriculum.Load(filepath.Join("../..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := progress.Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	store.ChoosePartner(4, 0)
	store.AddBalls(20)
	srv := httptest.NewServer(New(cur, store, filepath.Join("../..", "web"), "/").Routes())
	t.Cleanup(srv.Close)

	if code := getJSON(t, srv.URL+"/api/wild?world=calcul", nil); code != http.StatusConflict {
		t.Fatalf("calcul grass before its first route: %d", code)
	}
	if code := getJSON(t, srv.URL+"/api/wild/calcul", nil); code != http.StatusConflict {
		t.Fatalf("an encounter's calculations before the first route: %d", code)
	}

	store.CompleteEpisode(cur.Maths[0].ID, 3, time.Now())
	var st stateView
	getJSON(t, srv.URL+"/api/state", &st)
	if st.WildCalcul.Available == 0 || st.Wild.Available != 0 {
		t.Fatalf("after calcul route 1: %d out in calcul, %d in reading", st.WildCalcul.Available, st.Wild.Available)
	}
	if code := getJSON(t, srv.URL+"/api/wild", nil); code != http.StatusConflict {
		t.Fatalf("the reading grass opened with a calcul route: %d", code)
	}
	var pool wildPoolView
	getJSON(t, srv.URL+"/api/wild?world=calcul", &pool)
	grass := 0
	for _, p := range pool.Pokemon {
		if p.Available && !p.Water {
			grass = p.ID
		}
	}
	if grass == 0 {
		t.Fatal("nobody in the calcul grass after route 1")
	}

	var enc struct {
		Items []curriculum.Item `json:"items"`
	}
	getJSON(t, srv.URL+"/api/wild/calcul", &enc)
	if len(enc.Items) != curriculum.MathWildRounds {
		t.Fatalf("%d calculations in an encounter", len(enc.Items))
	}

	throw := func(world string) int {
		b, _ := json.Marshal(map[string]any{"id": grass, "attempt": 1, "world": world,
			"items": []map[string]any{{"id": enc.Items[0].ID, "correct": false}}})
		resp, err := http.Post(srv.URL+"/api/wild/catch", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := throw(""); code != http.StatusBadRequest {
		t.Fatalf("a reading-world catch with no reading route done: %d", code)
	}
	if _, kept := store.Snapshot().Items[enc.Items[0].ID]; kept {
		t.Fatal("a refused throw recorded its calculations")
	}
	if code := throw(progress.WorldCalcul); code != http.StatusOK {
		t.Fatalf("a calcul-world catch: %d", code)
	}
	// A missed calculation is kept: it comes back in a route's warm-up.
	if _, kept := store.Snapshot().Items[enc.Items[0].ID]; !kept {
		t.Fatalf("%s was not recorded with the throw", enc.Items[0].ID)
	}
}

// The calcul world has the Tower and trainers too: closed before its first
// route, then the same floors with calculations for rounds.
func TestCalculTowerAndTrainers(t *testing.T) {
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

	trainer := fmt.Sprintf("/api/session/dresseur-%d-1", curriculum.MathRegionBase)
	for _, path := range []string{"/api/session/" + curriculum.MathTowerID, trainer} {
		if code := getJSON(t, srv.URL+path, nil); code != http.StatusConflict {
			t.Fatalf("%s before the first calcul route: %d", path, code)
		}
	}
	store.CompleteEpisode(cur.Maths[0].ID, 3, time.Now())
	var st stateView
	getJSON(t, srv.URL+"/api/state", &st)
	key := fmt.Sprintf("%d:1", curriculum.MathRegionBase)
	if !st.MathTower || st.Tower || st.TrainerMons[key].Pokemon == 0 {
		t.Fatalf("after calcul route 1: math tower %v, reading tower %v, trainer %v", st.MathTower, st.Tower, st.TrainerMons[key])
	}

	rounds := func(path string) curriculum.Session {
		var sess curriculum.Session
		if code := getJSON(t, srv.URL+path, &sess); code != http.StatusOK {
			t.Fatalf("%s: %d", path, code)
		}
		f := sess.Activities[0].Fight
		if f == nil || len(f.Rounds) < 3 {
			t.Fatalf("%s: no fight", path)
		}
		for _, it := range f.Rounds {
			if it.Math == nil {
				t.Fatalf("%s: round %s is not a calculation", path, it.ID)
			}
		}
		return sess
	}
	post := func(path string, body map[string]any) resultResponse {
		b, _ := json.Marshal(body)
		resp, err := http.Post(srv.URL+path+"/result", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var res resultResponse
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&res) != nil {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		return res
	}

	tr := rounds(trainer)
	if len(tr.Activities[0].Fight.Rounds) != 3 || tr.Trainer == nil || tr.Trainer.Key != key {
		t.Fatalf("trainer battle: %d rounds, %+v", len(tr.Activities[0].Fight.Rounds), tr.Trainer)
	}
	if res := post(trainer, map[string]any{"completed": true}); !res.TrainerWon {
		t.Fatal("the calcul trainer was not beaten")
	}

	tower := rounds("/api/session/" + curriculum.MathTowerID)
	if tower.Tower == nil || tower.Tower.Floor != 1 {
		t.Fatalf("tower: %+v", tower.Tower)
	}
	res := post("/api/session/"+curriculum.MathTowerID, map[string]any{
		"floor": 1, "rounds": tower.Tower.Rounds, "points": tower.Tower.Need,
	})
	if !res.TowerPassed || store.Snapshot().TowerFloor != 1 {
		t.Fatalf("floor 1 not cleared: %+v, floor %d", res.TowerPassed, store.Snapshot().TowerFloor)
	}
}
