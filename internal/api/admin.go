package api

// The parent backoffice: inspect the savegame, rename the child, replay or
// force-complete an episode, fix the Pokédex, or wipe everything.
//
// Behind the Google sign-in when it is configured (auth.go), like the voice
// studio; open otherwise.

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
)

type adminEpisodeView struct {
	ID          string    `json:"id"`
	Route       int       `json:"route"`
	Title       string    `json:"title"`
	Region      string    `json:"region"`
	Legendary   bool      `json:"legendary,omitempty"`
	Badge       string    `json:"badge,omitempty"`
	Unlocked    bool      `json:"unlocked"`
	Completions int       `json:"completions"`
	BestStars   int       `json:"best_stars"`
	LastPlayed  time.Time `json:"last_played"`
	Catches     []int     `json:"catches"`
	// World is the adventure (lecture | calcul); Subject is "calcul" for a
	// route of the calcul adventure; Level its year.
	World   string `json:"world"`
	Subject string `json:"subject,omitempty"`
	Level   string `json:"level,omitempty"`
}

type adminItemView struct {
	ID       string    `json:"id"`
	World    string    `json:"world"` // lecture | calcul
	Box      int       `json:"box"`
	Seen     int       `json:"seen"`
	Correct  int       `json:"correct"`
	LastSeen time.Time `json:"last_seen"`
	Due      bool      `json:"due"`
}

type adminPokemonView struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Caught bool   `json:"caught"`
	Shiny  bool   `json:"shiny"`
}

type adminSummary struct {
	Locked     bool              `json:"locked"`              // private: a picture code guards it
	LockFails  int               `json:"lock_fails"`          // wrong codes since the last right one
	LockClosed bool              `json:"lock_closed"`         // too many: closed until reopened
	LockUntil  time.Time         `json:"lock_until,omitzero"` // no try before this (a wait under way)
	Name       string            `json:"name"`
	Stars      int               `json:"stars"`
	Streak     int               `json:"streak"`
	LastDay    string            `json:"last_day"`
	UpdatedAt  time.Time         `json:"updated_at"`
	TowerFloor int               `json:"tower_floor"`
	Records    map[string]int    `json:"records"`
	GamesOpen  []string          `json:"games_open"` // the mini-games unlocked for this child
	Settings   progress.Settings `json:"settings"`
	// Stones is every evolution stone with how many he holds (Count 0 too):
	// the parent can hand one out. Bag: Poké Balls, Super Balls, berries and
	// tickets held. Unlocks: the rod and the mini-games, opened or not.
	Stones  []stoneView    `json:"stones"`
	Bag     map[string]int `json:"bag"`
	Unlocks []unlockView   `json:"unlocks"`
	// Rules is each world's policy in force (calcul falls back on reading's
	// until it is given its own); DailyGoals its lessons and DailyMissions
	// its objectives of the day under the limit.
	Rules         map[string]progress.WorldRules `json:"rules"`
	DailyGoals    map[string]int                 `json:"daily_goals"`
	DailyMissions map[string]int                 `json:"daily_missions"`
	Today         struct {
		Lessons int `json:"lessons"`
		Calcul  int `json:"calcul"`  // those of Lessons that were calcul routes
		Replays int `json:"replays"` // replays of a passed lesson
	} `json:"today"` // the daily limit's counters
	Episodes []adminEpisodeView            `json:"episodes"`
	Items    []adminItemView               `json:"items"`
	Pokedex  []adminPokemonView            `json:"pokedex"`
	Exams    []adminExamView               `json:"exams"`
	Fluency  []progress.FluencyRun         `json:"fluency"`
	Speed    map[string]progress.SpeedStat `json:"speed"`
	// Statistics (README « Statistiques »): the last DaysKept days, oldest
	// first, empty days included; the items he is slowest on.
	Days    []adminDayView  `json:"days"`
	Slowest []adminSlowView `json:"slowest"`
}

