package progress

import (
	"path/filepath"
	"testing"
	"time"
)

// Calcul follows reading's rules until it is given its own; from then on the
// two are set apart.
func TestCalculRulesAreItsOwnOnceSet(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	s.UpdateSettings(3, false, 4)
	if got := s.Snapshot().Settings.Rules(WorldCalcul); got != (WorldRules{MinStars: 3, BattleLives: 4}) {
		t.Fatalf("calcul before its own rules: %+v", got)
	}
	s.UpdateRules(WorldCalcul, 1, true, -1)
	s.UpdateSettings(5, false, 2)
	st := s.Snapshot().Settings
	if got := st.Rules(WorldCalcul); got != (WorldRules{MinStars: 1, FreePlay: true, BattleLives: -1}) {
		t.Errorf("calcul rules: %+v", got)
	}
	if got := st.Rules(WorldLecture); got != (WorldRules{MinStars: 5, BattleLives: 2}) {
		t.Errorf("reading rules: %+v", got)
	}
	// An episode's own threshold wins in either world.
	s.SetEpisodeStars("c01", 4)
	if got := s.Snapshot().Settings.MinStarsIn(WorldCalcul, "c01"); got != 4 {
		t.Errorf("c01 threshold %d", got)
	}
	if got := s.Snapshot().Settings.MinStarsIn(WorldCalcul, "c02"); got != 1 {
		t.Errorf("c02 threshold %d", got)
	}
}

// Under the limit each world has its own objectives of the day: its lessons,
// its missions, its end of day.
func TestEachWorldHasItsDay(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	quests := func(day, world string, st State) []string {
		if world == WorldCalcul {
			return []string{"tower", "feed"}
		}
		return []string{"catch", "feed"}
	}
	s.SetDailyLimit(true)
	s.SetDailyGoals(WorldLecture, 2, 2)
	s.SetDailyGoals(WorldCalcul, 1, 3)
	st := s.Snapshot()
	if st.Settings.DailyGoalIn(WorldCalcul) != 1 || st.Settings.DailyObjectivesIn(WorldCalcul) != 3 || st.Settings.DailyObjectivesIn(WorldLecture) != 2 {
		t.Fatalf("settings %+v", st.Settings)
	}
	s.AddLesson(WorldLecture, now, quests)
	s.AddLesson(WorldLecture, now, quests)
	s.AddLesson(WorldLecture, now, quests) // a third is not a calcul one
	st = s.Snapshot()
	if !st.LessonsOverIn(WorldLecture, now) || st.LessonsOverIn(WorldCalcul, now) || st.LessonsDoneIn(WorldLecture, now) != 2 {
		t.Fatal("reading lessons close reading only")
	}
	if got := st.ActiveQuestsIn(WorldCalcul); len(got) != 2 || got[0] != "tower" {
		t.Fatalf("calcul missions %v", got)
	}
	// A mission counted and claimed in one world is not the other's.
	s.Count(WorldLecture, "catch", 2, now, quests)
	s.Claim(WorldLecture, "catch")
	st = s.Snapshot()
	if !st.DayOverIn(WorldLecture, now) || st.Today.ProgressIn(WorldCalcul, "catch") != 0 || st.Today.ClaimedIn(WorldCalcul, "catch") {
		t.Fatal("reading's day is over, on its own counters")
	}
	if st.DayOverIn(WorldCalcul, now) || st.DayOver(now) {
		t.Fatal("reading's day closed calcul's")
	}
	s.AddLesson(WorldCalcul, now, quests)
	s.Claim(WorldCalcul, "tower")
	s.Claim(WorldCalcul, "feed")
	if st := s.Snapshot(); !st.DayOverIn(WorldCalcul, now) || !st.DayOver(now) {
		t.Fatal("both worlds done: the day is over")
	}
	// Each world is 1–5 lessons; 0 is the default, out of range keeps the setting.
	s.SetDailyGoals(WorldCalcul, 6, 9)
	if st := s.Snapshot(); st.Settings.DailyGoalIn(WorldCalcul) != 1 || st.Settings.DailyObjectivesIn(WorldCalcul) != 3 {
		t.Fatal("out of range accepted")
	}
	if got := (Settings{}).DailyGoalIn(WorldCalcul); got != DefaultDailyLessons {
		t.Fatalf("calcul default %d", got)
	}
}

// The day log keeps calcul's share of the play time.
func TestPlayTimeByWorld(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.LogSession(120000, WorldLecture, now)
	s.LogSession(60000, WorldCalcul, now)
	d := s.Snapshot().Days[now.Format("2006-01-02")]
	if d.PlayMS != 180000 || d.Sessions != 2 || d.CalculMS != 60000 || d.CalculSessions != 1 {
		t.Errorf("day %+v", d)
	}
}
