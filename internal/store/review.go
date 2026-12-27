package store

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ReviewEntry is one line of review.log.
type ReviewEntry struct {
	Time   time.Time
	Item   string // word key or gram id
	OK     bool
	Answer string // what was typed, for misses
}

// ReadReviews parses review.log. Malformed lines are skipped.
func (s *Store) ReadReviews() ([]ReviewEntry, error) {
	f, err := os.Open(filepath.Join(s.Dir, ReviewLog))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []ReviewEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if len(p) < 3 {
			continue
		}
		t, err := time.Parse(time.RFC3339, p[0])
		if err != nil {
			continue
		}
		e := ReviewEntry{Time: t, Item: p[1], OK: p[2] == "ok"}
		if len(p) > 3 {
			e.Answer = p[3]
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// AppendReview adds one line to review.log.
func (s *Store) AppendReview(e ReviewEntry) error {
	f, err := os.OpenFile(filepath.Join(s.Dir, ReviewLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	res := "miss"
	if e.OK {
		res = "ok"
	}
	clean := func(x string) string { return strings.NewReplacer("\t", " ", "\n", " ").Replace(x) }
	line := fmt.Sprintf("%s\t%s\t%s", e.Time.Format(time.RFC3339), clean(e.Item), res)
	if !e.OK && e.Answer != "" {
		line += "\t" + clean(e.Answer)
	}
	_, err = fmt.Fprintln(f, line)
	return err
}

// Intervals is how long an item waits after a correct answer, per box.
var Intervals = []time.Duration{0, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour,
	14 * 24 * time.Hour, 30 * 24 * time.Hour, 60 * 24 * time.Hour}

// RetryAfterMiss is how soon a missed item comes back.
const RetryAfterMiss = 10 * time.Minute

// ItemState is the replayed review state of one item.
type ItemState struct {
	Box         int
	Due         time.Time
	OKs, Misses int
	Wrong       []string // answers typed on misses
}

// Replay computes each item's state from the log.
func Replay(log []ReviewEntry) map[string]*ItemState {
	st := map[string]*ItemState{}
	for _, e := range log {
		s := st[e.Item]
		if s == nil {
			s = &ItemState{}
			st[e.Item] = s
		}
		if e.OK {
			s.OKs++
			if s.Box < len(Intervals)-1 {
				s.Box++
			}
			s.Due = e.Time.Add(Intervals[s.Box])
		} else {
			s.Misses++
			s.Box = 0
			s.Due = e.Time.Add(RetryAfterMiss)
			if e.Answer != "" {
				s.Wrong = append(s.Wrong, e.Answer)
			}
		}
	}
	return st
}
