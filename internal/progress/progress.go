// Package progress stores what the child has learned. One JSON file, atomically
// rewritten: a single reader on the home network does not need a database, and a
// file you can open and read yourself is worth a lot when you are debugging why
// your son is being served the same syllable four times.
package progress

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Box intervals for the spaced review. Box 0 is "seen and wrong", box 4 is
// "solid, come back in a week".
var boxDelay = []time.Duration{
	0,
	10 * time.Minute,
	24 * time.Hour,
	3 * 24 * time.Hour,
	7 * 24 * time.Hour,
}

// Item is the mastery record for one reviewable thing: a grapheme sound, a
// syllable or a word. IDs look like "son:ou", "syl:ma", "mot:tomate".
type Item struct {
	Box      int       `json:"box"`
	Seen     int       `json:"seen"`
	Correct  int       `json:"correct"`
	LastSeen time.Time `json:"last_seen"`
	// MS is his usual time on this item (a moving average over Timed right
	// answers): the admin's slowest words. README « Statistiques ».
	MS    int `json:"ms,omitempty"`
	Timed int `json:"timed,omitempty"`
}

// Due reports whether the item should come back in this session.
func (it Item) Due(now time.Time) bool {
	box := min(it.Box, len(boxDelay)-1)
	return now.Sub(it.LastSeen) >= boxDelay[box]
}

// EpisodeStat tracks how an episode went.
type EpisodeStat struct {
	Completions int       `json:"completions"`
	BestStars   int       `json:"best_stars"`
	LastPlayed  time.Time `json:"last_played"`
}

// Settings is the parent-tunable progression policy, edited from the admin
// page. Zero values are the defaults: completing an episode unlocks the next,
// nothing is force-unlocked.
type Settings struct {
	// MinStars an episode must have earned before the next one unlocks (0–MaxStars).
	MinStars int `json:"min_stars"`
	// FreePlay unlocks every episode regardless of completion.
	FreePlay bool `json:"free_play"`
	// EpisodeStars overrides MinStars for specific episodes: the stars THAT
	// episode must have earned before the following one unlocks.
	EpisodeStars map[string]int `json:"episode_stars,omitempty"`
	// BattleLives is how many wrong taps a battle forgives before it is lost
	// and the episode restarts: -1 = unlimited, otherwise 2–5. The zero value
	// means "never configured" and is migrated to the default at Open().
	BattleLives int `json:"battle_lives,omitempty"`
	// Font is the reading font: "" (the game's), "andika" (print for early
	// readers) or "cursive" (French school cursive).
	Font string `json:"font,omitempty"`
	// DailyLimit gives each world its own objectives of the day: DailyMissions
	// objectives (1–7, the lessons included), DailyLessons of them lessons
	// (1–5) — reading's; calcul's are CalculMissions and CalculLessons. 0 =
	// the default. README « La limite du jour ».
	DailyLimit    bool `json:"daily_limit,omitempty"`
	DailyLessons  int  `json:"daily_lessons,omitempty"`
	DailyMissions int  `json:"daily_missions,omitempty"`

	// Granted lists what the parent opened before the story did: "rod" (the
	// fishing rod), "game:<id>" (a mini-game). README « Débloquer avant l'heure ».
	Granted []string `json:"granted,omitempty"`

	// Calcul is the calcul adventure's own policy; nil, the rules above apply
	// to it too. README « Deux mondes, deux réglages ».
	Calcul         *WorldRules `json:"calcul,omitempty"`
	CalculLessons  int         `json:"calcul_lessons,omitempty"`
	CalculMissions int         `json:"calcul_missions,omitempty"`

	// ReplayLimit caps the replays of a lesson already passed, each day: 0 =
	// no limit. ReplayPer says what it counts: ReplayPerDay (all the replays
	// of the day, the default) or ReplayPerLesson (each lesson's own).
	// README « Rejouer une leçon réussie ».
	ReplayLimit int    `json:"replay_limit,omitempty"`
	ReplayPer   string `json:"replay_per,omitempty"`
	// DayClosesReplays: once a world's lessons of the day are done, its
	// routes close, replays too. false (the default): every route already
	// finished stays open there, as a replay.
	DayClosesReplays bool `json:"day_closes_replays,omitempty"`
}

// What Settings.ReplayLimit counts.
const (
	ReplayPerDay    = "day"
	ReplayPerLesson = "lesson"
	// MaxReplayLimit is the highest limit the parent can pick.
	MaxReplayLimit = 10
)

// Has reports whether the parent granted an unlock.
func (st Settings) Has(id string) bool {
	for _, g := range st.Granted {
		if g == id {
			return true
		}
	}
	return false
}

// The two adventures a rule or a statistic belongs to.
const (
	WorldLecture = "lecture"
	WorldCalcul  = "calcul"
)

// WorldRules is one adventure's progression policy: Settings' MinStars,
// FreePlay and BattleLives, with the same meanings.
type WorldRules struct {
	MinStars    int  `json:"min_stars"`
	FreePlay    bool `json:"free_play"`
	BattleLives int  `json:"battle_lives,omitempty"`
}

// Rules is the policy in force in a world.
func (st Settings) Rules(world string) WorldRules {
	if world == WorldCalcul && st.Calcul != nil {
		r := *st.Calcul
		if r.BattleLives == 0 {
			r.BattleLives = st.BattleLives
		}
		return r
	}
	return WorldRules{MinStars: st.MinStars, FreePlay: st.FreePlay, BattleLives: st.BattleLives}
}

// MaxDailyLessons caps a world's lessons of the day: the lessons mission has
// one voice line per count.
const MaxDailyLessons = 5

// DailyGoalIn is a world's lessons in its objectives of the day.
func (st Settings) DailyGoalIn(world string) int {
	n := st.DailyLessons
	if world == WorldCalcul {
		n = st.CalculLessons
	}
	if n <= 0 {
		return DefaultDailyLessons
	}
	return min(n, MaxDailyLessons)
}

// DailyObjectivesIn is a world's number of objectives of the day, its
// lessons included.
func (st Settings) DailyObjectivesIn(world string) int {
	n := st.DailyMissions
	if world == WorldCalcul {
		n = st.CalculMissions
	}
	if n <= 0 {
		return DefaultDailyMissions
	}
	return min(n, MaxDailyMissions)
}

