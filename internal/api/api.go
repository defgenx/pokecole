// Package api exposes the HTTP surface consumed by the tablet.
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
	"github.com/adelvecchio/pokecole/internal/speech"
)

// Server wires the curriculum, the savegame and the static frontend together.
type Server struct {
	cur        *curriculum.Curriculum
	players    *progress.Registry
	store      *progress.Store // the save a request is served with (see play / adminPlay)
	web        http.Handler
	webDir     string
	base       string
	auth       *Auth  // nil: the parent side is closed (see auth.go)
	localAdmin string // -local-admin: this run's key; "" off (localadmin.go)
}

// New returns a Server serving the frontend from webDir, mounted at base
// ("/" standalone, or e.g. "/pokecole/" behind a reverse proxy).
// New serves a single player's save (tests, tools); NewPlayers serves many.
func New(cur *curriculum.Curriculum, store *progress.Store, webDir, base string) *Server {
	return NewPlayers(cur, progress.Single(store), webDir, base)
}

// NewPlayers serves every player of a registry, one save each.
func NewPlayers(cur *curriculum.Curriculum, players *progress.Registry, webDir, base string) *Server {
	return &Server{
		cur:     cur,
		players: players,
		web:     http.FileServer(http.Dir(webDir)),
		webDir:  webDir,
		base:    base,
	}
}

// handlePage serves an HTML page (or the manifest) with the __BASE__ placeholder
// replaced by the real mount path. This is the whole mechanism that lets the same
// build run at / locally and under /pokecole/ in production.
// parentPages maps each parent page's address to its file: the admin, and
// the voice studio under it.
// The studio is a page of the admin: /admin/studio serves the same page,
// opened on it (web/admin-studio.js).
var parentPages = map[string]string{"admin": "admin.html", "admin/studio": "admin.html"}

// oldParentPages are earlier addresses of the parent pages, now redirects.
var oldParentPages = map[string]string{"admin.html": "admin", "parent.html": "admin/studio", "studio": "admin/studio"}

// servePage serves one named page file, whatever the request path.
func (s *Server) servePage(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.page(w, r, file) }
}

// redirectTo sends an old address to its new one, inside the mount.
func (s *Server) redirectTo(route string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, s.base+route, http.StatusMovedPermanently)
	}
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Path
	if name == "/" {
		name = "/index.html"
	}
	s.page(w, r, filepath.Base(name))
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, file string) {
	name := file
	b, err := os.ReadFile(filepath.Join(s.webDir, file))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	body := strings.ReplaceAll(string(b), "__BASE__", s.base)

	ct := "text/html; charset=utf-8"
	if strings.HasSuffix(name, ".webmanifest") {
		ct = "application/manifest+json"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, body)
}