func (s *Server) handleAdminSummary(w http.ResponseWriter, r *http.Request) {
	st := s.store.Snapshot()
	now := time.Now()

	out := adminSummary{
		Locked:     st.Lock != nil,
		LockFails:  lockFails(st),
		LockClosed: st.Lock != nil && st.Lock.Fails >= progress.LockClosedAt,
		Name:       st.Name,
		Stars:      st.Stars,
		Streak:     st.Streak,
		LastDay:    st.LastDay,
		UpdatedAt:  st.UpdatedAt,
		TowerFloor: st.TowerFloor,
		Records:    st.Records,
		Settings:   st.Settings,
		Exams:      s.adminExams(st),
		Fluency:    st.Fluency,
		Speed:      st.Speed,
	}
	for _, stone := range s.cur.Stones {
		out.Stones = append(out.Stones, stoneView{Item: stone.ID, Name: stone.Name, Emoji: stone.Emoji, Count: st.Bag[stone.ID]})
	}
	out.Bag = map[string]int{"balls": st.Balls, "superball": st.Bag["superball"], "berry": st.Bag["berry"], "ticket": st.Bag["ticket"]}
	out.Unlocks = s.unlocks(st)
	if st.Lock != nil && st.Lock.Until.After(now) {
		out.LockUntil = st.Lock.Until
	}
	out.Today.Lessons = st.LessonsToday(time.Now())
	out.Today.Calcul = st.LessonsTodayIn(progress.WorldCalcul, time.Now())
	out.Today.Replays = st.ReplaysToday("", time.Now())
	out.Rules, out.DailyGoals, out.DailyMissions = map[string]progress.WorldRules{}, map[string]int{}, map[string]int{}
	for _, w := range []string{progress.WorldLecture, progress.WorldCalcul} {
		out.Rules[w] = st.Settings.Rules(w)
		out.DailyGoals[w] = st.Settings.DailyGoalIn(w)
		out.DailyMissions[w] = st.Settings.DailyObjectivesIn(w)
	}
	out.GamesOpen = s.cur.GamesOpen(st)
	out.Days, out.Slowest = adminStats(st, time.Now())

	unlocked := true
	for _, ep := range s.cur.Episodes {
		stat := st.Episodes[ep.ID]
		v := adminEpisodeView{
			ID:          ep.ID,
			Route:       ep.Route,
			Title:       ep.Title,
			Region:      ep.Region,
			Legendary:   ep.Legendary,
			World:       progress.WorldLecture,
			Unlocked:    unlocked,
			Completions: stat.Completions,
			BestStars:   stat.BestStars,
			LastPlayed:  stat.LastPlayed,
			Catches:     ep.CatchablePokemon(),
		}
		if ep.Badge != nil {
			v.Badge = ep.Badge.Name
		}
		out.Episodes = append(out.Episodes, v)
		unlocked = unlocked && stat.Completions > 0
	}
	// The calcul adventure follows, a chain of its own.
	unlocked = true
	for _, ep := range s.cur.Maths {
		stat := st.Episodes[ep.ID]
		v := adminEpisodeView{
			ID: ep.ID, Route: ep.Route, Title: ep.Title, Region: ep.Region, Legendary: ep.Legendary,
			Subject: ep.Subject, Level: ep.Level, World: progress.WorldCalcul,
			Unlocked: unlocked, Completions: stat.Completions, BestStars: stat.BestStars,
			LastPlayed: stat.LastPlayed, Catches: ep.CatchablePokemon(),
		}
		if ep.Badge != nil {
			v.Badge = ep.Badge.Name
		}
		out.Episodes = append(out.Episodes, v)
		unlocked = unlocked && stat.Completions > 0
	}

	for id, it := range st.Items {
		kind, _, _ := strings.Cut(id, ":")
		out.Items = append(out.Items, adminItemView{
			ID:       id,
			World:    curriculum.WorldOfKind(kind),
			Box:      it.Box,
			Seen:     it.Seen,
			Correct:  it.Correct,
			LastSeen: it.LastSeen,
			Due:      it.Due(now),
		})
	}
	// Weakest first, so the top of the list is what to practise tonight.
	sort.Slice(out.Items, func(i, j int) bool {
		if out.Items[i].Box != out.Items[j].Box {
			return out.Items[i].Box < out.Items[j].Box
		}
		return out.Items[i].ID < out.Items[j].ID
	})

	caught := map[int]bool{}
	for _, id := range st.Pokedex {
		caught[id] = true
	}
	shiny := map[int]bool{}
	for _, id := range st.Shiny {
		shiny[id] = true
	}
	for _, id := range s.cur.PokemonOrder {
		out.Pokedex = append(out.Pokedex, adminPokemonView{
			ID:     id,
			Name:   s.cur.Pokemon[id].Name,
			Caught: caught[id],
			Shiny:  shiny[id],
		})
	}
	sort.Slice(out.Pokedex, func(i, j int) bool { return out.Pokedex[i].ID < out.Pokedex[j].ID })

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		http.Error(w, "prénom manquant", http.StatusBadRequest)
		return
	}
	s.store.Rename(strings.TrimSpace(req.Name))
	s.adminDone(w)
}