// gamesVersion: 1 = memory and paires in boards, 2 = a slower La chasse.
const gamesVersion = 2

// DefaultDailyMissions: the lessons and two other missions.
const DefaultDailyMissions = 3

// RouteQuests are the missions only a route can complete (internal/api
// quests.go): under the daily limit they are never drawn — routes close once
// the lessons are done, and the lessons mission covers them anyway.
var RouteQuests = map[string]bool{"route": true, "stars5": true}

// ActiveQuestsIn are a world's missions on screen, in the order of its day's
// shuffle: three without the limit; under it, DailyObjectivesIn − 1 next to
// the lessons, the route missions left out.
func (st State) ActiveQuestsIn(world string) []string {
	n := 3
	if st.Settings.DailyLimit {
		n = st.Settings.DailyObjectivesIn(world) - 1
	}
	var out []string
	for _, q := range st.Today.QuestsIn(world) {
		if len(out) >= n {
			break
		}
		if st.Settings.DailyLimit && RouteQuests[q] {
			continue
		}
		out = append(out, q)
	}
	return out
}

// DefaultDailyLessons is the day's objective when the parent set none.
const DefaultDailyLessons = 2

// LessonsToday counts the lessons finished today (0 when Today is an older day).
func (st State) LessonsToday(now time.Time) int {
	if st.Today.Day != now.Format("2006-01-02") {
		return 0
	}
	return st.Today.Lessons
}

// LessonsTodayIn counts today's lessons of one world.
func (st State) LessonsTodayIn(world string, now time.Time) int {
	if st.Today.Day != now.Format("2006-01-02") {
		return 0
	}
	if world == WorldCalcul {
		return st.Today.Calcul
	}
	return st.Today.Lessons - st.Today.Calcul
}

// LessonsOverIn reports that the daily limit is on and a world's lessons are
// done: no more of its routes today.
func (st State) LessonsOverIn(world string, now time.Time) bool {
	return st.Settings.DailyLimit && st.LessonsTodayIn(world, now) >= st.Settings.DailyGoalIn(world)
}

// LessonsDoneIn is what a world's lessons mission shows: its lessons, up to
// its goal.
func (st State) LessonsDoneIn(world string, now time.Time) int {
	return min(st.Settings.DailyGoalIn(world), st.LessonsTodayIn(world, now))
}

// DayOverIn reports that a world's lessons AND its other missions of the day
// are done: nothing more in that world until tomorrow; the other world keeps
// its own day. README « La limite du jour ».
func (st State) DayOverIn(world string, now time.Time) bool {
	if !st.LessonsOverIn(world, now) {
		return false
	}
	for _, q := range st.ActiveQuestsIn(world) {
		if !st.Today.ClaimedIn(world, q) {
			return false
		}
	}
	return true
}

// DayOver reports that both worlds' days are over.
func (st State) DayOver(now time.Time) bool {
	return st.DayOverIn(WorldLecture, now) && st.DayOverIn(WorldCalcul, now)
}

// Fonts the reading text can use (web/styles.css, .font-*).
var Fonts = map[string]bool{"": true, "andika": true, "cursive": true}

// SpeedStat is his usual answer time for one kind of question: a moving
// average, so "fast" means faster than he usually is.
type SpeedStat struct {
	MS int `json:"ms"`
	N  int `json:"n"`
}

// DayStat is one day of play for the admin's statistics (README « Statistiques »).
type DayStat struct {
	PlayMS   int `json:"play_ms,omitempty"` // in sessions and mini-games
	Sessions int `json:"sessions,omitempty"`
	// CalculMS and CalculSessions are the part of the two above spent in the
	// calcul adventure; the rest is reading.
	CalculMS       int                 `json:"calcul_ms,omitempty"`
	CalculSessions int                 `json:"calcul_sessions,omitempty"`
	Kinds          map[string]KindStat `json:"kinds,omitempty"` // son, syl, mot, phrase…
}

// KindStat counts one kind of question over a day.
type KindStat struct {
	N     int `json:"n"`     // answers
	Right int `json:"right"` // right
	Timed int `json:"timed"` // right answers with a time
	MS    int `json:"ms"`    // their total time
}

// DaysKept: how much history the statistics keep.
const DaysKept = 60

// validMS is an answer time worth counting: shorter is a stray tap, longer
// is a child who left the tablet.
func validMS(ms int) bool { return ms >= 300 && ms <= 60000 }

// FluencyRun is one timed reading a parent scored in the admin.
type FluencyRun struct {
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds"`
	Right   int       `json:"right"`
	Wrong   int       `json:"wrong"`
	WCPM    int       `json:"wcpm"` // words read correctly per minute
}

// MaxStars is the best rating of an episode. Saves rated out of 3 (before
// StarScale) are converted once at Open: old 1/2/3 → 1/3/5, generous on
// purpose — no child loses a star to a change of scale.
const MaxStars = 5

var fromThreeStars = [4]int{0, 1, 3, 5}

func threeToFive(n int) int { return fromThreeStars[max(0, min(3, n))] }

// DefaultBattleLives is the battle heart count on a fresh (or pre-lives) save.
const DefaultBattleLives = 3

// MinStarsFor is the threshold in force for one reading episode: its own
// override if set, the global policy otherwise.
func (s Settings) MinStarsFor(id string) int { return s.MinStarsIn(WorldLecture, id) }

// MinStarsIn is MinStarsFor for an episode of the given world.
func (s Settings) MinStarsIn(world, id string) int {
	if v, ok := s.EpisodeStars[id]; ok {
		return v
	}
	return s.Rules(world).MinStars
}

// Passed reports that an episode already earned what moving on asks: done,
// with the stars its world (or the episode itself) requires.
func (st State) Passed(world, id string) bool {
	e := st.Episodes[id]
	return e.Completions > 0 && e.BestStars >= st.Settings.MinStarsIn(world, id)
}

// ReplaysToday is today's replay count: of one episode, or of all when id
// is "".
func (st State) ReplaysToday(id string, now time.Time) int {
	if st.Today.Day != now.Format("2006-01-02") {
		return 0
	}
	if id != "" {
		return st.Today.Replays[id]
	}
	n := 0
	for _, v := range st.Today.Replays {
		n += v
	}
	return n
}

