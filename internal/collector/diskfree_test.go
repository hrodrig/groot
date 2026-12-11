package collector

import (
	"math"
	"testing"
)

func TestClampUint64ToInt64(t *testing.T) {
	if got := clampUint64ToInt64(42); got != 42 {
		t.Fatalf("got %d", got)
	}
	if got := clampUint64ToInt64(math.MaxInt64); got != math.MaxInt64 {
		t.Fatalf("max: %d", got)
	}
	if got := clampUint64ToInt64(uint64(math.MaxInt64) + 1); got != math.MaxInt64 {
		t.Fatalf("overflow clamp: %d", got)
	}
}

func TestMulBytes(t *testing.T) {
	if got := mulBytes(0, 4096); got != 0 {
		t.Fatalf("zero blocks: %d", got)
	}
	if got := mulBytes(10, 0); got != 0 {
		t.Fatalf("zero size: %d", got)
	}
	if got := mulBytes(2, 512); got != 1024 {
		t.Fatalf("product: %d", got)
	}
	if got := mulBytes(math.MaxInt64, 2); got != math.MaxInt64 {
		t.Fatalf("overflow clamp: %d", got)
	}
}
