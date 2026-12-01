package pool

import "testing"

func TestToFloatFlexible(t *testing.T) {
	cases := []struct {
		in   interface{}
		want float64
	}{
		{float64(123.45), 123.45},
		{int(42), 42},
		{"100000000", 100000000},
		{"  1.5 ", 1.5},
		{nil, 0},
	}
	for _, tc := range cases {
		if got := toFloat(tc.in); got != tc.want {
			t.Errorf("toFloat(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
