package runner

import (
	"strings"
	"testing"
)

func TestSplitRecords(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"single object", `{"a":1}`, 1},
		{"json array", `[{"a":1},{"b":2},{"c":3}]`, 3},
		{"ndjson", "{\"a\":1}\n{\"b\":2}\n", 2},
		{"ndjson with blank lines", "{\"a\":1}\n\n{\"b\":2}\n", 2},
		{"leading whitespace array", "  \n [ {\"a\":1} ]", 1},
		{"empty", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := splitRecords([]byte(c.body))
			if len(got) != c.want {
				t.Errorf("splitRecords(%q) = %d records, want %d", c.body, len(got), c.want)
			}
			for _, r := range got {
				if strings.TrimSpace(string(r)) == "" {
					t.Error("got an empty record")
				}
			}
		})
	}
}

func TestStatsDelta(t *testing.T) {
	a := ingStats{Mapped: 2, Dupes: 1}
	b := ingStats{Mapped: 5, Dupes: 1, Invalid: 2}
	d := delta(a, b)
	if d.Mapped != 3 || d.Dupes != 0 || d.Invalid != 2 {
		t.Errorf("delta = %+v, want mapped 3 dupes 0 invalid 2", d)
	}
}
