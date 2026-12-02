package api

// Daily missions, hidden objects on the map, trainers and feeding the
// partner: the reasons to open the game again tomorrow. Everything day-scoped
// lives in progress.State.Today and rolls over on the first event of a day.

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/adelvecchio/pokecole/internal/curriculum"
	"github.com/adelvecchio/pokecole/internal/progress"
	"github.com/adelvecchio/pokecole/internal/speech"
)

// A mission kind: what counts, how many, what it pays. Each text is a voice
// line (curriculum.QuestPhrases) — the child cannot read it.
type questDef struct {
	ID     string
	Text   string
	Goal   int
	Reward string // "balls", "berry", "superball"
}

var questDefs = []questDef{
	{"catch", "Attrape deux Pokémon dans les hautes herbes.", 2, "superball"},
	{"words", "Lis dix mots sans te tromper.", 10, "berry"},
	{"route", "Termine une route.", 1, "balls"},
	{"trainer", "Bats un Dresseur sur la carte.", 1, "berry"},
	{"find", "Trouve un objet caché sur la carte.", 1, "balls"},
	{"feed", "Donne une baie à ton partenaire.", 1, "superball"},
	{"arcade", "Joue à un mini-jeu.", 1, "berry"},
	{"tower", "Monte un étage de la Tour de Combat.", 1, "balls"},
	{"fish", "Pêche un Pokémon avec ta canne.", 1, "superball"},
	{"book", "Lis ton livre jusqu'au bout.", 1, "berry"},
	{"record", "Bats un record dans un mini-jeu.", 1, "balls"},
	{"level", "Atteins le niveau trois dans un mini-jeu.", 1, "berry"},
	{"tera", "Téracristallise ton partenaire contre un Dresseur.", 1, "superball"},
	{"stars5", "Gagne cinq étoiles sur une route.", 1, "superball"},
	{"flawless", "Gagne un combat sans une seule erreur.", 1, "balls"},
}

// questLevel is the mini-game level the "level" mission asks for.
const questLevel = 3

// questPossible reports whether a mission can be done in a world with this
// save today, so its day is never held open by one that cannot (fishing
// without the rod). Called under the store's lock: st and s.cur only, never
// s.store.
func (s *Server) questPossible(id, world string, st progress.State) bool {
	games := map[string]bool{}
	for _, g := range s.cur.GamesOpen(st) {
		if curriculum.MathGame(g) == (world == progress.WorldCalcul) {
			games[g] = true
		}
	}
	if world == progress.WorldCalcul {
		open := s.cur.MathOpen(st) // Tower, trainers, hidden objects
		wild := s.cur.MathWild(st)
		switch id {
		case "catch", "fish":
			for _, p := range s.cur.Arcade {
				if wild[p.ID] && p.Water == (id == "fish") && (id == "catch" || s.cur.HasRod(st)) {
					return true
				}
			}
			return false
		case "words", "book": // reading only
			return false
		case "arcade", "record", "level":
			return len(games) > 0
		case "trainer", "tera", "tower", "find":
			return open
		}
		return true
	}
	open := s.cur.LastDone(st) >= 0 // Tower, trainers, grass, games
	switch id {
	case "catch":
		return open && len(s.cur.WildPool(s.cur.LastDone(st))) > 0
	case "fish":
		return s.cur.HasRod(st)
	case "book":
		return games["livre"]
	case "arcade", "record", "level":
		return open && len(games) > 0
	case "trainer", "tera", "tower", "find":
		return open
	}
	return true
}

// lessonQuest is the daily limit's mission id; its progress is the world's
// lessons of the day.
const lessonQuest = "lessons"

// questsFor shuffles the missions possible in a world today, the same all
// day: the ones on screen are a prefix of it (progress.State.ActiveQuestsIn).
func (s *Server) questsFor(day, world string, st progress.State) []string {
	h := fnv.New64a()
	h.Write([]byte(day + ":" + world))
	rng := rand.New(rand.NewPCG(h.Sum64(), 0x9e57))
	ids := make([]string, len(questDefs))
	for i, q := range questDefs {
		ids[i] = q.ID
	}
	rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	var out []string
	for _, id := range ids {
		if s.questPossible(id, world, st) {
			out = append(out, id)
		}
	}
	return out
}

func questDefOf(id string) (questDef, bool) {
	for _, q := range questDefs {
		if q.ID == id {
			return q, true
		}
	}
	return questDef{}, false
}

type questView struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Audio    string `json:"audio"`
	Goal     int    `json:"goal"`
	Progress int    `json:"progress"`
	Done     bool   `json:"done"`
	Reward   string `json:"reward"`
}

// questViews are a world's missions of the day.
func (s *Server) questViews(world string) []questView {
	s.store.Roll(time.Now(), s.questsFor)
	st := s.store.Snapshot()
	var out []questView
	// The daily limit's lessons come first: the parent's objective of the day.
	if st.Settings.DailyLimit {
		goal, done := st.Settings.DailyGoalIn(world), st.LessonsDoneIn(world, time.Now())
		text := curriculum.LessonQuestPhrases[min(goal, len(curriculum.LessonQuestPhrases))-1]
		out = append(out, questView{
			ID: lessonQuest, Text: text, Audio: speech.URL(text, speech.StyleNormal),
			// Done also without the claim: lessons counted before the limit was on.
			Goal: goal, Progress: done,
			Done: st.Today.ClaimedIn(world, lessonQuest) || done >= goal, Reward: "balls",
		})
	}
	for _, id := range st.ActiveQuestsIn(world) {
		q, ok := questDefOf(id)
		if !ok {
			continue
		}
		out = append(out, questView{
			ID: q.ID, Text: q.Text, Audio: speech.URL(q.Text, speech.StyleNormal),
			Goal: q.Goal, Progress: min(q.Goal, st.Today.ProgressIn(world, q.ID)),
			Done: st.Today.ClaimedIn(world, q.ID), Reward: q.Reward,
		})
	}
	return out
}

