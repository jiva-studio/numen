package review

// CountsCache is the cache of the counted days, kept by run. It spares a reading of the answers.
// Day is the mark of the day the answers were counted under: a run falls on other days once the
// day start or the zone changes.
type CountsCache struct {
	V    int
	Day  string
	Runs []RunCache
}

// RunCache is what was counted from one run file of the answers.
type RunCache struct {
	Name string
	Size int
	Days map[string]Tally
	IDs  []string
}

// SchedulesCache is the cache of the schedules, kept with the runs it was worked out from.
type SchedulesCache struct {
	V           int
	By          string
	Files       []FileCache
	ReviewCards []ScheduleCache
}

// FileCache is a run file a schedule cache was worked out from.
type FileCache struct {
	Name string
	Size int
}

// ScheduleCache is where the answers left one review card.
type ScheduleCache struct {
	Card       string
	Template   string
	Due        string
	Last       string
	Reps       int
	Lapses     int
	Stability  float64
	Difficulty float64
	Phase      uint8
}