// Routes builds the mux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.play((*Server).handleState))
	mux.HandleFunc("GET /api/session/{id}", s.play((*Server).handleSession))
	mux.HandleFunc("POST /api/session/{id}/result", s.play((*Server).handleResult))

	// Mini-games: learned material to play with, and best scores to beat.
	mux.HandleFunc("GET /api/arcade", s.play((*Server).handleArcade))
	mux.HandleFunc("GET /api/calcul", s.play((*Server).handleCalcul))
	mux.HandleFunc("POST /api/records", s.play((*Server).handleRecord))
	mux.HandleFunc("POST /api/ticket", s.play((*Server).handleTicket))

	// The partner, the daily gift and the tall grass.
	mux.HandleFunc("POST /api/partner", s.play((*Server).handlePartner))
	mux.HandleFunc("POST /api/gift", s.play((*Server).handleGift))
	mux.HandleFunc("GET /api/wild", s.play((*Server).handleWild))
	mux.HandleFunc("GET /api/wild/calcul", s.play((*Server).handleWildCalcul))
	mux.HandleFunc("POST /api/wild/catch", s.play((*Server).handleWildCatch))
	mux.HandleFunc("POST /api/find", s.play((*Server).handleFind))
	mux.HandleFunc("GET /api/team", s.play((*Server).handleTeam))
	mux.HandleFunc("POST /api/team", s.play((*Server).handleTeamChoose))
	mux.HandleFunc("POST /api/feed", s.play((*Server).handleFeed))
	mux.HandleFunc("POST /api/evolve", s.play((*Server).handleEvolve))
	mux.HandleFunc("POST /api/told", s.play((*Server).handleTold))

	// Players: who plays on this device ("Qui joue ?").
	mux.HandleFunc("GET /api/players", s.handlePlayers)
	mux.HandleFunc("POST /api/players/select", s.handlePlayerSelect)
	mux.HandleFunc("POST /api/players", s.handlePlayerCreate)
	mux.HandleFunc("POST /api/name", s.play((*Server).handleName))
	mux.HandleFunc("GET /api/admin/players", s.guard(s.handleAdminPlayers))
	mux.HandleFunc("POST /api/admin/players", s.guard(s.handleAdminPlayerCreate))
	mux.HandleFunc("POST /api/admin/players/{id}/delete", s.guard(s.handleAdminPlayerDelete))
	mux.HandleFunc("POST /api/admin/lock", s.guard(s.adminPlay((*Server).handleAdminLock)))

	// Parent-side voice recording — behind the Google sign-in when it is on.
	// The studio calls the /api/admin/ spellings: a proxy that guarded the old
	// ones with its own password (deploy/delvecch.io.md) cannot ask for it again.
	mux.HandleFunc("GET /api/admin/texts", s.guard(s.handleTexts))
	mux.HandleFunc("PUT /api/admin/record/{key}", s.guard(s.handleRecordPut))
	mux.HandleFunc("DELETE /api/admin/record/{key}", s.guard(s.handleRecordDelete))
	mux.HandleFunc("GET /api/texts", s.guard(s.handleTexts))
	mux.HandleFunc("PUT /api/record/{key}", s.guard(s.handleRecordPut))
	mux.HandleFunc("DELETE /api/record/{key}", s.guard(s.handleRecordDelete))

	// Parent-side administration: inspect and repair the savegame.
	mux.HandleFunc("GET /api/admin/summary", s.guard(s.adminPlay((*Server).handleAdminSummary)))
	mux.HandleFunc("POST /api/admin/name", s.guard(s.adminPlay((*Server).handleAdminName)))
	mux.HandleFunc("POST /api/admin/reset", s.guard(s.adminPlay((*Server).handleAdminReset)))
	mux.HandleFunc("POST /api/admin/episodes/{id}/reset", s.guard(s.adminPlay((*Server).handleAdminEpisodeReset)))
	mux.HandleFunc("POST /api/admin/episodes/{id}/complete", s.guard(s.adminPlay((*Server).handleAdminEpisodeComplete)))
	mux.HandleFunc("POST /api/admin/pokedex/{id}", s.guard(s.adminPlay((*Server).handleAdminPokedex)))
	mux.HandleFunc("POST /api/admin/settings", s.guard(s.adminPlay((*Server).handleAdminSettings)))
	mux.HandleFunc("POST /api/admin/episodes/{id}/stars", s.guard(s.adminPlay((*Server).handleAdminEpisodeStars)))
	mux.HandleFunc("POST /api/admin/records/reset", s.guard(s.adminPlay((*Server).handleAdminRecordsReset)))
	mux.HandleFunc("POST /api/admin/give", s.guard(s.adminPlay((*Server).handleAdminGive)))
	mux.HandleFunc("POST /api/admin/grant", s.guard(s.adminPlay((*Server).handleAdminGrant)))
	mux.HandleFunc("POST /api/admin/events/{id}/today", s.guard(s.adminPlay((*Server).handleAdminEventToday)))
	mux.HandleFunc("GET /api/admin/fluency/words", s.guard(s.adminPlay((*Server).handleAdminFluencyWords)))
	mux.HandleFunc("POST /api/admin/fluency", s.guard(s.adminPlay((*Server).handleAdminFluency)))
	mux.HandleFunc("POST /api/admin/font", s.guard(s.adminPlay((*Server).handleAdminFont)))

	// Google sign-in for the parent pages.
	mux.HandleFunc("GET /auth/login", s.handleLogin)
	mux.HandleFunc("GET /auth/callback", s.handleCallback)
	mux.HandleFunc("GET /auth/logout", s.handleLogout)
	mux.HandleFunc("GET /auth/me", s.handleMe)

	// Must sit in front of the file server so a recording can shadow the
	// generated file behind the same URL.
	mux.HandleFunc("GET /audio/{file}", s.handleAudio)

	// These must sit in front of the file server so their <base href> gets rewritten.
	mux.HandleFunc("GET /{$}", s.handlePage)
	mux.HandleFunc("GET /index.html", s.handlePage)
	// The parent pages live at clean addresses, registered for every method
	// so a POST or PUT cannot slip past the guard to the file server. The old
	// .html addresses only redirect (bookmarks keep working).
	for route, file := range parentPages {
		mux.HandleFunc("/"+route, s.guard(getOnly(s.servePage(file))))
	}
	for old, route := range oldParentPages {
		mux.HandleFunc("/"+old, getOnly(s.redirectTo(route)))
	}
	// Recordings are served only through handleAudio, with an audio type.
	mux.HandleFunc("/audio/recorded/", http.NotFound)
	mux.HandleFunc("GET /manifest.webmanifest", s.handlePage)

	mux.Handle("/", noStore(static(s.web)))
	return logging(mux)
}

type episodeView struct {
	ID        string   `json:"id"`
	Route     int      `json:"route"`
	Title     string   `json:"title"`
	Region    string   `json:"region"`
	Unlocked  bool     `json:"unlocked"`
	Stars     int      `json:"stars"`
	Done      int      `json:"done"`
	Reward    int      `json:"reward_pokemon"`
	Sounds    []string `json:"sounds"`
	Legendary bool     `json:"legendary,omitempty"`
	Badge     string   `json:"badge,omitempty"`
	// Gate: the entry exam (event id) still to pass before this door opens.
	Gate string `json:"gate,omitempty"`
	// Replay: playing it now is a replay (replayNow), which the daily limit
	// leaves open (README « Rejouer une leçon réussie »). ReplayClosed:
	// replayed as often as the parent allows today.
	Replay       bool `json:"replay,omitempty"`
	ReplayClosed bool `json:"replay_closed,omitempty"`
	// Level: the school year of a calcul route (CP, CE1, CE2).
	Level string `json:"level,omitempty"`
}

type badgeView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Done bool   `json:"done"`
}

