// Package floorrecords keeps the records of the floors as JSON files in the plugin's folder of the
// store of a vault.
package floorrecords

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/domain/calibration"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

// storeRecords keeps two JSON files for each recipe in the plugin's folder of the vault's store: the floor the person
// set, which the manifest declares as data of the vault, and the measurement, which belongs to the device.
type storeRecords struct {
	store relevance.Folder
}

// New returns the records kept in the store folder.
func New(store relevance.Folder) relevance.Records {
	return storeRecords{store: store}
}

// manualFile is the shape of the file of a manual floor. The file is absent in automatic mode.
type manualFile struct {
	Recipe string  `json:"recipe"`
	Floor  float64 `json:"floor"`
}

// measurementFile is the shape of the file of a measurement. Time is in seconds since the epoch.
type measurementFile struct {
	Recipe      string          `json:"recipe"`
	Calibration calibrationFile `json:"calibration"`
}

type calibrationFile struct {
	Floor        float64 `json:"floor"`
	Median       float64 `json:"median"`
	Spread       float64 `json:"spread"`
	Histogram    []int   `json:"histogram"`
	QueryCount   int     `json:"queryCount"`
	ChunkCount   int     `json:"chunkCount"`
	CalibratedAt int64   `json:"calibratedAt"`
}

func getManualName(recipe string) string { return "manual-" + getDigest(recipe) + ".json" }

func getMeasurementName(recipe string) string { return "floor-" + getDigest(recipe) + ".json" }

func getDigest(recipe string) string {
	sum := sha256.Sum256([]byte(recipe))
	return hex.EncodeToString(sum[:8])
}

func (r storeRecords) Read(ctx context.Context, recipe string) (relevance.Record, bool, error) {
	manual, isManual, err := readManualFloor(ctx, r.store, recipe)
	if err != nil {
		return relevance.Record{}, false, err
	}
	measured, isMeasured, err := readFile[measurementFile](ctx, r.store, getMeasurementName(recipe))
	if err != nil {
		return relevance.Record{}, false, err
	}
	isMeasured = isMeasured && measured.Recipe == recipe
	if !isManual && !isMeasured {
		return relevance.Record{}, false, nil
	}
	record := relevance.Record{Recipe: recipe, IsManual: isManual, ManualFloor: manual.Floor, Calibration: nil}
	if isMeasured {
		c := measured.Calibration
		record.Calibration = &calibration.Calibration{
			Floor: c.Floor, Median: c.Median, Spread: c.Spread, Histogram: c.Histogram,
			QueryCount: c.QueryCount, ChunkCount: c.ChunkCount,
			CalibratedTime: time.Unix(c.CalibratedAt, 0).UTC(),
		}
	}
	return record, true, nil
}

func readManualFloor(ctx context.Context, store relevance.Folder, recipe string) (manualFile, bool, error) {
	manual, isThere, err := readFile[manualFile](ctx, store, getManualName(recipe))
	if err != nil || !isThere || manual.Recipe != recipe {
		return manualFile{}, false, err
	}
	return manual, true, nil
}

func readFile[T any](ctx context.Context, store relevance.Folder, name string) (T, bool, error) {
	var file T
	raw, err := store.Read(ctx, name)
	if errors.Is(err, host.ErrNotExist) {
		return file, false, nil
	}
	if err != nil {
		return file, false, fmt.Errorf("read the record of the floor: %w", err)
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return file, false, fmt.Errorf("decode the record of the floor: %w", err)
	}
	return file, true, nil
}

func (r storeRecords) Write(ctx context.Context, record relevance.Record) error {
	if err := r.writeManualFloor(ctx, record); err != nil {
		return err
	}
	c := record.Calibration
	if c == nil {
		return nil
	}
	return writeFile(ctx, r.store, getMeasurementName(record.Recipe), measurementFile{
		Recipe: record.Recipe,
		Calibration: calibrationFile{
			Floor: c.Floor, Median: c.Median, Spread: c.Spread, Histogram: c.Histogram,
			QueryCount: c.QueryCount, ChunkCount: c.ChunkCount, CalibratedAt: c.CalibratedTime.Unix(),
		},
	})
}

func (r storeRecords) writeManualFloor(ctx context.Context, record relevance.Record) error {
	name := getManualName(record.Recipe)
	if !record.IsManual {
		if err := r.store.Delete(ctx, name); err != nil && !errors.Is(err, host.ErrNotExist) {
			return fmt.Errorf("delete the manual floor: %w", err)
		}
		return nil
	}
	// Another write of the same floor would make it newer than the change of another device.
	wanted := manualFile{Recipe: record.Recipe, Floor: record.ManualFloor}
	if kept, isKept, err := readManualFloor(ctx, r.store, record.Recipe); err == nil && isKept && kept == wanted {
		return nil
	}
	return writeFile(ctx, r.store, name, wanted)
}

func writeFile(ctx context.Context, store relevance.Folder, name string, file any) error {
	raw, err := json.Marshal(file)
	if err != nil {
		return fmt.Errorf("encode the record of the floor: %w", err)
	}
	if err := store.Write(ctx, name, raw); err != nil {
		return fmt.Errorf("write the record of the floor: %w", err)
	}
	return nil
}
