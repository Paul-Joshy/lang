package text

import (
	"sort"
	"testing"
)

// Test data is deliberately made up: the package must not assume any language.

func TestNormRules(t *testing.T) {
	n, err := NewNormalizer([]string{"ph=f", "ou=o", "double-letters"})
	if err != nil {
		t.Fatal(err)
	}
	same := [][2]string{
		{"phoot", "fot"},
		{"colour", "color"},
		{"bassoon", "basoon"},
	}
	for _, p := range same {
		if n.Norm(p[0]) != n.Norm(p[1]) {
			t.Errorf("%s (%s) != %s (%s)", p[0], n.Norm(p[0]), p[1], n.Norm(p[1]))
		}
	}
	if n.Norm("cat") == n.Norm("cot") {
		t.Error("unrelated words must stay distinct")
	}
}

func TestNoRulesIsJustLowercase(t *testing.T) {
	n, _ := NewNormalizer(nil)
	if n.Norm("Book") != "book" || n.Norm("boook") == n.Norm("book") {
		t.Error("no rules should only lowercase")
	}
}

func TestBadRule(t *testing.T) {
	if _, err := NewNormalizer([]string{"nonsense"}); err == nil {
		t.Error("expected error")
	}
}

func TestTokens(t *testing.T) {
	got := Lowers(Tokens(`  "Abc, def" ghi.  `))
	want := []string{"abc", "def", "ghi"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v", got)
		}
	}
}

func TestDistance(t *testing.T) {
	cases := []struct {
		a, b string
		d    int
	}{{"", "", 0}, {"abc", "abbc", 1}, {"kitten", "sitting", 3}, {"abc", "", 3}}
	for _, c := range cases {
		if got := Distance(c.a, c.b); got != c.d {
			t.Errorf("Distance(%q,%q)=%d want %d", c.a, c.b, got, c.d)
		}
	}
}

func TestPrefixSuffix(t *testing.T) {
	if CommonPrefix("abcdx", "abcdy") != 4 || CommonSuffix("xabcd", "yabcd") != 4 {
		t.Error("prefix/suffix")
	}
}

func TestNaturalLess(t *testing.T) {
	keys := []string{"g10", "g2", "g1", "f3", "g02x", "zz"}
	sort.Slice(keys, func(i, j int) bool { return NaturalLess(keys[i], keys[j]) })
	want := []string{"f3", "g1", "g2", "g02x", "g10", "zz"}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("got %v want %v", keys, want)
		}
	}
}

func TestContentWords(t *testing.T) {
	got := ContentWords("the big box", map[string]bool{"the": true})
	if len(got) != 2 || got[0] != "big" || got[1] != "box" {
		t.Fatalf("got %v", got)
	}
	if len(ContentWords("the big box", nil)) != 3 {
		t.Fatal("nil ignore list should keep everything")
	}
}
