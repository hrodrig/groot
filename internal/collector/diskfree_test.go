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

func TestStatUint64(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want uint64
	}{
		{name: "uint64", in: uint64(42), want: 42},
		{name: "uint32", in: uint32(7), want: 7},
		{name: "int64", in: int64(4096), want: 4096},
		{name: "negative int64", in: int64(-1), want: 0},
		{name: "negative int32", in: int32(-8), want: 0},
		{name: "negative int", in: int(-3), want: 0},
		{name: "unsupported", in: "4096", want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := statUint64(tc.in); got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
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
