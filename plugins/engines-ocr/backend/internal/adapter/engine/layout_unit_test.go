package engine

import (
	"image"
	"image/color"
	"slices"
	"testing"

	ort "github.com/getcharzp/onnxruntime_purego"
)

func TestLayoutPureHelpers(t *testing.T) {
	l := &Layout{
		labels:  []string{"text", "doc_title"},
		minimum: 0.5,
		overlap: 0.5,
	}

	// Empty image returns nil without touching the ONNX session.
	regions, err := l.FindRegions(image.NewRGBA(image.Rectangle{}))
	if err != nil || regions != nil {
		t.Fatalf("FindRegions(empty) = %v, %v; want nil, nil", regions, err)
	}

	bounds := image.Rect(0, 0, 200, 300)
	data := []float32{
		// class out of range (negative)
		-1, 0.9, 10, 10, 50, 50, 0,
		// class out of range (>= len)
		5, 0.9, 10, 10, 50, 50, 1,
		// score below minimum
		0, 0.2, 10, 10, 50, 50, 2,
		// rect outside bounds (empty after intersect)
		0, 0.9, 250, 350, 300, 400, 3,
		// valid region with inverted coordinates (Canon normalizes it)
		1, 0.85, 100, 120, 20, 40, 7,
		// valid region clipped to bounds
		0, 0.75, 150, 200, 250, 350, 8,
	}
	got := l.collectRegions(data, bounds)
	if len(got) != 2 {
		t.Fatalf("collectRegions count = %d (%+v), want 2", len(got), got)
	}
	if got[0].Label != "doc_title" || got[0].Rect != image.Rect(20, 40, 100, 120) || got[0].Order != 7 {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Label != "text" || got[1].Rect != image.Rect(150, 200, 200, 300) || got[1].Order != 8 {
		t.Fatalf("got[1] = %+v", got[1])
	}

	// getPlanes scales and normalizes RGB into 3 contiguous planes and reuses buffers.
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	planes := l.getPlanes(img)
	planeSize := layoutSide * layoutSide
	if len(planes) != 3*planeSize {
		t.Fatalf("len(planes) = %d, want %d", len(planes), 3*planeSize)
	}
	if planes[0] != 1 || planes[planeSize] != 0 || planes[2*planeSize] != 0 {
		t.Fatalf("first pixel planes = (%v, %v, %v), want (1, 0, 0)", planes[0], planes[planeSize], planes[2*planeSize])
	}
	// Second call reuses already allocated buffers.
	planes2 := l.getPlanes(img)
	if len(planes2) != 3*planeSize {
		t.Fatalf("second len(planes) = %d, want %d", len(planes2), 3*planeSize)
	}

	names := getNames(map[string]*ort.Value{"a": nil, "b": nil})
	slices.Sort(names)
	if !slices.Equal(names, []string{"a", "b"}) {
		t.Fatalf("getNames = %v, want [a b]", names)
	}
}