func (s *Server) handleAdminReset(w http.ResponseWriter, r *http.Request) {
	s.store.Reset()
	s.adminDone(w)
}

func (s *Server) handleAdminEpisodeReset(w http.ResponseWriter, r *http.Request) {
	ep, ok := s.cur.Episode(r.PathValue("id"))
	if !ok {
		http.Error(w, "épisode inconnu", http.StatusNotFound)
		return
	}
	s.store.ResetEpisode(ep.ID)

	// The episode's catches leave with it — unless another still-completed
	// episode (or a cleared tower floor) justifies them. Its stars already
	// left the total in ResetEpisode; badges derive from completion and
	// revert on their own.
	st := s.store.Snapshot()
	keep := map[int]bool{}
	all := s.cur.AllEpisodes()
	for i := range all {
		other := &all[i]
		if other.ID != ep.ID && st.Episodes[other.ID].Completions > 0 {
			for _, id := range other.CatchablePokemon() {
				keep[id] = true
			}
		}
	}
	for i, id := range s.cur.TowerLadder {
		if st.TowerFloor >= 2*(i+1) {
			keep[id] = true
		}
	}
	for _, id := range ep.CatchablePokemon() {
		if !keep[id] {
			s.store.Uncatch(id)
		}
	}
	s.adminDone(w)
}

// handleAdminEpisodeComplete marks an episode as done without playing it — the
// skip-ahead tool. It awards no stars but does fill the Pokédex, exactly like a
// real completion, so the following routes stay coherent.
func (s *Server) handleAdminEpisodeComplete(w http.ResponseWriter, r *http.Request) {
	ep, ok := s.cur.Episode(r.PathValue("id"))
	if !ok {
		http.Error(w, "épisode inconnu", http.StatusNotFound)
		return
	}
	s.store.CompleteEpisode(ep.ID, 0, time.Now())
	for _, id := range ep.CatchablePokemon() {
		s.store.Catch(id)
	}
	s.adminDone(w)
}

