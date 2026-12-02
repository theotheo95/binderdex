package catalog

import "testing"

func TestNumberSort(t *testing.T) {
	tests := []struct {
		in    string
		want  int32
		valid bool
	}{
		{"001", 1, true},
		{"191", 191, true},
		{"TG05", 10005, true},
		{"SWSH001", 10001, true},
		{"SVP", 0, false},
	}
	for _, tt := range tests {
		got := numberSort(tt.in)
		if got.Valid != tt.valid || (tt.valid && got.Int32 != tt.want) {
			t.Errorf("numberSort(%q) = %v/%v, want %v/%v", tt.in, got.Int32, got.Valid, tt.want, tt.valid)
		}
	}
}
