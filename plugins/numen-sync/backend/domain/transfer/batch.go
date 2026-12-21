package transfer

// SplitBatches splits files into the batches they are committed in, in their order: up to size files that come with their
// Content in one batch, and a file read in ranges alone.
func SplitBatches(files []File, size int) [][]File {
	var batches [][]File
	var small []File
	for _, file := range files {
		if file.Stat == nil {
			small = append(small, file)
			if len(small) == size {
				batches, small = append(batches, small), nil
			}
			continue
		}
		if len(small) > 0 {
			batches, small = append(batches, small), nil
		}
		batches = append(batches, []File{file})
	}
	if len(small) > 0 {
		batches = append(batches, small)
	}
	return batches
}

// IsBig reports whether the batch is one file read in ranges.
func IsBig(batch []File) bool { return len(batch) == 1 && batch[0].Stat != nil }