func (s *Server) handleAdminPokedex(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "identifiant invalide", http.StatusBadRequest)
		return
	}
	if _, ok := s.cur.Pokemon[id]; !ok {
		http.Error(w, "pokémon inconnu", http.StatusNotFound)
		return
	}
	var req struct {
		Caught bool `json:"caught"`
		// Normal: keep it caught, in its normal form (a shiny given by mistake).
		Normal bool `json:"normal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "corps invalide", http.StatusBadRequest)
		return
	}
	switch {
	case req.Normal:
		s.store.Unshiny(id)
	case req.Caught:
		s.store.Catch(id)
	default:
		s.store.Uncatch(id)
	}
	s.adminDone(w)
}

// handleAdminSettings updates the global progression policy: how many stars an
// episode needs before the next one unlocks, or free play (all unlocked).
func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		// World: whose rules these are — "calcul", else reading's.
		World       string `json:"world"`
		MinStars    int    `json:"min_stars"`
		FreePlay    bool   `json:"free_play"`
		BattleLives int    `json:"battle_lives"`
		// The daily limit (README « La limite du jour »): left as is when
		// absent; then each world's lessons and objectives of the day.
		DailyLimit     *bool `json:"daily_limit"`
		DailyLessons   int   `json:"daily_lessons"`
		DailyMissions  int   `json:"daily_missions"`
		CalculLessons  int   `json:"calcul_lessons"`
		CalculMissions int   `json:"calcul_missions"`
		// The replay limit (README « Rejouer une leçon réussie »): left as is
		// when absent.
		ReplayLimit      *int   `json:"replay_limit"`
		ReplayPer        string `json:"replay_per"`
		DayClosesReplays *bool  `json:"day_closes_replays"`
	}
	err := json.NewDecoder(r.Body).Decode(&req)
	livesOK := req.BattleLives == -1 || (req.BattleLives >= 2 && req.BattleLives <= 5)
	if err != nil || req.MinStars < 0 || req.MinStars > progress.MaxStars || !livesOK {
		http.Error(w, "réglages invalides", http.StatusBadRequest)
		return
	}
	world := progress.WorldLecture
	if req.World == progress.WorldCalcul {
		world = progress.WorldCalcul
	}
	s.store.UpdateRules(world, req.MinStars, req.FreePlay, req.BattleLives)
	if req.DailyLimit != nil {
		s.store.SetDailyLimit(*req.DailyLimit)
		s.store.SetDailyGoals(progress.WorldLecture, req.DailyLessons, req.DailyMissions)
		s.store.SetDailyGoals(progress.WorldCalcul, req.CalculLessons, req.CalculMissions)
	}
	if req.ReplayLimit != nil {
		s.store.SetReplayLimit(*req.ReplayLimit, req.ReplayPer)
	}
	if req.DayClosesReplays != nil {
		s.store.SetDayClosesReplays(*req.DayClosesReplays)
	}
	s.adminDone(w)
}

// handleAdminRecordsReset wipes one mini-game record ({"game": "memory"}) or
// all of them ({"game": ""}).
func (s *Server) handleAdminRecordsReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Game string `json:"game"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "requête invalide", http.StatusBadRequest)
		return
	}
	s.store.ResetRecords(req.Game)
	s.adminDone(w)
}