type pokemonView struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	Syllables []string   `json:"syllables"`
	SylAudio  []string   `json:"syllable_audio"`
	Types     []string   `json:"types"`
	Dex       string     `json:"dex"`
	DexAudio  string     `json:"dex_audio"`
	NameAudio string     `json:"name_audio"`
	Sprite    string     `json:"sprite"`
	Art       string     `json:"art"`
	Caught    bool       `json:"caught"`
	Shiny     bool       `json:"shiny,omitempty"`
	Where     *voiceLine `json:"where,omitempty"` // where an uncaught one waits
}

type stateView struct {
	Name   string `json:"name"`
	Stars  int    `json:"stars"`
	Streak int    `json:"streak"`
	NextID string `json:"next_episode"`
	// ReplayPer: what the replay limit counts (progress.ReplayPerDay or
	// ReplayPerLesson), for the line the child hears.
	ReplayPer string `json:"replay_per,omitempty"`
	AllDone   bool   `json:"all_done"`
	Tower     bool   `json:"tower"` // Tour de Combat unlocked (≥1 episode done)
	// MathTower: the calcul world's Tower and trainers are open (its first
	// route done).
	MathTower  bool           `json:"math_tower"`
	TowerFloor int            `json:"tower_floor"`
	Records    map[string]int `json:"records"`
	Episodes   []episodeView  `json:"episodes"`
	// Maths is the calcul adventure, a course of its own with its own next
	// stop (README « Le monde du calcul »).
	Maths     []episodeView     `json:"maths"`
	MathsNext string            `json:"maths_next"`
	Pokedex   []pokemonView     `json:"pokedex"`
	Badges    []badgeView       `json:"badges"`
	UI        map[string]string `json:"ui"`

	Partner  *partnerView  `json:"partner"`
	Starters []starterView `json:"starters,omitempty"` // only while none is chosen
	Prompt   voiceLine     `json:"starter_prompt"`
	Balls    int           `json:"balls"`
	Gift     bool          `json:"gift"` // today's gift is waiting
	Wild     wildCount     `json:"wild"`
	// WildCalcul counts the calcul world's grass: Available is 0 until its
	// first route is done, Caught counts only among the available.
	WildCalcul wildCount `json:"wild_calcul"`

	Trainer trainerView            `json:"trainer"`
	Players int                    `json:"players"` // how many players share the game
	Named   bool                   `json:"named"`   // false: still the default "Dresseur", ask the name
	TeamN   int                    `json:"team_size"`
	Bag     map[string]int         `json:"bag"`
	Found   []string               `json:"found"`  // hidden objects picked today
	Beaten  []string               `json:"beaten"` // trainers beaten today
	Hungry  bool                   `json:"hungry"` // the partner wants its berry
	Quests  map[string][]questView `json:"quests"` // each world's missions of the day
	// Event is today's surprise exam on the map; Games the open mini-games.
	Event *eventView `json:"event,omitempty"`
	Games []string   `json:"games"`
	Rod   bool       `json:"rod"` // he can fish (README « La pêche »)
	// RodLent: the rod is the parent's early unlock, not earned yet. Gifts:
	// the early unlocks the map still has to announce.
	RodLent bool       `json:"rod_lent,omitempty"`
	Gifts   []giftView `json:"gifts"`
	// Daily: each world's day when the parent turned the limit on.
	Daily *dailyView `json:"daily,omitempty"`
	Font  string     `json:"font,omitempty"` // reading font (admin setting)
	// Exams lists every surprise exam and where he stands (menu « Examens »).
	Exams []examCard `json:"exams"`
	// TowerNext: the Pokémon the next paying Tower floor awards (map's 🗼).
	TowerNext *towerNext `json:"tower_next,omitempty"`
	// TrainerMons: today's Pokémon of each map trainer, "region:n" → id.
	TrainerMons map[string]trainerMon `json:"trainer_mons"`
}

type towerNext struct {
	Pokemon int `json:"pokemon"`
	Floor   int `json:"floor"`
}

type trainerMon struct {
	Pokemon   int    `json:"pokemon"`
	Name      string `json:"name"`
	NameAudio string `json:"name_audio"`
}

type wildCount struct {
	Caught    int `json:"caught"`
	Shiny     int `json:"shiny"`
	Available int `json:"available"`
	Total     int `json:"total"`
}

