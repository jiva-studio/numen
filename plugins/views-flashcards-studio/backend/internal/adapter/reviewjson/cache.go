package reviewjson

import (
	"encoding/json"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

type tallyRecord struct {
	Answered int `json:"answered"`
	Again    int `json:"again"`
	Hard     int `json:"hard"`
	Good     int `json:"good"`
	Easy     int `json:"easy"`
}

type runRecord struct {
	Name string                 `json:"name"`
	Size int                    `json:"size"`
	Days map[string]tallyRecord `json:"days"`
	IDs  []string               `json:"ids"`
}

type countsRecord struct {
	V    int         `json:"v"`
	Day  string      `json:"day"`
	Runs []runRecord `json:"runs"`
}

type fileRecord struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

type scheduleRecord struct {
	Card       string  `json:"card"`
	Template   string  `json:"template"`
	Due        string  `json:"due"`
	Last       string  `json:"last"`
	Reps       int     `json:"reps"`
	Lapses     int     `json:"lapses"`
	Stability  float64 `json:"stability"`
	Difficulty float64 `json:"difficulty"`
	Phase      uint8   `json:"phase"`
}

type schedulesRecord struct {
	V           int              `json:"v"`
	By          string           `json:"by"`
	Files       []fileRecord     `json:"files"`
	ReviewCards []scheduleRecord `json:"templates"`
}

// DecodeCounts reads a cache of the counted days.
func (Codec) DecodeCounts(raw []byte) (review.CountsCache, error) {
	var stored countsRecord
	if err := json.Unmarshal(raw, &stored); err != nil {
		return review.CountsCache{}, err
	}
	return buildCounts(stored), nil
}

// EncodeCounts returns the cache of the counted days as it is kept.
func (Codec) EncodeCounts(cache review.CountsCache) ([]byte, error) {
	return json.Marshal(buildCountsRecord(cache))
}

// DecodeSchedules reads a cache of the schedules.
func (Codec) DecodeSchedules(raw []byte) (review.SchedulesCache, error) {
	var stored schedulesRecord
	if err := json.Unmarshal(raw, &stored); err != nil {
		return review.SchedulesCache{}, err
	}
	return review.SchedulesCache{
		V: stored.V, By: stored.By,
		Files:       convert(stored.Files, func(one fileRecord) review.FileCache { return review.FileCache(one) }),
		ReviewCards: convert(stored.ReviewCards, func(one scheduleRecord) review.ScheduleCache { return review.ScheduleCache(one) }),
	}, nil
}

// EncodeSchedules returns the cache of the schedules as it is kept.
func (Codec) EncodeSchedules(cache review.SchedulesCache) ([]byte, error) {
	return json.Marshal(schedulesRecord{
		V: cache.V, By: cache.By,
		Files:       convert(cache.Files, func(one review.FileCache) fileRecord { return fileRecord(one) }),
		ReviewCards: convert(cache.ReviewCards, func(one review.ScheduleCache) scheduleRecord { return scheduleRecord(one) }),
	})
}

func buildCounts(stored countsRecord) review.CountsCache {
	return review.CountsCache{
		V: stored.V, Day: stored.Day,
		Runs: convert(stored.Runs, func(one runRecord) review.RunCache {
			days := make(map[string]review.Tally, len(one.Days))
			for name, tally := range one.Days {
				days[name] = review.Tally(tally)
			}
			if one.Days == nil {
				days = nil
			}
			return review.RunCache{Name: one.Name, Size: one.Size, Days: days, IDs: one.IDs}
		}),
	}
}

func buildCountsRecord(cache review.CountsCache) countsRecord {
	return countsRecord{
		V: cache.V, Day: cache.Day,
		Runs: convert(cache.Runs, func(one review.RunCache) runRecord {
			days := make(map[string]tallyRecord, len(one.Days))
			for name, tally := range one.Days {
				days[name] = tallyRecord(tally)
			}
			if one.Days == nil {
				days = nil
			}
			return runRecord{Name: one.Name, Size: one.Size, Days: days, IDs: one.IDs}
		}),
	}
}

func convert[From, To any](list []From, build func(From) To) []To {
	if list == nil {
		return nil
	}
	out := make([]To, len(list))
	for i, one := range list {
		out[i] = build(one)
	}
	return out
}
