package collector

import "math"

// clampUint64ToInt64 converts a filesystem size into int64 without wrapping.
func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// mulBytes multiplies a block count by a block size and clamps to MaxInt64.
func mulBytes(blocks, size uint64) int64 {
	if size == 0 || blocks == 0 {
		return 0
	}
	if blocks > math.MaxInt64/size {
		return math.MaxInt64
	}
	return clampUint64ToInt64(blocks * size)
}