func (s *Server) state() stateView {
	// A Pokémon moved from the arcade roster into the course (the Tower
	// ladder) may already be in his wild Pokédex, reached by evolution: it
	// counts as caught in the course Pokédex too.
	for _, id := range s.store.Snapshot().Wild {
		if _, inCourse := s.cur.Pokemon[id]; inCourse {
			s.store.Catch(id)
		}
	}
	s.store.GrantTickets()
	// A save from before the reading games were spaced out keeps the ones it
	// had open (README « Mini-jeux »): granted once, and not announced.
	if snap := s.store.Snapshot(); !snap.GamesKept {
		for _, g := range s.cur.KeptGames(snap) {
			s.store.Grant(curriculum.GrantGame+g, true)
			s.store.Tell(curriculum.GrantGame + g)
		}
		s.store.KeepGames()
	}
	st := s.store.Snapshot()

	out := stateView{
		Name: st.Name, Stars: st.Stars, Streak: st.Streak,
		TowerFloor: st.TowerFloor, Records: st.Records, UI: curriculum.UIAudio(),
		Partner: s.partnerView(st), Balls: st.Balls,
		Prompt: s.line(curriculum.StarterPrompt, curriculum.StarterPrompt),
		Gift:   st.Partner != nil && st.GiftDay != time.Now().Format("2006-01-02"),
	}
	if st.Partner == nil {
		out.Starters = s.starters()
	}
	out.Quests = map[string][]questView{}
	for _, w := range []string{progress.WorldLecture, progress.WorldCalcul} {
		out.Quests[w] = s.questViews(w)
	}
	out.Event = s.eventToday(st)
	out.Font = st.Settings.Font
	out.Exams = s.examCards(st)
	if id, f := s.cur.TowerNext(st.TowerFloor); id != 0 {
		out.TowerNext = &towerNext{Pokemon: id, Floor: f}
	}
	out.TrainerMons = map[string]trainerMon{}
	regions := make([]int, 0, s.regionCount()+s.mathRegionCount())
	for r := 0; r < s.regionCount(); r++ {
		regions = append(regions, r)
	}
	for r := 0; r < s.mathRegionCount(); r++ {
		regions = append(regions, curriculum.MathRegionBase+r)
	}
	for _, r := range regions {
		for n := 0; n < 2; n++ {
			p := s.cur.TrainerPokemon(r, n, time.Now())
			out.TrainerMons[fmt.Sprintf("%d:%d", r, n)] = trainerMon{Pokemon: p.ID, Name: p.Name, NameAudio: speech.URL(p.Spoken(), speech.StyleWord)}
		}
	}
	out.MathTower = s.cur.MathOpen(st)
	out.ReplayPer = st.Settings.ReplayPer
	out.Rod = s.cur.HasRod(st)
	out.RodLent = s.cur.RodLent(st)
	out.Gifts = s.gifts(st)
	if st.Settings.DailyLimit {
		now := time.Now()
		out.Daily = &dailyView{Over: st.DayOver(now), Worlds: map[string]dailyWorld{}}
		for _, w := range []string{progress.WorldLecture, progress.WorldCalcul} {
			out.Daily.Worlds[w] = dailyWorld{Goal: st.Settings.DailyGoalIn(w), Done: st.LessonsDoneIn(w, now),
				LessonsOver: st.LessonsOverIn(w, now), Over: st.DayOverIn(w, now)}
		}
	}
	out.Games = s.cur.GamesOpen(st)
	if out.Games == nil {
		out.Games = []string{}
	}
	today := s.store.Snapshot().Today
	out.Bag, out.Found, out.Beaten = st.Bag, today.Found, today.Beaten
	if out.Bag == nil {
		out.Bag = map[string]int{}
	}
	out.Hungry = st.Partner != nil && !today.Fed
	out.Trainer = trainerOf(st)
	out.Players = len(s.players.List())
	out.Named = st.Name != progress.DefaultName
	out.TeamN = len(s.team(st))
	for _, v := range s.wildViews(st, progress.WorldCalcul) {
		out.WildCalcul.Total++
		if v.Available {
			out.WildCalcul.Available++
			if v.Caught {
				out.WildCalcul.Caught++
			}
		}
	}
	for _, v := range s.wildViews(st, progress.WorldLecture) {
		out.Wild.Total++
		if v.Available {
			out.Wild.Available++
		}
		if v.Caught {
			out.Wild.Caught++
		}
		if v.Shiny {
			out.Wild.Shiny++
		}
	}
	unlocked := true
	for _, ep := range s.cur.Episodes {
		stat := st.Episodes[ep.ID]
		// An entry exam closes the door; the door stays the next stop, and
		// JOUER on it starts the exam (handleSession).
		if s.cur.Gated(ep, st) && !st.Settings.FreePlay {
			if unlocked && out.NextID == "" {
				out.NextID = ep.ID
			}
			out.Episodes = append(out.Episodes, episodeView{ID: ep.ID, Route: ep.Route, Title: ep.Title, Region: ep.Region,
				Reward: ep.RewardPokemon, Sounds: ep.NewGraphemes, Legendary: ep.Legendary, Gate: ep.RequiresExam})
			unlocked = false
			continue
		}
		// Reached: done, or a later one done. An episode inserted in the course
		// (a new Faille) becomes the next stop without closing what he has
		// already played beyond it.
		reached := s.cur.ReachedEpisode(ep.ID, st)
		v := episodeView{
			ID:        ep.ID,
			Route:     ep.Route,
			Title:     ep.Title,
			Region:    ep.Region,
			Unlocked:  unlocked || reached || st.Settings.FreePlay,
			Stars:     stat.BestStars,
			Done:      stat.Completions,
			Reward:    ep.RewardPokemon,
			Sounds:    ep.NewGraphemes,
			Legendary: ep.Legendary,
		}
		if ep.Badge != nil {
			v.Badge = ep.Badge.ID
			out.Badges = append(out.Badges, badgeView{
				ID:   ep.Badge.ID,
				Name: ep.Badge.Name,
				Done: stat.Completions > 0,
			})
		}
		v.Replay = s.replayNow(st, &ep, time.Now())
		v.ReplayClosed = v.Replay && st.ReplayLimitReached(ep.ID, time.Now())
		out.Episodes = append(out.Episodes, v)
		if stat.Completions > 0 || st.Settings.FreePlay {
			out.Tower = true
		}
		if unlocked && out.NextID == "" && stat.Completions == 0 {
			out.NextID = ep.ID
		}
		// The parent decides what "done enough to move on" means: completed
		// is the default, a star threshold (global, or set per episode) makes
		// replays part of the course.
		unlocked = (unlocked || reached) && stat.Completions > 0 && stat.BestStars >= st.Settings.MinStarsFor(ep.ID)
	}
	if out.NextID == "" && len(s.cur.Episodes) > 0 {
		// Everything done: replay the least recently played episode, so the
		// long tail of replays rotates through the whole course instead of
		// hammering the finale.
		out.AllDone = true
		oldest := s.cur.Episodes[0].ID
		oldestAt := st.Episodes[oldest].LastPlayed
		for _, ep := range s.cur.Episodes[1:] {
			if at := st.Episodes[ep.ID].LastPlayed; at.Before(oldestAt) {
				oldest, oldestAt = ep.ID, at
			}
		}
		out.NextID = oldest
	}

	s.mathsState(st, &out)

	caught := map[int]bool{}
	for _, id := range st.Pokedex {
		caught[id] = true
	}
	shiny := map[int]bool{}
	for _, id := range st.Shiny {
		shiny[id] = true
	}
	ids := make([]int, 0, len(s.cur.Pokemon))
	for id := range s.cur.Pokemon {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		p := s.cur.Pokemon[id]
		out.Pokedex = append(out.Pokedex, pokemonView{
			ID:        p.ID,
			Name:      p.Name,
			Syllables: p.Syllables,
			SylAudio:  curriculum.SyllableAudio(p.Syllables),
			Types:     p.Types,
			Dex:       p.Dex,
			DexAudio:  speech.URL(p.Dex, speech.StyleNormal),
			// Spoken(), not Name: the audio file was generated from the phonetic
			// respelling ("Pikatchou"), and the plain-name URL does not exist.
			NameAudio: speech.URL(p.Spoken(), speech.StyleWord),
			Sprite:    fmt.Sprintf("sprites/art/%d.png", p.ID),
			Art:       fmt.Sprintf("sprites/art/%d.png", p.ID),
			Caught:    caught[p.ID],
			Shiny:     shiny[p.ID],
		})
		if !caught[p.ID] {
			w := s.whereLine(p.ID)
			out.Pokedex[len(out.Pokedex)-1].Where = &w
		}
	}
	return out
}

