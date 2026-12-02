package clip

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		bad  bool
	}{
		{"90", 90, false},
		{"90.5", 90.5, false},
		{"01:30", 90, false},
		{"1:02:03", 3723, false},
		{" 00:00:05.5 ", 5.5, false},
		{"", 0, true},
		{"abc", 0, true},
		{"1:2:3:4", 0, true},
		{"01:-5", 0, true},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("Parse(%q) expected error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	const media = 3600
	if err := Validate(600, 2700, media); err != nil {
		t.Errorf("valid window rejected: %v", err)
	}
	if err := Validate(0, 300, media); err == nil {
		t.Error("exactly 5 minutes must be rejected")
	}
	if err := Validate(0, 300.5, media); err != nil {
		t.Errorf("window just over 5 minutes rejected: %v", err)
	}
	if err := Validate(600, 600, media); err == nil {
		t.Error("empty window must be rejected")
	}
	if err := Validate(-1, 600, media); err == nil {
		t.Error("negative start must be rejected")
	}
	if err := Validate(0, 4000, media); err == nil {
		t.Error("end beyond media duration must be rejected")
	}
}
