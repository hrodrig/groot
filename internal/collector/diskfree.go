package collector

import "math"

// clampUint64ToInt64 converts a filesystem size into int64 without wrapping.
func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// statUint64 converts a statfs counter to uint64. Signed counters that are
// negative are treated as zero so a later multiply cannot wrap. The field
// types differ by OS (Linux Bsize is int64; Darwin Bsize is uint32).
func statUint64(v any) uint64 {
	switch n := v.(type) {
	case uint64:
		return n
	case uint:
		return uint64(n)
	case uint32:
		return uint64(n)
	case uint16:
		return uint64(n)
	case uint8:
		return uint64(n)
	case int64:
		if n < 0 {
			return 0
		}
		return uint64(n) // #nosec G115 -- negative values return above
	case int32:
		if n < 0 {
			return 0
		}
		return uint64(n) // #nosec G115 -- negative values return above
	case int:
		if n < 0 {
			return 0
		}
		return uint64(n) // #nosec G115 -- negative values return above
	default:
		return 0
	}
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
