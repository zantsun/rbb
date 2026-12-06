package notify

import "testing"

func TestMatch(t *testing.T) {
	kw := []string{"admin", "cheat"}
	cases := []struct {
		text string
		want bool
	}{
		{"where is ADMIN", true},
		{"he is cheating hard", true},
		{"hello world", false},
		{"", false},
	}
	for _, c := range cases {
		if got := Match(c.text, kw); got != c.want {
			t.Errorf("Match(%q) = %v, want %v", c.text, got, c.want)
		}
	}

	if Match("admin", nil) {
		t.Error("no keywords should not match")
	}
	if Match("anything", []string{"", "  "}) {
		t.Error("blank keywords should not match")
	}
}
