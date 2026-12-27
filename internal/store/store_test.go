package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if err := Init(dir, "xx", "yy", false); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRoundTripAndOrder(t *testing.T) {
	s := newTestStore(t)
	s.Words["bo"] = &Word{Means: []string{"tree"}, Groups: []string{"plants"}, Added: Today()}
	s.Words["it's"] = &Word{Means: []string{"quote"}}
	for _, id := range []string{"g10", "g2", "g1"} {
		s.Grams[id] = &Gram{From: "a b", To: "c d", Order: "2 1"}
	}
	if err := s.Save(WordsFile, GramsFile); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, GramsFile))
	got := string(b)
	if strings.Index(got, "[g1]") > strings.Index(got, "[g2]") || strings.Index(got, "[g2]") > strings.Index(got, "[g10]") {
		t.Fatalf("grams not in natural order:\n%s", got)
	}
	s2, err := Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Words["bo"].Groups[0] != "plants" || s2.Words["it's"].Means[0] != "quote" || len(s2.Grams) != 3 {
		t.Fatalf("round trip lost data: %+v", s2.Words)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	s := newTestStore(t)
	os.WriteFile(filepath.Join(s.Dir, WordsFile), []byte("[bo]\nmeans=['x']\nmeens=['y']\n"), 0o644)
	if _, err := Open(s.Dir); err == nil {
		t.Fatal("typo field should be rejected")
	}
}

func TestDiscover(t *testing.T) {
	s := newTestStore(t)
	sub := filepath.Join(s.Dir, "a", "b")
	os.MkdirAll(sub, 0o755)
	got, err := Discover(sub)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(s.Dir)
	got, _ = filepath.EvalSymlinks(got)
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if _, err := Discover(t.TempDir()); err != ErrNotFound {
		t.Fatal("expected ErrNotFound")
	}
}

func TestParseOrder(t *testing.T) {
	ok := []struct {
		o      string
		nn, nt int
		want   string
	}{
		{"1243", 4, 4, "[[1] [2] [4] [3]]"},
		{"1 3+4+5 2", 5, 3, "[[1] [3 4 5] [2]]"},
		{"1,-,2", 2, 3, "[[1] [] [2]]"},
		{"12 1", 12, 2, "[[12] [1]]"},
	}
	for _, c := range ok {
		got, err := ParseOrder(c.o, c.nn, c.nt)
		if err != nil {
			t.Fatalf("%q: %v", c.o, err)
		}
		if s := fmt.Sprint(got); s != c.want {
			t.Errorf("%q: got %s want %s", c.o, s, c.want)
		}
	}
	for _, bad := range []string{"123", "1 2 9 3", "1 x 2 3"} {
		if _, err := ParseOrder(bad, 4, 4); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestAddressGetSet(t *testing.T) {
	s := newTestStore(t)
	s.Words["bo"] = &Word{Means: []string{"tree"}}
	s.Grams["g1"] = &Gram{From: "a b", To: "c d"}
	a, err := s.ParseAddress("bo.means")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Set(a, "tree, wood"); err != nil {
		t.Fatal(err)
	}
	if got := s.Words["bo"].Means; len(got) != 2 || got[1] != "wood" {
		t.Fatalf("got %v", got)
	}
	a, _ = s.ParseAddress("g1.order")
	if err := s.Set(a, "1 2 3"); err == nil {
		t.Fatal("invalid order should be rejected")
	}
	if err := s.Set(a, "2 1"); err != nil {
		t.Fatal(err)
	}
	a, _ = s.ParseAddress("bo.meens")
	if err := s.Set(a, "x"); err == nil {
		t.Fatal("unknown field should be rejected")
	}
	a, _ = s.ParseAddress("config.spelling.same")
	if err := s.Set(a, "ph=f, double-letters"); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Get(a)
	if xs, ok := v.([]any); !ok || len(xs) != 2 {
		t.Fatalf("got %#v", v)
	}
	if _, err := s.ParseAddress("nope.x"); err == nil {
		t.Fatal("missing entry should fail")
	}
}

func TestReplay(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	st := Replay([]ReviewEntry{
		{Time: t0, Item: "bo", OK: true},
		{Time: t0.Add(time.Hour), Item: "bo", OK: true},
		{Time: t0.Add(2 * time.Hour), Item: "g1", OK: false, Answer: "zz"},
	})
	if st["bo"].Box != 2 || !st["bo"].Due.Equal(t0.Add(time.Hour+Intervals[2])) {
		t.Fatalf("bo: %+v", st["bo"])
	}
	if st["g1"].Box != 0 || st["g1"].Misses != 1 || st["g1"].Wrong[0] != "zz" {
		t.Fatalf("g1: %+v", st["g1"])
	}
}

func TestReviewLogRoundTrip(t *testing.T) {
	s := newTestStore(t)
	now := time.Now().Truncate(time.Second)
	s.AppendReview(ReviewEntry{Time: now, Item: "two words", OK: false, Answer: "a\tb"})
	s.AppendReview(ReviewEntry{Time: now, Item: "g1", OK: true})
	log, err := s.ReadReviews()
	if err != nil || len(log) != 2 || log[0].Item != "two words" || log[0].Answer != "a b" || !log[1].OK {
		t.Fatalf("%v %+v", err, log)
	}
}
