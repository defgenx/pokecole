package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adelvecchio/pokecole/internal/progress"
)

// finish posts a completed route with its stars.
func finish(t *testing.T, srv *httptest.Server, id string, stars int) resultResponse {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"items": []any{}, "stars": stars, "completed": true})
	resp, err := http.Post(srv.URL+"/api/session/"+id+"/result", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var res resultResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	return res
}

// A route already passed and replayed is no lesson of the day; one done
// without the stars asked still is.
func TestReplayOfAPassedLessonIsNoLesson(t *testing.T) {
	srv, store := serverAt(t, "ep05")
	store.SetDailyLimit(true)
	store.SetDailyGoals(progress.WorldLecture, 2, 0)
	store.UpdateRules(progress.WorldLecture, 3, false, 3)

	finish(t, srv, "ep01", 5) // ep01 was passed already: a replay
	if n := store.Snapshot().LessonsToday(time.Now()); n != 0 {
		t.Fatalf("a replay of a passed route counted as %d lesson(s)", n)
	}
	if store.Snapshot().ReplaysToday("ep01", time.Now()) != 1 {
		t.Fatal("the replay was not counted")
	}
	finish(t, srv, "ep06", 2) // done, not passed: a lesson
	finish(t, srv, "ep06", 4) // replayed to pass it: still a lesson
	if n := store.Snapshot().LessonsToday(time.Now()); n != 2 {
		t.Fatalf("two lessons on a route not passed yet, %d counted", n)
	}
}

// The replay limit closes a passed route once reached, for the day or per
// lesson; a route not passed yet stays open.
func TestReplayLimit(t *testing.T) {
	srv, store := serverAt(t, "ep05")
	code := func(id string) int { return getJSON(t, srv.URL+"/api/session/"+id, nil) }

	for range 3 {
		finish(t, srv, "ep01", 5) // no limit by default
	}
	if c := code("ep01"); c != http.StatusOK {
		t.Fatalf("replay without a limit: %d", c)
	}

	store.SetReplayLimit(3, progress.ReplayPerDay)
	if c := code("ep02"); c != http.StatusForbidden {
		t.Fatalf("a 4th replay of the day, on another route: %d", c)
	}
	var st stateView
	getJSON(t, srv.URL+"/api/state", &st)
	closed := map[string]bool{}
	for _, e := range st.Episodes {
		closed[e.ID] = e.ReplayClosed
	}
	if !closed["ep02"] || closed["ep06"] {
		t.Fatalf("closed: ep02 %v, ep06 %v", closed["ep02"], closed["ep06"])
	}
	if c := code("ep06"); c != http.StatusOK {
		t.Fatalf("the next route, not passed yet: %d", c)
	}

	store.SetReplayLimit(3, progress.ReplayPerLesson)
	if c := code("ep01"); c != http.StatusForbidden {
		t.Fatalf("ep01 replayed 3 times, limit 3 per lesson: %d", c)
	}
	if c := code("ep02"); c != http.StatusOK {
		t.Fatalf("ep02 never replayed today: %d", c)
	}
}

// Replays and the daily limit are independent: a passed route stays open
// once the day's objectives are done, counts for no mission, and only the
// replay limit closes it.
func TestReplayIsOutsideTheDailyLimit(t *testing.T) {
	srv, store := serverAt(t, "ep05")
	code := func(id string) int { return getJSON(t, srv.URL+"/api/session/"+id, nil) }
	store.SetDailyLimit(true)
	store.SetDailyGoals(progress.WorldLecture, 1, 1) // the lessons alone
	store.UpdateRules(progress.WorldLecture, 3, false, 3)

	finish(t, srv, "ep06", 5) // a new route: the day's lesson
	if !store.Snapshot().DayOverIn(progress.WorldLecture, time.Now()) {
		t.Fatal("one lesson of one objective: reading's day is over")
	}
	if c := code("ep07"); c != http.StatusForbidden {
		t.Fatalf("a new route after the day: %d", c)
	}
	if c := code("ep01"); c != http.StatusOK {
		t.Fatalf("a replay after the day: %d", c)
	}
	var st stateView
	getJSON(t, srv.URL+"/api/state", &st)
	replay := map[string]bool{}
	for _, e := range st.Episodes {
		replay[e.ID] = e.Replay
	}
	if !replay["ep01"] || replay["ep07"] {
		t.Fatalf("replay: ep01 %v, ep07 %v", replay["ep01"], replay["ep07"])
	}
	before := store.Snapshot().Today
	if res := finish(t, srv, "ep01", 5); len(res.QuestsDone) != 0 {
		t.Fatalf("a replay paid missions: %+v", res.QuestsDone)
	}
	after := store.Snapshot().Today
	if after.Lessons != before.Lessons || after.Progress["route"] != before.Progress["route"] || after.Progress["stars5"] != before.Progress["stars5"] {
		t.Fatal("a replay counted for the day")
	}
	// After the day, a route finished without its stars is a replay too.
	store.UpdateRules(progress.WorldLecture, 5, false, 3) // ep01–ep05 have 3 stars: none passed
	if c := code("ep02"); c != http.StatusOK {
		t.Fatalf("a route already done, not passed, after the day: %d", c)
	}
	before = store.Snapshot().Today
	finish(t, srv, "ep02", 3)
	if after := store.Snapshot().Today; after.Lessons != before.Lessons || after.Replays["ep02"] != 1 {
		t.Fatal("after the day, a route already done is a replay")
	}
	// The parent's box unticked: the end of the day closes replays too.
	store.SetDayClosesReplays(true)
	if c := code("ep02"); c != http.StatusForbidden {
		t.Fatalf("replays closed with the day: %d", c)
	}
	store.SetDayClosesReplays(false)
	store.SetReplayLimit(1, progress.ReplayPerDay)
	if c := code("ep03"); c != http.StatusForbidden {
		t.Fatalf("the replay limit after the day: %d", c)
	}
}
