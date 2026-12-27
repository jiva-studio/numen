package plugins

import (
	"context"
	"fmt"
	"testing"
)

const relevancePlugin = "tools-search-relevance"

type searchFloor struct {
	Floor       float64 `json:"floor"`
	Source      string  `json:"source"`
	Calibration struct {
		QueryCount   int   `json:"queryCount"`
		ChunkCount   int   `json:"chunkCount"`
		CalibratedAt int64 `json:"calibratedAt"`
	} `json:"calibration"`
}

func TestMeasuredSearchFloorIsTheSameAfterARestart(t *testing.T) {
	// The plugin measures a vault of at least 20 titles and 50 passages.
	const count = 50
	notes := map[string]string{}
	for number := range count {
		notes[fmt.Sprintf("Bed %02d.md", number)] = fmt.Sprintf("Bed number %d has rows of beans along the southern wall of the garden.\n", number)
	}
	c := startCore(t, notes, map[string]map[string]any{relevancePlugin: nil, embeddingsPlugin: nil, llmConnectionsPlugin: nil})
	c.connectEmbeddings(t, startEmbeddingServer(t))

	var measured searchFloor
	waitFor(t, "a measured floor", func(ctx context.Context) error {
		var err error
		measured, err = c.getSearchFloor(ctx)
		if err != nil {
			return err
		}
		if measured.Source != "calibrated" {
			return fmt.Errorf("the floor is %+v", measured)
		}
		return nil
	})
	if measured.Calibration.QueryCount != count || measured.Calibration.ChunkCount != count {
		t.Errorf("the floor was measured over %+v, want %d titles and %d passages", measured.Calibration, count, count)
	}

	c.restart(t)

	kept, err := c.getSearchFloor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if kept != measured {
		t.Errorf("after a restart the floor is %+v, want %+v", kept, measured)
	}
}

func (c *core) getSearchFloor(ctx context.Context) (searchFloor, error) {
	var floor searchFloor
	err := c.call(ctx, "md.numen.tools.search.relevance/GetFloor", struct{}{}, &floor)
	return floor, err
}
