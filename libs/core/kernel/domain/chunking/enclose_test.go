package chunking

import "testing"

func TestEnclosureAtSharedBoundaryAndOverlappingStarts(t *testing.T) {
	large := []Chunk{{Start: 0, Length: 10}, {Start: 10, Length: 10}}
	got := enclose(large, []Chunk{{Start: 8, Length: 4}, {Start: 10, Length: 10}})
	if len(got[0].Small) != 0 || len(got[1].Small) != 2 {
		t.Errorf("shared boundary = %+v, want both in second chunk", got)
	}
	large = []Chunk{{Start: 0, Length: 14}, {Start: 5, Length: 15}, {Start: 6, Length: 20}}
	got = enclose(large, []Chunk{{Start: 5, Length: 15}})
	if len(got[0].Small) != 0 || len(got[1].Small) != 1 || len(got[2].Small) != 0 {
		t.Errorf("overlap = %+v, want exact enclosing chunk", got)
	}
}

// A large chunk containing only part of a small one yields a hit near its end
// with nothing after it. Where another large chunk contains the whole small
// chunk, that is the one shown to the user.
func TestASmallChunkGoesBelowTheLargeOneContainingItWhole(t *testing.T) {
	large := []Chunk{
		{Start: 0, Length: 2372},
		{Start: 1887, Length: 1417},
	}
	small := []Chunk{{Start: 1887, Length: 626}}

	target := enclose(large, small)
	if len(target[0].Small) != 0 {
		t.Errorf("it went under the chunk that cuts it off: %v", target[0].Small)
	}
	if len(target[1].Small) != 1 || target[1].Small[0].Start != 1887 {
		t.Errorf("it did not go under the chunk holding it whole: %v", target[1].Small)
	}
}

// Where no large chunk holds the whole of it, the middle decides, as it always
// did.
func TestASmallChunkNoLargeOneContainsWhole(t *testing.T) {
	large := []Chunk{
		{Start: 0, Length: 100},
		{Start: 60, Length: 100},
	}
	small := []Chunk{{Start: 50, Length: 80}}

	target := enclose(large, small)
	if len(target[0].Small) != 1 {
		t.Errorf("the middle at 90 did not put it under the first: %v", target)
	}
}

// A small chunk lying before the first large chunk belongs to none, and the
// ones after it still go under the large chunk holding them.
func TestASmallChunkBeforeEveryLargeOneDoesNotHideTheNext(t *testing.T) {
	large := []Chunk{{Start: 100, Length: 50}}
	small := []Chunk{{Start: 0, Length: 10}, {Start: 110, Length: 10}}

	target := enclose(large, small)
	if len(target[0].Small) != 1 || target[0].Small[0].Start != 110 {
		t.Errorf("the chunk at 110 did not go under the large chunk: %v", target[0].Small)
	}
}

func TestASmallChunkOutsideEveryLargeOneIsDropped(t *testing.T) {
	large := []Chunk{{Start: 10, Length: 20}, {Start: 25, Length: 20}}
	small := []Chunk{{Start: 0, Length: 4}, {Start: 12, Length: 6}, {Start: 28, Length: 8}, {Start: 60, Length: 4}}

	enclosed := enclose(large, small)
	if len(enclosed[0].Small) != 1 || enclosed[0].Small[0].Start != 12 {
		t.Errorf("the first large chunk has %+v, want the small chunk at 12", enclosed[0].Small)
	}
	if len(enclosed[1].Small) != 1 || enclosed[1].Small[0].Start != 28 {
		t.Errorf("the second large chunk has %+v, want the small chunk at 28", enclosed[1].Small)
	}
}