// progress counts an event of a world towards its missions of the day and
// pays out every mission it completes; the result is what to celebrate on
// screen.
func (s *Server) progress(world, kind string, n int) []questView {
	if n <= 0 || s.store.Snapshot().Partner == nil {
		return nil
	}
	s.store.Count(world, kind, n, time.Now(), s.questsFor)
	var done []questView
	for _, q := range s.questViews(world) {
		// Claim, not Done, says whether it was paid: the lessons mission shows
		// done as soon as the count is reached.
		if q.ID != kind || q.Progress < q.Goal {
			continue
		}
		if !s.store.Claim(world, q.ID) {
			continue
		}
		s.give(q.Reward)
		s.store.TrainerGain(missionTrainerXP)
		q.Done = true
		done = append(done, q)
	}
	return done
}

// progressBoth counts an event that belongs to no world (feeding the
// partner) in both.
func (s *Server) progressBoth(kind string, n int) []questView {
	return append(s.progress(progress.WorldLecture, kind, n), s.progress(progress.WorldCalcul, kind, n)...)
}

// give pays one reward: two Poké Balls, a berry or a Super Ball.
func (s *Server) give(reward string) {
	switch reward {
	case "balls":
		s.store.AddBalls(2)
	default:
		s.store.AddItem(reward, 1)
	}
}

/* ------------------------------------------------------- hidden objects --- */

// regionWorld is the world of a region number: the calcul ones sit after
// curriculum.MathRegionBase.
func regionWorld(region int) string {
	if region >= curriculum.MathRegionBase {
		return progress.WorldCalcul
	}
	return progress.WorldLecture
}

// objectsPerRegion is how many sparkles each region's map shows a day.
const objectsPerRegion = 2

type findReward struct {
	Kind  string    `json:"kind"` // balls | superball | candy | berry | stone
	Count int       `json:"count"`
	Line  voiceLine `json:"line"`
	// A stone's name and picture (kind "stone").
	Name  string `json:"name,omitempty"`
	Emoji string `json:"emoji,omitempty"`
}

func (s *Server) handleFind(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Region int    `json:"region"`
		Spot   string `json:"spot"` // "x,y" on the landscape map
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Spot == "" {
		http.Error(w, "corps invalide", http.StatusBadRequest)
		return
	}
	now := time.Now()
	s.store.Roll(now, s.questsFor)
	st := s.store.Snapshot()
	prefix := fmt.Sprintf("%d:", req.Region)
	n := 0
	for _, f := range st.Today.Found {
		if strings.HasPrefix(f, prefix) {
			n++
		}
	}
	if n >= objectsPerRegion || !s.store.Pick(prefix+req.Spot, now, s.questsFor) {
		http.Error(w, "déjà ramassé", http.StatusConflict)
		return
	}
	var rw findReward
	var ev *partnerEvent
	// One object in eight is an evolution stone, while one is still of use;
	// the others keep their usual odds.
	if rand.Float64() < stoneChance {
		if stone, ok := s.cur.Stone(s.stoneToFind(st)); ok {
			s.store.AddItem(stone.ID, 1)
			rw = findReward{Kind: "stone", Count: 1, Name: stone.Name, Emoji: stone.Emoji,
				Line: s.line(curriculum.FoundStone, curriculum.FoundStone)}
		}
	}
	switch roll := rand.Float64(); {
	case rw.Kind != "":
	case roll < 0.40:
		rw = findReward{Kind: "balls", Count: 1 + rand.IntN(2)}
		s.store.AddBalls(rw.Count)
		rw.Line = s.line(curriculum.FoundBalls, curriculum.FoundBalls)
	case roll < 0.65:
		rw = findReward{Kind: "superball", Count: 1}
		s.store.AddItem("superball", 1)
		rw.Line = s.line(curriculum.FoundSuperBall, curriculum.FoundSuperBall)
	case roll < 0.85:
		rw = findReward{Kind: "candy", Count: 1}
		ev = s.award(candyXP)
		rw.Line = s.line(curriculum.FoundCandy, curriculum.FoundCandy)
	default:
		rw = findReward{Kind: "berry", Count: 1}
		s.store.AddItem("berry", 1)
		rw.Line = s.line(curriculum.FoundBerry, curriculum.FoundBerry)
	}
	done := s.progress(regionWorld(req.Region), "find", 1)
	tev, m := s.settle()
	s.save()
	writeJSON(w, http.StatusOK, map[string]any{"reward": rw, "partner_event": ev, "quests_done": done,
		"trainer_event": tev, "milestone": milestoneLine(s, m), "state": s.state()})
}

const (
	stoneChance = 0.125
	candyXP     = 30
	berryXP     = 15
	trainerXP   = 20
)

/* ---------------------------------------------------------------- feed --- */

func (s *Server) handleFeed(w http.ResponseWriter, r *http.Request) {
	if !s.store.Feed(time.Now(), s.questsFor) {
		http.Error(w, "pas de baie, ou déjà nourri aujourd'hui", http.StatusConflict)
		return
	}
	ev := s.award(berryXP)
	done := s.progressBoth("feed", 1)
	tev, m := s.settle()
	s.save()
	writeJSON(w, http.StatusOK, map[string]any{"partner_event": ev, "quests_done": done,
		"trainer_event": tev, "milestone": milestoneLine(s, m), "state": s.state()})
}
