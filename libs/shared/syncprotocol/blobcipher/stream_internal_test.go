package blobcipher

import "testing"

func TestGetStoredSize(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name          string
		payloadLength int
		chunkSize     int
		want          int
	}{
		{
			name:          "single chunk smaller than chunkSize",
			payloadLength: 10,
			chunkSize:     1 << 16,
			want:          headerSize + 4096 + tagSize,
		},
		{
			name:          "exact multiple of chunkSize",
			payloadLength: 4088,
			chunkSize:     4096,
			want:          headerSize + 4096 + tagSize,
		},
		{
			name:          "remainder of 1 requires ceiling division",
			payloadLength: 4089,
			chunkSize:     8191,
			want:          headerSize + 8192 + 2*tagSize,
		},
		{
			name:          "non-multiple requires ceiling division",
			payloadLength: 5000,
			chunkSize:     3000,
			want:          headerSize + 8192 + 3*tagSize,
		},
		{
			name:          "multi-chunk mebibyte payload",
			payloadLength: 2*mebibyte + 1,
			chunkSize:     mebibyte,
			want:          headerSize + 3*mebibyte + 3*tagSize,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := getStoredSize(tc.payloadLength, tc.chunkSize); got != tc.want {
				t.Errorf("getStoredSize(%d, %d) = %d, want %d", tc.payloadLength, tc.chunkSize, got, tc.want)
			}
		})
	}
}