// mathsState fills the calcul adventure: each route opens when the one
// before it is done well enough, exactly as in the reading course.
func (s *Server) mathsState(st progress.State, out *stateView) {
	out.Maths = []episodeView{}
	rules := st.Settings.Rules(progress.WorldCalcul)
	unlocked := true
	for _, ep := range s.cur.Maths {
		stat := st.Episodes[ep.ID]
		v := episodeView{
			ID: ep.ID, Route: ep.Route, Title: ep.Title, Region: ep.Region, Level: ep.Level,
			Unlocked: unlocked || stat.Completions > 0 || rules.FreePlay,
			Stars:    stat.BestStars, Done: stat.Completions,
			Reward: ep.RewardPokemon, Legendary: ep.Legendary,
		}
		if ep.Badge != nil {
			v.Badge = ep.Badge.ID
			out.Badges = append(out.Badges, badgeView{ID: ep.Badge.ID, Name: ep.Badge.Name, Done: stat.Completions > 0})
		}
		v.Replay = s.replayNow(st, &ep, time.Now())
		v.ReplayClosed = v.Replay && st.ReplayLimitReached(ep.ID, time.Now())
		out.Maths = append(out.Maths, v)
		if unlocked && out.MathsNext == "" && stat.Completions == 0 {
			out.MathsNext = ep.ID
		}
		unlocked = unlocked && stat.Completions > 0 && stat.BestStars >= st.Settings.MinStarsIn(progress.WorldCalcul, ep.ID)
	}
	if out.MathsNext == "" && len(s.cur.Maths) > 0 {
		// Everything done: the least recently played route comes back.
		oldest := s.cur.Maths[0]
		for _, ep := range s.cur.Maths[1:] {
			if st.Episodes[ep.ID].LastPlayed.Before(st.Episodes[oldest.ID].LastPlayed) {
				oldest = ep
			}
		}
		out.MathsNext = oldest.ID
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.state())
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "next" {
		id = s.state().NextID
	}
	// A replay is no lesson of the day: the daily limit leaves it open.
	ep, isEp := s.cur.Episode(id)
	replay := isEp && s.replayNow(s.store.Snapshot(), ep, time.Now())
	if !replay && s.dayOver(w, s.sessionWorld(id)) {
		return
	}
	if region, n, ok := curriculum.ParseTrainer(id); ok {
		build := s.cur.BuildTrainer
		if region >= curriculum.MathRegionBase {
			build = s.cur.BuildMathTrainer
		}
		sess, built := build(s.store.Snapshot(), region, n, time.Now())
		if !built {
			http.Error(w, "les Dresseurs attendent ta première route terminée", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, s.speedy(sess))
		return
	}
	if evID, ok := isExam(id); ok {
		if s.lessonsOver(w, progress.WorldLecture) {
			return
		}
		ev, known := s.cur.Event(evID)
		if !known {
			http.Error(w, "examen inconnu", http.StatusNotFound)
			return
		}
		sess, built := s.cur.BuildExam(ev, s.store.Snapshot(), time.Now())
		if !built {
			http.Error(w, "l'examen attend ta première route terminée", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, s.speedy(sess))
		return
	}
	if id == curriculum.TowerID || id == curriculum.MathTowerID {
		st := s.store.Snapshot()
		build := s.cur.BuildTower
		if id == curriculum.MathTowerID {
			build = s.cur.BuildMathTower
		}
		// Always the first uncleared floor: no skipping ahead, no need to choose.
		sess, ok := build(st, st.TowerFloor+1, time.Now())
		if !ok {
			http.Error(w, "la Tour ouvre après le premier épisode terminé", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, s.speedy(sess))
		return
	}
	if !isEp {
		http.Error(w, "épisode inconnu", http.StatusNotFound)
		return
	}
	if !replay && s.lessonsOver(w, ep.World()) {
		return
	}
	if replay && s.store.Snapshot().ReplayLimitReached(ep.ID, time.Now()) {
		http.Error(w, "assez rejoué aujourd'hui : essaie une nouvelle route", http.StatusForbidden)
		return
	}
	// A closed door plays its entry exam.
	if st := s.store.Snapshot(); s.cur.Gated(*ep, st) && !st.Settings.FreePlay {
		ev, _ := s.cur.Event(ep.RequiresExam)
		if sess, built := s.cur.BuildExam(ev, st, time.Now()); built {
			writeJSON(w, http.StatusOK, s.speedy(sess))
			return
		}
	}
	if ep.Subject == curriculum.SubjectMaths {
		writeJSON(w, http.StatusOK, s.speedy(s.cur.BuildMathSession(ep, s.store.Snapshot(), time.Now())))
		return
	}
	sess := s.cur.BuildSession(ep, s.store.Snapshot(), time.Now())
	writeJSON(w, http.StatusOK, s.speedy(sess))
}

type resultRequest struct {
	Items []struct {
		ID      string `json:"id"`
		Correct bool   `json:"correct"`
		MS      int    `json:"ms,omitempty"` // answer time, drill items only
	} `json:"items"`
	Stars     int  `json:"stars"`
	Completed bool `json:"completed"`
	// Shiny reports that the session's reward was rolled shiny (the roll lives
	// in the session payload; a family app can trust its own client).
	Shiny bool `json:"shiny"`
	// Tower results: the floor attempted, the rounds played and the points
	// scored. The pass threshold is recomputed server-side from the rounds.
	Floor  int `json:"floor"`
	Rounds int `json:"rounds"`
	Points int `json:"points"`
	// Fight facts for the day's missions: the Téracristal was used, every
	// word was built without a wrong tap.
	Tera     bool `json:"tera"`
	Flawless bool `json:"flawless"`
	// ElapsedMS is how long the session lasted, for the statistics.
	ElapsedMS int `json:"elapsed_ms"`
}

type resultResponse struct {
	// NewCatches lists every Pokémon this completion added to the Pokédex: the
	// reward, the boss and everything read in the episode — reading a name is
	// catching it, which is what makes the Pokédex completable.
	NewCatches []int `json:"new_catches"`
	// Tower verdict: whether the floor was cleared, and the recomputed target.
	TowerPassed bool `json:"tower_passed"`
	TowerNeed   int  `json:"tower_need"`
	NewShiny    int  `json:"new_shiny,omitempty"` // a guardian floor's shiny legendary
	// What the session paid: Poké Balls, game tickets, the partner's experience.
	Balls        int           `json:"balls_won"`
	Tickets      int           `json:"tickets_won,omitempty"`
	PartnerEvent *partnerEvent `json:"partner_event"`
	TrainerWon   bool          `json:"trainer_won,omitempty"`
	QuestsDone   []questView   `json:"quests_done"`
	TrainerEvent *trainerEvent `json:"trainer_event,omitempty"`
	Milestone    *voiceLine    `json:"milestone,omitempty"`
	Exam         *examResult   `json:"exam,omitempty"`
	// NewGames lists the mini-games this result opened.
	NewGames []string `json:"new_games"`
	// RodWon: this route earned the fishing rod. RodKept: he was already
	// fishing with it, lent by the parent — it is his for good now.
	RodWon  bool      `json:"rod_won,omitempty"`
	RodKept bool      `json:"rod_kept,omitempty"`
	State   stateView `json:"state"`
}

func (s *Server) handleResult(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// The tower is practice, not progression: answers feed the spaced review
	// boxes and nothing else — no completion, no stars, no catch.
	isTower := id == curriculum.TowerID || id == curriculum.MathTowerID
	tRegion, tN, isTrainer := curriculum.ParseTrainer(id)
	examID, isExamID := isExam(id)
	var ep *curriculum.Episode
	if !isTower && !isTrainer && !isExamID {
		var ok bool
		ep, ok = s.cur.Episode(id)
		if !ok {
			http.Error(w, "épisode inconnu", http.StatusNotFound)
			return
		}
	}

	var req resultRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "corps invalide", http.StatusBadRequest)
		return
	}

	now := time.Now()
	times := map[string][]int{}
	for _, it := range req.Items {
		if it.ID != "" {
			s.store.Answer(it.ID, it.Correct, now)
			s.store.LogAnswer(it.ID, it.Correct, it.MS, now)
		}
		if kind, _, ok := strings.Cut(it.ID, ":"); ok && it.MS > 0 && it.Correct {
			times[kind] = append(times[kind], it.MS)
		}
	}
	s.store.AddTimes(times)
	world := s.sessionWorld(id)
	// The time at the Tower and against trainers counts for reading
	// (README « Deux mondes, deux réglages »).
	logWorld := progress.WorldLecture
	if ep != nil {
		logWorld = ep.World()
	}
	s.store.LogSession(req.ElapsedMS, logWorld, now)
	replay := ep != nil && s.replayNow(s.store.Snapshot(), ep, now)

	right := 0
	for _, it := range req.Items {
		if it.Correct {
			right++
		}
	}

	words := 0
	for _, it := range req.Items {
		if it.Correct && strings.HasPrefix(it.ID, "mot:") {
			words++
		}
	}

	res := resultResponse{NewCatches: []int{}, NewGames: []string{}}
	gamesBefore := s.cur.GamesOpen(s.store.Snapshot())
	rodBefore, rodLent := s.cur.RodEarned(s.store.Snapshot()), s.cur.RodLent(s.store.Snapshot())
	if isExamID {
		if !s.gradeExam(examID, req, &res, now) {
			http.Error(w, "examen inconnu", http.StatusNotFound)
			return
		}
		res.PartnerEvent = s.award(min(maxSessionXP, right+sessionBonusXP))
	} else if isTrainer {
		// A won battle comes back completed; a lost one does not.
		if req.Completed && s.store.Beat(fmt.Sprintf("%d:%d", tRegion, tN), now, s.questsFor) {
			res.TrainerWon = true
			res.Balls = trainerBalls
			res.PartnerEvent = s.award(trainerXP + right)
			res.QuestsDone = append(res.QuestsDone, s.progress(world, "trainer", 1)...)
		}
	} else if isTower {
		// Clearing a floor means at least half the words were built without a
		// single wrong tap; only the very next floor can be cleared.
		res.TowerNeed = curriculum.TowerNeed(req.Rounds)
		st0 := s.store.Snapshot()
		if req.Rounds > 0 && req.Points >= res.TowerNeed && req.Floor == s.store.Snapshot().TowerFloor+1 {
			res.TowerPassed = true
			res.QuestsDone = append(res.QuestsDone, s.progress(world, "tower", 1)...)
			s.store.ClearFloor(req.Floor)
			if id := s.cur.TowerRewardFor(req.Floor); id != 0 && s.store.Catch(id) {
				res.NewCatches = append(res.NewCatches, id)
			}
			// A beaten guardian he already has joins in its shiny form.
			if guard, ok := s.cur.TowerOpponent(req.Floor, st0); ok && req.Floor%curriculum.GuardianEvery == 0 {
				if contains(st0.Pokedex, guard.ID) && !contains(st0.Shiny, guard.ID) {
					s.store.MarkShiny(guard.ID)
					res.NewShiny = guard.ID
				}
			}
			res.Balls = towerBalls
			res.Tickets = s.payTicket()
		}
		res.PartnerEvent = s.award(min(maxSessionXP, right+req.Points))
	} else if req.Completed {
		stars := max(0, min(progress.MaxStars, req.Stars))
		// Balls and XP keep their 3-star amounts: 5★ pays what 3★ paid.
		paid := (stars*3 + 2) / progress.MaxStars
		s.store.CompleteEpisode(ep.ID, stars, now)
		for _, id := range ep.CatchablePokemon() {
			if s.store.Catch(id) {
				res.NewCatches = append(res.NewCatches, id)
			}
		}
		if req.Shiny && ep.RewardPokemon != 0 {
			s.store.MarkShiny(ep.RewardPokemon)
		}
		res.Balls = episodeBalls + paid
		res.Tickets = s.payTicket()
		res.PartnerEvent = s.award(min(maxSessionXP, right+sessionBonusXP+starXP*paid))
	}
	if res.Balls > 0 {
		s.store.AddBalls(res.Balls)
	}
	// A replay counts for nothing of the day: no lesson, no mission — only
	// the replay limit (README « Rejouer une leçon réussie »).
	if replay {
		if req.Completed {
			s.store.AddReplay(ep.ID, now, s.questsFor)
		}
	} else {
		res.QuestsDone = append(res.QuestsDone, s.dayMissions(world, req, res, ep != nil, isExamID, words, now)...)
	}
	tev, m := s.settle()
	res.TrainerEvent, res.Milestone = tev, milestoneLine(s, m)
	if err := s.store.Save(); err != nil {
		log.Printf("sauvegarde: %v", err)
	}

	res.State = s.state()
	res.RodWon = !rodBefore && s.cur.RodEarned(s.store.Snapshot())
	res.RodKept = res.RodWon && rodLent
	open := map[string]bool{}
	for _, g := range gamesBefore {
		open[g] = true
	}
	for _, g := range res.State.Games {
		if !open[g] {
			res.NewGames = append(res.NewGames, g)
		}
	}
	writeJSON(w, http.StatusOK, res)
}

// toPass reports that a world still has a lesson he has not passed: until
// then a replay is not a lesson of the day.
// dayMissions counts a session (not a replay) towards its world's day: the
// lesson, then the missions it completes.
func (s *Server) dayMissions(world string, req resultRequest, res resultResponse, isEp, isExam bool, words int, now time.Time) []questView {
	done := s.progress(world, "words", words)
	if req.Completed && (isEp || isExam) {
		s.store.AddLesson(world, now, s.questsFor)
		done = append(done, s.progress(world, lessonQuest, 1)...)
	}
	if req.Tera {
		done = append(done, s.progress(world, "tera", 1)...)
	}
	if req.Flawless && (req.Completed || res.TowerPassed) {
		done = append(done, s.progress(world, "flawless", 1)...)
	}
	if req.Completed && isEp && req.Stars >= progress.MaxStars {
		done = append(done, s.progress(world, "stars5", 1)...)
	}
	if req.Completed && isEp {
		done = append(done, s.progress(world, "route", 1)...)
	}
	return done
}

// replayNow: playing this route now is a replay — no lesson, no mission,
// only the replay limit. Once its world's lessons of the day are done, any
// route already finished is one (unless the parent closes replays with the
// day); before, a passed lesson (isReplay).
func (s *Server) replayNow(st progress.State, ep *curriculum.Episode, now time.Time) bool {
	if st.LessonsOverIn(ep.World(), now) {
		return !st.Settings.DayClosesReplays && st.Episodes[ep.ID].Completions > 0
	}
	return s.isReplay(st, ep)
}

// isReplay: a lesson he had already passed is a replay, no lesson of the
// day — unless nothing is left to pass in its world.
func (s *Server) isReplay(st progress.State, ep *curriculum.Episode) bool {
	return st.Passed(ep.World(), ep.ID) && s.toPass(st, ep.World())
}

func (s *Server) toPass(st progress.State, world string) bool {
	eps := s.cur.Episodes
	if world == progress.WorldCalcul {
		eps = s.cur.Maths
	}
	for _, ep := range eps {
		if !st.Passed(world, ep.ID) {
			return true
		}
	}
	return false
}

// mathRegionCount counts the calcul world's regions the same way.
func (s *Server) mathRegionCount() int {
	n, last := 0, ""
	for i, ep := range s.cur.Maths {
		if i == 0 || ep.Region != last {
			n++
		}
		last = ep.Region
	}
	return n
}

// regionCount counts the map's regions as the client does (web/overworld.js
// regions()): runs of consecutive episodes sharing a region.
func (s *Server) regionCount() int {
	n, last := 0, ""
	for i, ep := range s.cur.Episodes {
		if i == 0 || ep.Region != last {
			n++
		}
		last = ep.Region
	}
	return n
}

// speedMinAnswers: below this many timed answers, his usual speed is unknown
// and the client keeps its fixed limits.
const speedMinAnswers = 10

// speedy adds his usual answer times to a session.
func (s *Server) speedy(sess curriculum.Session) curriculum.Session {
	for kind, v := range s.store.Snapshot().Speed {
		if v.N >= speedMinAnswers {
			if sess.Speed == nil {
				sess.Speed = map[string]int{}
			}
			sess.Speed[kind] = v.MS
		}
	}
	return sess
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encodage json: %v", err)
	}
}

