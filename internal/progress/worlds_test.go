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

// Under the limit each world closes on its own lessons, and the lessons
// mission wants both.
func TestEachWorldHasItsLessonsOfTheDay(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "p.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.SetDailyLimit(true, 2, 1)
	s.SetCalculLessons(1)
	if got := s.Snapshot().Settings.DailyTotal(); got != 3 {
		t.Fatalf("total %d lessons", got)
	}
	s.AddLesson(WorldLecture, now, nil)
	s.AddLesson(WorldLecture, now, nil)
	st := s.Snapshot()
	if !st.LessonsOverIn(WorldLecture, now) || st.LessonsOverIn(WorldCalcul, now) || st.LessonsOver(now) {
		t.Fatal("two reading lessons close reading only")
	}
	// A third reading lesson (played before the limit, say) is not a calcul one.
	s.AddLesson(WorldLecture, now, nil)
	if st := s.Snapshot(); st.LessonsDone(now) != 2 || st.LessonsOver(now) {
		t.Fatalf("lessons done %d", st.LessonsDone(now))
	}
	s.AddLesson(WorldCalcul, now, nil)
	st = s.Snapshot()
	if !st.LessonsOverIn(WorldCalcul, now) || !st.LessonsOver(now) || !st.DayOver(now) {
		t.Fatal("the calcul lesson completes the day's lessons")
	}

	// Calcul at 0: no objective, and never closed by its lessons.
	s.SetCalculLessons(0)
	st = s.Snapshot()
	if st.Settings.DailyTotal() != 2 || st.LessonsOverIn(WorldCalcul, now) || !st.LessonsOver(now) {
		t.Fatal("calcul at 0 is open and out of the objective")
	}
	// Five lessons a day at most: reading first.
	s.SetDailyLimit(true, 4, 1)
	s.SetCalculLessons(5)
	if got := s.Snapshot().Settings.DailyGoalIn(WorldCalcul); got != 1 {
		t.Errorf("calcul gets %d of the five", got)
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
