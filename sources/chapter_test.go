package sources

import "testing"

func TestIsFirstChapter(t *testing.T) {
	cases := []struct {
		label string
		want  bool
	}{
		{"Ch 1", true},
		{"Chương 1", true},
		{"Chapter 1 — Khởi đầu", true},
		{"Chương 3", false},
		{"Ch. 3 — Tiêu đề", false},
		{"Chapter 12", false},
		{"Oneshot", true},
		{"", true},
		{"Không rõ số chương", true},
	}
	for _, c := range cases {
		if got := IsFirstChapter(c.label); got != c.want {
			t.Errorf("IsFirstChapter(%q) = %v, want %v", c.label, got, c.want)
		}
	}
}