// noStore keeps the tablet from caching index.html/app.js while we iterate
// nightly. Audio and sprites are content-addressed or stable, so we let those
// through with a long cache.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case hasPrefix(r.URL.Path, "/audio/"), hasPrefix(r.URL.Path, "/sprites/"):
			w.Header().Set("Cache-Control", "public, max-age=604800")
		default:
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }

func getOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "méthode non permise", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

// static is the file server behind the app's own routes: GET and HEAD only,
// never the parent pages under another spelling (a case-insensitive disk
// would serve /ADMIN.HTML), and never a type guessed from the content.
func static(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "méthode non permise", http.StatusMethodNotAllowed)
			return
		}
		switch strings.ToLower(path.Base(r.URL.Path)) {
		case "admin.html", "parent.html":
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(strings.ToLower(r.URL.Path), "/audio/recorded/") {
			http.NotFound(w, r)
			return
		}
		// No directory listings (the page itself is served by GET /{$}).
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never let a browser guess a type from the bytes (an HTML page
		// uploaded as a "recording" would run as one).
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// No page of this app is meant to be framed by another site.
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		start := time.Now()
		next.ServeHTTP(w, r)
		if hasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func contains(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// sessionWorld is the world a session id plays in: a calcul route, the
// calcul Tower or a calcul trainer; everything else is reading's.
func (s *Server) sessionWorld(id string) string {
	if region, _, ok := curriculum.ParseTrainer(id); ok {
		return regionWorld(region)
	}
	if id == curriculum.MathTowerID {
		return progress.WorldCalcul
	}
	if ep, ok := s.cur.Episode(id); ok {
		return ep.World()
	}
	return progress.WorldLecture
}

// dailyView is the day under the daily limit, each world on its own; Over
// once both worlds' days are.
type dailyView struct {
	Worlds map[string]dailyWorld `json:"worlds"`
	Over   bool                  `json:"over"`
}

// dailyWorld is one world's day: Done of Goal lessons; LessonsOver once they
// are done (no more of its routes or exams), Over once its every mission is
// done too (nothing more in that world).
type dailyWorld struct {
	Goal        int  `json:"goal"`
	Done        int  `json:"done"`
	LessonsOver bool `json:"lessons_over"`
	Over        bool `json:"over"`
}

// dayOver refuses with 403 once every mission of a world's day is done under
// the daily limit (README « La limite du jour »); the client says the same.
func (s *Server) dayOver(w http.ResponseWriter, world string) bool {
	if !s.store.Snapshot().DayOverIn(world, time.Now()) {
		return false
	}
	http.Error(w, "les missions du jour sont faites : à demain", http.StatusForbidden)
	return true
}

// lessonsOver refuses a route or an exam once today's lessons of its world
// are done.
func (s *Server) lessonsOver(w http.ResponseWriter, world string) bool {
	if !s.store.Snapshot().LessonsOverIn(world, time.Now()) {
		return false
	}
	http.Error(w, "les leçons du jour sont faites : termine tes missions", http.StatusForbidden)
	return true
}