// ReplayLimitReached reports that the parent's replay limit is reached
// today, for that lesson or for the day: a replay of it cannot start.
func (st State) ReplayLimitReached(id string, now time.Time) bool {
	limit := st.Settings.ReplayLimit
	if limit <= 0 {
		return false
	}
	if st.Settings.ReplayPer == ReplayPerLesson {
		return st.ReplaysToday(id, now) >= limit
	}
	return st.ReplaysToday("", now) >= limit
}

// State is the whole savegame.
type State struct {
	Name  string `json:"name"`
	Stars int    `json:"stars"`
	// StarScale is the rating scale of BestStars and the star settings: 0 for
	// a save from the 3-star days, MaxStars once converted.
	StarScale int `json:"star_scale,omitempty"`
	// BoardGames is the mini-games' rules version this save's records were
	// set under (gamesVersion); Open drops the records an older version made
	// unreachable, once (README « Mini-jeux : des niveaux »).
	BoardGames int   `json:"board_games,omitempty"`
	Pokedex    []int `json:"pokedex"`
	// Shiny lists Pokémon caught in their rare recolored form on a replay —
	// a second, slower collection layered over the Pokédex.
	Shiny    []int                  `json:"shiny,omitempty"`
	Episodes map[string]EpisodeStat `json:"episodes"`
	Items    map[string]Item        `json:"items"`
	// TowerFloor is the highest Tour de Combat floor cleared.
	TowerFloor int `json:"tower_floor,omitempty"`
	// Records holds the best score per mini-game.
	Records map[string]int `json:"records,omitempty"`
	// Exams holds the surprise exam results, by event id.
	Exams map[string]ExamRecord `json:"exams,omitempty"`
	// Speed: his usual answer time per item kind ("syl", "mot", "son").
	Speed map[string]SpeedStat `json:"speed,omitempty"`
	// Fluency: the timed readings scored by a parent, oldest first.
	Fluency []FluencyRun `json:"fluency,omitempty"`

	// Partner is the starter chosen on first launch: one species line, levelled
	// by experience earned reading. Nil until the child has picked one.
	Partner *Partner `json:"partner,omitempty"`
	// Balls are the Poké Balls earned in the course and spent in the tall grass.
	Balls int `json:"balls"`
	// Wild lists the Pokémon caught in the tall grass — the arcade roster,
	// a collection beside the course Pokédex. WildShiny the rare recolored ones.
	Wild      []int `json:"wild,omitempty"`
	WildShiny []int `json:"wild_shiny,omitempty"`
	// GiftDay is the last day the daily gift was opened (YYYY-MM-DD).
	GiftDay string `json:"gift_day,omitempty"`
	// BallsGranted marks the one-time starter bag of Poké Balls as handed out.
	BallsGranted bool `json:"balls_granted,omitempty"`
	// TicketsGranted marks the starter tickets (StarterTickets) as handed out.
	TicketsGranted bool `json:"tickets_granted,omitempty"`

	// Team holds the XP of every other Pokémon that has been the partner,
	// keyed by the first stage of its line; Active is the one walking with
	// him now (0: the starter, whose XP stays in Partner.XP).
	Team   map[int]int `json:"team,omitempty"`
	Active int         `json:"active,omitempty"`
	// TrainerXP is the child's own experience: everything he does pays it.
	TrainerXP int `json:"trainer_xp,omitempty"`
	// Milestone is the last Pokédex size (a multiple of 10) already rewarded.
	Milestone int `json:"milestone,omitempty"`
	// TrainerPaid is the last trainer level whose reward was handed out.
	TrainerPaid int `json:"trainer_paid,omitempty"`

	// Bag holds the items found on the map: "superball", "berry".
	Bag map[string]int `json:"bag,omitempty"`
	// Today is the day-scoped part of the save: hidden objects picked up,
	// trainers beaten, the partner fed, and the daily missions. It resets
	// itself on the first event of a new day.
	Today Today `json:"today"`
	// Days is the statistics' history, one entry per played day (DaysKept).
	Days map[string]DayStat `json:"days,omitempty"`

	// GamesKept marks the one-time carry-over of the mini-games a save had
	// open under the earlier unlock schedule.
	GamesKept bool `json:"games_kept,omitempty"`
	// Told lists the granted unlocks already announced to the child on the
	// map (each is told once).
	Told []string `json:"told,omitempty"`

	// Created dates the save (players are listed oldest first).
	Created time.Time `json:"created,omitempty"`
	// Lock is the player's secret picture code (three Pokémon in order),
	// hashed: never sent to any page. Nil: no code, anyone may play this save.
	Lock *Lock `json:"lock,omitempty"`

	Settings  Settings  `json:"settings"`
	Streak    int       `json:"streak"`
	LastDay   string    `json:"last_day"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Today is what the map and the missions remember for one day only.
type Today struct {
	Day      string         `json:"day"`
	Found    []string       `json:"found,omitempty"`    // hidden objects picked: "region:x,y"
	Beaten   []string       `json:"beaten,omitempty"`   // trainers beaten: "region:n"
	Fed      bool           `json:"fed,omitempty"`      // partner fed a berry
	Quests   []string       `json:"quests,omitempty"`   // today's reading mission ids
	Progress map[string]int `json:"progress,omitempty"` // per mission kind, in reading
	Claimed  []string       `json:"claimed,omitempty"`  // reading missions already rewarded
	// The calcul world's own missions, progress and rewards (QuestsIn…).
	CalculQuests   []string       `json:"calcul_quests,omitempty"`
	CalculProgress map[string]int `json:"calcul_progress,omitempty"`
	CalculClaimed  []string       `json:"calcul_claimed,omitempty"`
	Event          string         `json:"event,omitempty"`   // exam a parent called up for today
	Lessons        int            `json:"lessons,omitempty"` // routes and exams finished today
	Calcul         int            `json:"calcul,omitempty"`  // those of Lessons that were calcul routes
	Replays        map[string]int `json:"replays,omitempty"` // replays of a passed lesson, per episode
}

// QuestsIn is a world's mission ids of the day.
func (t Today) QuestsIn(world string) []string {
	if world == WorldCalcul {
		return t.CalculQuests
	}
	return t.Quests
}

// ProgressIn is a world's progress on one mission kind today.
func (t Today) ProgressIn(world, kind string) int {
	if world == WorldCalcul {
		return t.CalculProgress[kind]
	}
	return t.Progress[kind]
}

// ClaimedIn reports that a world's mission was rewarded today.
func (t Today) ClaimedIn(world, id string) bool {
	list := t.Claimed
	if world == WorldCalcul {
		list = t.CalculClaimed
	}
	for _, c := range list {
		if c == id {
			return true
		}
	}
	return false
}

// ExamRecord is the history of one surprise exam: what the parent reads in
// the admin to know which sounds hold and which do not.
type ExamRecord struct {
	Attempts int       `json:"attempts"`
	Passed   bool      `json:"passed,omitempty"`
	Best     int       `json:"best"` // percent
	Last     int       `json:"last"` // percent
	LastAt   time.Time `json:"last_at"`
	// Sections: right and asked per section of the last attempt.
	Sections map[string][2]int `json:"sections,omitempty"`
	// Missed: item ids answered wrong on the last attempt.
	Missed []string `json:"missed,omitempty"`
}

// Lock is a hashed picture code, with its count of wrong tries.
type Lock struct {
	Salt  string    `json:"salt"`
	Hash  string    `json:"hash"`
	Fails int       `json:"fails,omitempty"` // wrong codes since the last right one
	Until time.Time `json:"until,omitzero"`  // no try before this
}

// Wrong codes: every lockStep of them, a wait that grows; at LockClosedAt
// the player stays closed until a parent reopens it (at most 15 tries of
// 6561: an attacker's odds stay under 0.3 %). Devices already in keep playing.
const (
	lockStep     = 5
	LockClosedAt = 15
)

var lockWaits = map[int]time.Duration{5: 5 * time.Minute, 10: time.Hour}

// LockResult is the outcome of a code try.
type LockResult int

const (
	LockOpen   LockResult = iota // the right code, or no code needed
	LockWrong                    // a wrong (or missing) code
	LockWait                     // too many tries: wait
	LockClosed                   // too many tries: a parent must reopen it
)

// now is the clock, swapped by tests.
var now = time.Now

func lockHash(salt string, code []int) string {
	h := sha256.New()
	h.Write([]byte(salt))
	for _, c := range code {
		fmt.Fprintf(h, "|%d", c)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// SetLock sets the picture code (fresh count); an empty code removes it.
func (s *Store) SetLock(code []int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(code) == 0 {
		s.state.Lock = nil
		return
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	salt := hex.EncodeToString(b)
	s.state.Lock = &Lock{Salt: salt, Hash: lockHash(salt, code)}
}

// ReopenLock clears the wrong tries, keeping the code (and every device in).
func (s *Store) ReopenLock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Lock != nil {
		s.state.Lock.Fails, s.state.Lock.Until = 0, time.Time{}
	}
}

// TryLock checks a code and counts it, in one step: concurrent tries cannot
// slip past the count. A nil code (asking whether one is needed) is not
// counted. The count is saved, so a restart does not reset it.
func (s *Store) TryLock(code []int) (LockResult, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.state.Lock
	if l == nil {
		return LockOpen, 0
	}
	if l.Fails >= LockClosedAt {
		return LockClosed, 0
	}
	if d := l.Until.Sub(now()); d > 0 {
		return LockWait, d
	}
	if code == nil {
		return LockWrong, 0
	}
	if subtle.ConstantTimeCompare([]byte(lockHash(l.Salt, code)), []byte(l.Hash)) == 1 {
		if l.Fails != 0 || !l.Until.IsZero() {
			l.Fails, l.Until = 0, time.Time{}
			_ = s.write()
		}
		return LockOpen, 0
	}
	l.Fails++
	if d, ok := lockWaits[l.Fails]; ok {
		l.Until = now().Add(d)
	}
	_ = s.write()
	if l.Fails >= LockClosedAt {
		return LockClosed, 0
	}
	return LockWrong, 0
}

// LockTag identifies the current code ("" unlocked): a device's right to
// play is bound to it, so changing the code asks every device again.
func (s *Store) LockTag() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Lock == nil {
		return ""
	}
	return s.state.Lock.Hash
}

// Partner is the child's own Pokémon. Its level and form derive from XP.
type Partner struct {
	Line int `json:"line"` // the starter's dex number (first stage of its line)
	XP   int `json:"xp"`
}

// StarterBalls is the bag handed out with the first partner.
const StarterBalls = 5

// Store is a mutex-guarded State persisted to a single file.
type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

// DefaultName is the fallback when nothing is configured at startup and the
// savegame does not carry a name yet.
const DefaultName = "Dresseur"

// Open loads the savegame, creating an empty one if the file does not exist.
//
// name is what was configured at startup (-name / POKECOLE_NAME); the empty
// string means "not configured". A configured name always wins over the one
// already in the savegame, so renaming the child is a restart away. It used to
// apply only when the stored name was empty, which meant the very first run
// pinned the name forever and the flag looked like it did nothing.
func Open(path string, name string) (*Store, error) {
	s := &Store{path: path, state: State{
		Name:     name,
		Episodes: map[string]EpisodeStat{},
		Items:    map[string]Item{},
		Settings: Settings{BattleLives: DefaultBattleLives},
	}}

	b, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		// Only a brand-new save starts on the 5-star scale: a file without the
		// field is a 3-star save, converted below.
		s.state.StarScale = MaxStars
		s.state.BoardGames = gamesVersion
		if s.state.Name == "" {
			s.state.Name = DefaultName
		}
		s.state.Created = time.Now()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		return s, s.flush()
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &s.state); err != nil {
		return nil, err
	}
	if s.state.Episodes == nil {
		s.state.Episodes = map[string]EpisodeStat{}
	}
	if s.state.Items == nil {
		s.state.Items = map[string]Item{}
	}

	// A save from before the lives system (or a fresh one) gets the default.
	if s.state.Settings.BattleLives == 0 {
		s.state.Settings.BattleLives = DefaultBattleLives
	}
	if s.state.StarScale != MaxStars {
		s.toFiveStars()
		if err := s.flush(); err != nil {
			return nil, err
		}
	}
	if s.state.BoardGames != gamesVersion {
		if s.state.BoardGames < 1 {
			delete(s.state.Records, "memory")
			delete(s.state.Records, "paires")
		}
		delete(s.state.Records, "chasse") // slower since version 2: old scores cannot be reached
		s.state.BoardGames = gamesVersion
		if err := s.flush(); err != nil {
			return nil, err
		}
	}

	// Persist right away rather than waiting for the next Save(): the name is
	// the one field a parent changes on purpose, and seeing it stick in
	// progress.json is how you confirm the restart took.
	switch {
	case name != "" && name != s.state.Name:
		s.state.Name = name
		if err := s.flush(); err != nil {
			return nil, err
		}
	case s.state.Name == "":
		s.state.Name = DefaultName
		if err := s.flush(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Name returns the child's name currently in effect.
func (s *Store) Name() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Name
}

// Snapshot returns a copy safe to serialise.
func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copyLocked()
}

func (s *Store) copyLocked() State {
	out := s.state
	out.Pokedex = append([]int(nil), s.state.Pokedex...)
	out.Shiny = append([]int(nil), s.state.Shiny...)
	out.Wild = append([]int(nil), s.state.Wild...)
	out.Bag = make(map[string]int, len(s.state.Bag))
	for k, v := range s.state.Bag {
		out.Bag[k] = v
	}
	out.Today.Found = append([]string(nil), s.state.Today.Found...)
	out.Today.Beaten = append([]string(nil), s.state.Today.Beaten...)
	out.Today.Quests = append([]string(nil), s.state.Today.Quests...)
	out.Today.Claimed = append([]string(nil), s.state.Today.Claimed...)
	out.Today.CalculQuests = append([]string(nil), s.state.Today.CalculQuests...)
	out.Today.CalculClaimed = append([]string(nil), s.state.Today.CalculClaimed...)
	out.Today.CalculProgress = make(map[string]int, len(s.state.Today.CalculProgress))
	for k, v := range s.state.Today.CalculProgress {
		out.Today.CalculProgress[k] = v
	}
	out.Today.Replays = make(map[string]int, len(s.state.Today.Replays))
	for k, v := range s.state.Today.Replays {
		out.Today.Replays[k] = v
	}
	out.Today.Progress = make(map[string]int, len(s.state.Today.Progress))
	for k, v := range s.state.Today.Progress {
		out.Today.Progress[k] = v
	}
	out.WildShiny = append([]int(nil), s.state.WildShiny...)
	out.Fluency = append([]FluencyRun(nil), s.state.Fluency...)
	out.Speed = make(map[string]SpeedStat, len(s.state.Speed))
	for k, v := range s.state.Speed {
		out.Speed[k] = v
	}
	out.Exams = make(map[string]ExamRecord, len(s.state.Exams))
	for k, v := range s.state.Exams {
		v.Missed = append([]string(nil), v.Missed...)
		out.Exams[k] = v
	}
	if s.state.Partner != nil {
		pt := *s.state.Partner
		out.Partner = &pt
	}
	if s.state.Lock != nil {
		l := *s.state.Lock
		out.Lock = &l
	}
	out.Team = make(map[int]int, len(s.state.Team))
	for k, v := range s.state.Team {
		out.Team[k] = v
	}
	out.Records = make(map[string]int, len(s.state.Records))
	for k, v := range s.state.Records {
		out.Records[k] = v
	}
	out.Settings.EpisodeStars = make(map[string]int, len(s.state.Settings.EpisodeStars))
	for k, v := range s.state.Settings.EpisodeStars {
		out.Settings.EpisodeStars[k] = v
	}
	out.Episodes = make(map[string]EpisodeStat, len(s.state.Episodes))
	for k, v := range s.state.Episodes {
		out.Episodes[k] = v
	}
	out.Items = make(map[string]Item, len(s.state.Items))
	for k, v := range s.state.Items {
		out.Items[k] = v
	}
	return out
}

// Answer records one attempt and moves the item up or down a box.
func (s *Store) Answer(id string, correct bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it := s.state.Items[id]
	it.Seen++
	it.LastSeen = now
	if correct {
		it.Correct++
		if it.Box < len(boxDelay)-1 {
			it.Box++
		}
	} else if it.Box > 0 {
		// One mistake drops a single box, not all the way to zero: an
		// accidental mis-tap on a tablet should not erase real progress.
		it.Box--
	}
	s.state.Items[id] = it
}

// toFiveStars converts a 3-star save: best ratings, the total (kept equal to
// their sum), and the parent's star thresholds.
func (s *Store) toFiveStars() {
	total := 0
	for id, st := range s.state.Episodes {
		st.BestStars = threeToFive(st.BestStars)
		total += st.BestStars
		s.state.Episodes[id] = st
	}
	s.state.Stars = total
	s.state.Settings.MinStars = threeToFive(s.state.Settings.MinStars)
	for id, v := range s.state.Settings.EpisodeStars {
		s.state.Settings.EpisodeStars[id] = threeToFive(v)
	}
	s.state.StarScale = MaxStars
}

// CompleteEpisode records a finished session and awards stars.
func (s *Store) CompleteEpisode(id string, stars int, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := s.state.Episodes[id]
	st.Completions++
	st.LastPlayed = now
	if stars > st.BestStars {
		s.state.Stars += stars - st.BestStars
		st.BestStars = stars
	}
	s.state.Episodes[id] = st

	day := now.Format("2006-01-02")
	if s.state.LastDay != day {
		if s.state.LastDay == now.AddDate(0, 0, -1).Format("2006-01-02") {
			s.state.Streak++
		} else {
			s.state.Streak = 1
		}
		s.state.LastDay = day
	}
}

// Catch adds a Pokémon to the Pokédex. Returns false if already caught.
func (s *Store) Catch(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, got := range s.state.Pokedex {
		if got == id {
			return false
		}
	}
	s.state.Pokedex = append(s.state.Pokedex, id)
	sort.Ints(s.state.Pokedex)
	return true
}

// Uncatch removes a Pokémon from the Pokédex (admin repair tool).
func (s *Store) Uncatch(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := s.state.Pokedex[:0]
	for _, got := range s.state.Pokedex {
		if got != id {
			out = append(out, got)
		}
	}
	s.state.Pokedex = out

	sh := s.state.Shiny[:0]
	for _, got := range s.state.Shiny {
		if got != id {
			sh = append(sh, got)
		}
	}
	s.state.Shiny = sh
}

// Unshiny puts a caught Pokémon back in its normal form (admin repair tool).
func (s *Store) Unshiny(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.Shiny = slices.DeleteFunc(s.state.Shiny, func(got int) bool { return got == id })
}

// MarkShiny records that a Pokémon was caught in its shiny form.
func (s *Store) MarkShiny(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, got := range s.state.Shiny {
		if got == id {
			return
		}
	}
	s.state.Shiny = append(s.state.Shiny, id)
	sort.Ints(s.state.Shiny)
}

// ClearFloor records a Tour de Combat floor as cleared. Floors only ever go up.
func (s *Store) ClearFloor(floor int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if floor > s.state.TowerFloor {
		s.state.TowerFloor = floor
	}
}

// AddTimes folds answer times (ms, by kind) into his usual speed. Absurd
// times (a tap under 300 ms, a minute away from the tablet) are ignored.
func (s *Store) AddTimes(times map[string][]int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Speed == nil {
		s.state.Speed = map[string]SpeedStat{}
	}
	for kind, list := range times {
		st := s.state.Speed[kind]
		for _, ms := range list {
			if ms < 300 || ms > 60000 {
				continue
			}
			if st.N == 0 {
				st.MS = ms
			} else {
				st.MS += (ms - st.MS) / 8
			}
			st.N++
		}
		if st.N > 0 {
			s.state.Speed[kind] = st
		}
	}
}

// LogAnswer counts one answer in today's statistics, and a right timed one in
// the item's own usual time. id is "kind:text" (mot:Pikachu).
func (s *Store) LogAnswer(id string, correct bool, ms int, now time.Time) {
	kind, _, ok := strings.Cut(id, ":")
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dayStat(now)
	k := d.Kinds[kind]
	k.N++
	if correct {
		k.Right++
		if validMS(ms) {
			k.Timed++
			k.MS += ms
			it := s.state.Items[id]
			if it.Timed == 0 {
				it.MS = ms
			} else {
				it.MS += (ms - it.MS) / 4
			}
			it.Timed++
			s.state.Items[id] = it
		}
	}
	d.Kinds[kind] = k
	s.state.Days[now.Format("2006-01-02")] = d
}

// LogSession counts one session or mini-game and its time in today's
// statistics (an hour at most: a tablet left on is not play), and drops
// days older than DaysKept.
func (s *Store) LogSession(playMS int, world string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dayStat(now)
	ms := max(0, min(playMS, 3600000))
	d.Sessions++
	d.PlayMS += ms
	if world == WorldCalcul {
		d.CalculSessions++
		d.CalculMS += ms
	}
	s.state.Days[now.Format("2006-01-02")] = d
	oldest := now.AddDate(0, 0, -DaysKept).Format("2006-01-02")
	for day := range s.state.Days {
		if day < oldest {
			delete(s.state.Days, day)
		}
	}
}

// dayStat is today's entry, ready to write. Callers hold the lock.
func (s *Store) dayStat(now time.Time) DayStat {
	if s.state.Days == nil {
		s.state.Days = map[string]DayStat{}
	}
	d := s.state.Days[now.Format("2006-01-02")]
	if d.Kinds == nil {
		d.Kinds = map[string]KindStat{}
	}
	return d
}

// AddFluency stores a timed reading.
func (s *Store) AddFluency(r FluencyRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Fluency = append(s.state.Fluency, r)
}

// SetFont chooses the reading font; false if unknown.
func (s *Store) SetFont(font string) bool {
	if !Fonts[font] {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings.Font = font
	return true
}

// RecordExam stores an exam attempt; true when it is the first pass.
func (s *Store) RecordExam(id string, percent int, passed bool, sections map[string][2]int, missed []string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Exams == nil {
		s.state.Exams = map[string]ExamRecord{}
	}
	r := s.state.Exams[id]
	first := passed && !r.Passed
	r.Attempts++
	r.Passed = r.Passed || passed
	r.Best = max(r.Best, percent)
	r.Last, r.LastAt, r.Sections, r.Missed = percent, now, sections, missed
	s.state.Exams[id] = r
	return first
}

// CallEvent puts an exam on today's map (from the admin); "" clears it.
func (s *Store) CallEvent(id string, now time.Time, quests QuestDraw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	s.state.Today.Event = id
}

// Record stores a mini-game score and reports whether it beats the old best.
// lowerBetter flips the comparison for time-based games.
func (s *Store) Record(game string, score int, lowerBetter bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.state.Records == nil {
		s.state.Records = map[string]int{}
	}
	old, has := s.state.Records[game]
	beaten := !has || (lowerBetter && score < old) || (!lowerBetter && score > old)
	if beaten {
		s.state.Records[game] = score
	}
	return beaten
}

// ChoosePartner sets the first partner. Only once: a second call is a no-op
// and returns false. The head start (XP) lets a child who played long before
// partners existed see a first evolution soon rather than restart from zero.
func (s *Store) ChoosePartner(line, headStart int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Partner != nil {
		return false
	}
	s.state.Partner = &Partner{Line: line, XP: max(0, headStart)}
	if !s.state.BallsGranted {
		s.state.Balls += StarterBalls
		s.state.BallsGranted = true
	}
	return true
}

// GainXP adds experience to the active partner — and the same to the
// trainer — and returns the partner's base and XP before and after (equal
// when there is no partner yet).
func (s *Store) GainXP(xp int) (base, before, after int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Partner == nil {
		return 0, 0, 0
	}
	if xp > 0 {
		s.state.TrainerXP += xp
	}
	if s.state.Active == 0 || s.state.Active == s.state.Partner.Line {
		before = s.state.Partner.XP
		s.state.Partner.XP += max(0, xp)
		return s.state.Partner.Line, before, s.state.Partner.XP
	}
	if s.state.Team == nil {
		s.state.Team = map[int]int{}
	}
	before = s.state.Team[s.state.Active]
	s.state.Team[s.state.Active] += max(0, xp)
	return s.state.Active, before, s.state.Team[s.state.Active]
}

// TrainerGain adds experience to the trainer only (catches, missions).
func (s *Store) TrainerGain(xp int) (before, after int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before = s.state.TrainerXP
	s.state.TrainerXP += max(0, xp)
	return before, s.state.TrainerXP
}

// SetActive makes another Pokémon (the base of its line) the partner. A
// first-time member starts with startXP (its stage's level).
func (s *Store) SetActive(base, startXP int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Partner != nil && base == s.state.Partner.Line {
		s.state.Active = 0
		return
	}
	if s.state.Team == nil {
		s.state.Team = map[int]int{}
	}
	if _, ok := s.state.Team[base]; !ok || s.state.Team[base] < startXP {
		s.state.Team[base] = startXP
	}
	s.state.Active = base
}

// PayTrainerLevel records the trainer levels paid up to level; it returns
// the levels newly reached (none if already paid).
func (s *Store) PayTrainerLevel(level int) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.TrainerPaid == 0 {
		s.state.TrainerPaid = 1 // level 1 is where everyone starts: nothing to pay
	}
	var out []int
	for l := s.state.TrainerPaid + 1; l <= level; l++ {
		out = append(out, l)
	}
	if level > s.state.TrainerPaid {
		s.state.TrainerPaid = level
	}
	return out
}

// ReachMilestone records a Pokédex milestone; false if it was already paid.
func (s *Store) ReachMilestone(m int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m <= s.state.Milestone {
		return false
	}
	s.state.Milestone = m
	return true
}

// AddWild puts a Pokémon in the tall-grass collection without spending a
// ball (an evolution reached it). False if it was already there.
func (s *Store) AddWild(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if contains(s.state.Wild, id) {
		return false
	}
	s.state.Wild = append(s.state.Wild, id)
	sort.Ints(s.state.Wild)
	return true
}

// AddBalls gives (or, negative, takes) Poké Balls; never below zero.
func (s *Store) AddBalls(n int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Balls = max(0, s.state.Balls+n)
	return s.state.Balls
}

// CatchWild spends one Poké Ball on a tall-grass Pokémon. It reports whether
// a ball was available and whether this Pokémon is new to the collection.
func (s *Store) CatchWild(id int, shiny bool) (spent, isNew bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Balls <= 0 {
		return false, false
	}
	s.state.Balls--
	isNew = !contains(s.state.Wild, id)
	if isNew {
		s.state.Wild = append(s.state.Wild, id)
		sort.Ints(s.state.Wild)
	}
	if shiny && !contains(s.state.WildShiny, id) {
		s.state.WildShiny = append(s.state.WildShiny, id)
		sort.Ints(s.state.WildShiny)
		isNew = true
	}
	return true, isNew
}

// OpenGift claims today's gift; false if it was already opened today.
func (s *Store) OpenGift(now time.Time, balls int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	day := now.Format("2006-01-02")
	if s.state.GiftDay == day {
		return false
	}
	s.state.GiftDay = day
	s.state.Balls += balls
	return true
}

// QuestDraw picks a world's missions of a day.
type QuestDraw func(day, world string, st State) []string

// day rolls Today over when the date changed; quests picks the new day's
// missions of each world. Callers hold the lock.
func (s *Store) dayLocked(now time.Time, quests QuestDraw) {
	day := now.Format("2006-01-02")
	if s.state.Today.Day == day {
		return
	}
	s.state.Today = Today{Day: day, Progress: map[string]int{}, CalculProgress: map[string]int{}}
	if quests != nil {
		s.state.Today.Quests = quests(day, WorldLecture, s.state)
		s.state.Today.CalculQuests = quests(day, WorldCalcul, s.state)
	}
}

// AddLesson counts one finished lesson of a world today (the daily limit's
// counters).
func (s *Store) AddLesson(world string, now time.Time, quests QuestDraw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	s.state.Today.Lessons++
	if world == WorldCalcul {
		s.state.Today.Calcul++
	}
}

// AddReplay counts one replay of a lesson he had already passed: it is no
// lesson of the day, only what the replay limit counts.
func (s *Store) AddReplay(id string, now time.Time, quests QuestDraw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	if s.state.Today.Replays == nil {
		s.state.Today.Replays = map[string]int{}
	}
	s.state.Today.Replays[id]++
}

// SetDayClosesReplays says whether the end of a world's lessons of the day
// closes its replays too.
func (s *Store) SetDayClosesReplays(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings.DayClosesReplays = on
}

// SetReplayLimit sets the replay limit (0 = none, up to MaxReplayLimit) and
// what it counts; an out of range value leaves the setting as it was.
func (s *Store) SetReplayLimit(limit int, per string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit >= 0 && limit <= MaxReplayLimit {
		s.state.Settings.ReplayLimit = limit
	}
	if per == ReplayPerDay || per == ReplayPerLesson {
		s.state.Settings.ReplayPer = per
	}
}

// Grant opens (or takes back) an unlock ahead of the story. Taking it back
// forgets it was announced: granted again, it is told again.
func (s *Store) Grant(id string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := func(list []string) []string {
		out := list[:0:0]
		for _, x := range list {
			if x != id {
				out = append(out, x)
			}
		}
		return out
	}
	s.state.Settings.Granted = drop(s.state.Settings.Granted)
	if on {
		s.state.Settings.Granted = append(s.state.Settings.Granted, id)
	} else {
		s.state.Told = drop(s.state.Told)
	}
}

// KeepGames marks the carry-over of the earlier schedule's games as done.
func (s *Store) KeepGames() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.GamesKept = true
}

// Tell records that a granted unlock was announced to the child.
func (s *Store) Tell(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.state.Told {
		if t == id {
			return
		}
	}
	s.state.Told = append(s.state.Told, id)
}

// SetDailyLimit turns the daily limit on or off.
func (s *Store) SetDailyLimit(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings.DailyLimit = on
}

// SetDailyGoals sets a world's objectives of the day (1–7) and its lessons
// among them (1–5); an out of range value leaves that setting as it was.
func (s *Store) SetDailyGoals(world string, lessons, missions int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, m := &s.state.Settings.DailyLessons, &s.state.Settings.DailyMissions
	if world == WorldCalcul {
		l, m = &s.state.Settings.CalculLessons, &s.state.Settings.CalculMissions
	}
	if lessons >= 1 && lessons <= MaxDailyLessons {
		*l = lessons
	}
	if missions >= 1 && missions <= MaxDailyMissions {
		*m = missions
	}
}

// MaxDailyMissions caps a world's objectives of the day (the lessons included).
const MaxDailyMissions = 7

// Roll makes sure Today is today's, with its missions.
func (s *Store) Roll(now time.Time, quests QuestDraw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
}

// Count adds n to a world's progress on a mission kind today.
func (s *Store) Count(world, kind string, n int, now time.Time, quests QuestDraw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	p := &s.state.Today.Progress
	if world == WorldCalcul {
		p = &s.state.Today.CalculProgress
	}
	if *p == nil {
		*p = map[string]int{}
	}
	(*p)[kind] += n
}

// Claim marks a world's mission rewarded; false if it already was.
func (s *Store) Claim(world, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Today.ClaimedIn(world, id) {
		return false
	}
	if world == WorldCalcul {
		s.state.Today.CalculClaimed = append(s.state.Today.CalculClaimed, id)
	} else {
		s.state.Today.Claimed = append(s.state.Today.Claimed, id)
	}
	return true
}

// Pick records a hidden object picked up today; false if it already was.
func (s *Store) Pick(spot string, now time.Time, quests QuestDraw) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	for _, f := range s.state.Today.Found {
		if f == spot {
			return false
		}
	}
	s.state.Today.Found = append(s.state.Today.Found, spot)
	return true
}

// Beat records a trainer beaten today; false if already beaten.
func (s *Store) Beat(trainer string, now time.Time, quests QuestDraw) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	for _, b := range s.state.Today.Beaten {
		if b == trainer {
			return false
		}
	}
	s.state.Today.Beaten = append(s.state.Today.Beaten, trainer)
	return true
}

// StarterTickets: game tickets every save receives once.
const StarterTickets = 3

// GrantTickets hands out the starter tickets once per save.
func (s *Store) GrantTickets() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.TicketsGranted {
		return
	}
	if s.state.Bag == nil {
		s.state.Bag = map[string]int{}
	}
	s.state.Bag["ticket"] += StarterTickets
	s.state.TicketsGranted = true
}

// AddItem gives (or, negative, takes) a bag item; false if there was none to take.
func (s *Store) AddItem(item string, n int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Bag == nil {
		s.state.Bag = map[string]int{}
	}
	if s.state.Bag[item]+n < 0 {
		return false
	}
	s.state.Bag[item] += n
	return true
}

// Feed spends a berry on the partner, once a day.
func (s *Store) Feed(now time.Time, quests QuestDraw) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked(now, quests)
	if s.state.Today.Fed || s.state.Bag["berry"] <= 0 || s.state.Partner == nil {
		return false
	}
	s.state.Bag["berry"]--
	s.state.Today.Fed = true
	return true
}

func contains(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// UpdateSettings replaces the global progression policy. The per-episode
// overrides are managed by SetEpisodeStars and survive this call.
func (s *Store) UpdateSettings(minStars int, freePlay bool, battleLives int) {
	s.UpdateRules(WorldLecture, minStars, freePlay, battleLives)
}

// UpdateRules replaces one world's progression policy. Setting calcul's
// gives it rules of its own from then on.
func (s *Store) UpdateRules(world string, minStars int, freePlay bool, battleLives int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.state.Settings.Rules(world)
	r.MinStars = max(0, min(MaxStars, minStars))
	r.FreePlay = freePlay
	if battleLives == -1 || (battleLives >= 2 && battleLives <= 5) {
		r.BattleLives = battleLives
	}
	if world == WorldCalcul {
		s.state.Settings.Calcul = &r
		return
	}
	s.state.Settings.MinStars, s.state.Settings.FreePlay, s.state.Settings.BattleLives = r.MinStars, r.FreePlay, r.BattleLives
}

// ResetRecords wipes one mini-game's best score, or all of them ("").
func (s *Store) ResetRecords(game string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if game == "" {
		s.state.Records = map[string]int{}
		return
	}
	delete(s.state.Records, game)
}

// SetEpisodeStars sets (0–MaxStars) or clears (negative) one episode's own star
// threshold, overriding the global policy for that episode only.
func (s *Store) SetEpisodeStars(id string, stars int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if stars < 0 {
		delete(s.state.Settings.EpisodeStars, id)
		return
	}
	if s.state.Settings.EpisodeStars == nil {
		s.state.Settings.EpisodeStars = map[string]int{}
	}
	s.state.Settings.EpisodeStars[id] = min(MaxStars, stars)
}

// Rename changes the child's name without touching anything else.
func (s *Store) Rename(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name != "" {
		s.state.Name = name
	}
}

// Reset wipes the whole savegame, keeping only the name and the parental
// settings — those describe the parent's choices, not the child's progress.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	name, settings, created, lock := s.state.Name, s.state.Settings, s.state.Created, s.state.Lock
	s.state = State{
		Name:       name,
		Settings:   settings,
		Created:    created,
		Lock:       lock,
		Episodes:   map[string]EpisodeStat{},
		Items:      map[string]Item{},
		StarScale:  MaxStars,
		BoardGames: gamesVersion,
	}
}

// ResetEpisode forgets one episode's stats, so it plays as new again. Its
// banked stars leave the total with it: the counter's invariant is
// Stars = sum of BestStars, and keeping them would double-count on the replay
// (CompleteEpisode awards the delta against a BestStars that is now gone).
// The spaced-review items are shared across episodes and stay.
func (s *Store) ResetEpisode(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.state.Episodes[id]; ok {
		s.state.Stars = max(0, s.state.Stars-st.BestStars)
	}
	delete(s.state.Episodes, id)
}

// Save persists the current state atomically.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flush()
}

func (s *Store) flush() error {
	s.state.UpdatedAt = time.Now()
	return s.write()
}

// write saves without touching UpdatedAt ("last played"): a wrong code is
// not a game. Owner-only: a save holds the hashed code, which 6561 tries undo.
func (s *Store) write() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
