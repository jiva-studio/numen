package signal

import "testing"

func TestGetMillis(t *testing.T) {
	for _, tc := range []struct {
		count, rate, want int
	}{
		{0, 16000, 0},
		{16000, 16000, 1000},
		{8000, 16000, 500},
		{16000, 0, 0},
		{16000, -1, 0},
	} {
		if got := GetMillis(tc.count, tc.rate); got != tc.want {
			t.Errorf("GetMillis(%d, %d) = %d, want %d", tc.count, tc.rate, got, tc.want)
		}
	}
}