// handleAdminEpisodeStars sets one episode's own star threshold — the stars it
// must have earned before the next episode unlocks. -1 goes back to the global
// policy.
func (s *Server) handleAdminEpisodeStars(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.cur.Episode(r.PathValue("id")); !ok {
		http.Error(w, "épisode inconnu", http.StatusNotFound)
		return
	}
	var req struct {
		MinStars int `json:"min_stars"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MinStars > progress.MaxStars {
		http.Error(w, "réglages invalides", http.StatusBadRequest)
		return
	}
	s.store.SetEpisodeStars(r.PathValue("id"), req.MinStars)
	s.adminDone(w)
}

// adminDone persists and replies with the fresh summary, so the page never has
// to guess at the post-action state.
func (s *Server) adminDone(w http.ResponseWriter) {
	if err := s.store.Save(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func lockFails(st progress.State) int {
	if st.Lock == nil {
		return 0
	}
	return st.Lock.Fails
}

type adminDayView struct {
	Day      string                   `json:"day"`
	PlayMin  int                      `json:"play_min"`
	Sessions int                      `json:"sessions"`
	Answers  int                      `json:"answers"`
	Right    int                      `json:"right"`
	AvgMS    int                      `json:"avg_ms"` // over timed right answers; 0 = none
	Timed    int                      `json:"timed"`  // those answers, to weigh AvgMS over days
	Kinds    map[string]adminKindView `json:"kinds"`
	// Worlds is the same day, one adventure at a time (lecture, calcul).
	Worlds map[string]adminWorldDay `json:"worlds"`
}

// adminWorldDay is adminDayView's numbers for one adventure.
type adminWorldDay struct {
	PlayMin  int `json:"play_min"`
	Sessions int `json:"sessions"`
	Answers  int `json:"answers"`
	Right    int `json:"right"`
	AvgMS    int `json:"avg_ms"`
	Timed    int `json:"timed"`
}

type adminKindView struct {
	Answers int    `json:"answers"`
	Right   int    `json:"right"`
	AvgMS   int    `json:"avg_ms"`
	Timed   int    `json:"timed"`
	World   string `json:"world"`
}

type adminSlowView struct {
	ID      string `json:"id"`
	World   string `json:"world"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	AvgMS   int    `json:"avg_ms"`
	Timed   int    `json:"timed"`
	Seen    int    `json:"seen"`
	Correct int    `json:"correct"`
}

// adminStats lays the day log out for the charts and picks the slowest items
// (at least two timed answers, so one distracted moment does not count).
func adminStats(st progress.State, now time.Time) ([]adminDayView, []adminSlowView) {
	days := make([]adminDayView, 0, progress.DaysKept)
	for i := progress.DaysKept - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		d := st.Days[day]
		v := adminDayView{Day: day, PlayMin: (d.PlayMS + 30000) / 60000, Sessions: d.Sessions, Kinds: map[string]adminKindView{}}
		calcul := adminWorldDay{PlayMin: (d.CalculMS + 30000) / 60000, Sessions: d.CalculSessions}
		// Reading is the rest, minute for minute, so the two add up to the day.
		lecture := adminWorldDay{PlayMin: v.PlayMin - calcul.PlayMin, Sessions: d.Sessions - d.CalculSessions}
		worldMS := map[string]int{}
		timed, ms := 0, 0
		for kind, k := range d.Kinds {
			v.Answers += k.N
			v.Right += k.Right
			timed += k.Timed
			ms += k.MS
			world := curriculum.WorldOfKind(kind)
			w := &lecture
			if world == progress.WorldCalcul {
				w = &calcul
			}
			w.Answers += k.N
			w.Right += k.Right
			w.Timed += k.Timed
			worldMS[world] += k.MS
			kv := adminKindView{Answers: k.N, Right: k.Right, Timed: k.Timed, World: world}
			if k.Timed > 0 {
				kv.AvgMS = k.MS / k.Timed
			}
			v.Kinds[kind] = kv
		}
		if timed > 0 {
			v.AvgMS, v.Timed = ms/timed, timed
		}
		if lecture.Timed > 0 {
			lecture.AvgMS = worldMS[progress.WorldLecture] / lecture.Timed
		}
		if calcul.Timed > 0 {
			calcul.AvgMS = worldMS[progress.WorldCalcul] / calcul.Timed
		}
		v.Worlds = map[string]adminWorldDay{progress.WorldLecture: lecture, progress.WorldCalcul: calcul}
		days = append(days, v)
	}
	var slow []adminSlowView
	for id, it := range st.Items {
		kind, text, ok := strings.Cut(id, ":")
		if !ok || it.Timed < 2 {
			continue
		}
		slow = append(slow, adminSlowView{ID: id, World: curriculum.WorldOfKind(kind), Kind: kind, Text: text, AvgMS: it.MS, Timed: it.Timed, Seen: it.Seen, Correct: it.Correct})
	}
	sort.Slice(slow, func(a, b int) bool { return slow[a].AvgMS > slow[b].AvgMS })
	// The twelve slowest of each world: one world's slow items must not hide
	// the other's.
	kept, n := slow[:0], map[string]int{}
	for _, it := range slow {
		if n[it.World] < 12 {
			n[it.World]++
			kept = append(kept, it)
		}
	}
	return days, kept
}
