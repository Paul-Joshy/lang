package cli

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"lang/internal/check"
	"lang/internal/store"
	"lang/internal/text"
)

// dueItems returns reviewed items that are due (oldest first) and items never
// reviewed (in natural order: words, then grams).
func dueItems(s *store.Store, st map[string]*store.ItemState, now time.Time) (due, fresh []string) {
	var all []string
	all = append(all, store.SortedKeys(s.Words)...)
	all = append(all, store.SortedKeys(s.Grams)...)
	for _, id := range all {
		x := st[id]
		switch {
		case x == nil:
			fresh = append(fresh, id)
		case !x.Due.After(now):
			due = append(due, id)
		}
	}
	sort.SliceStable(due, func(i, j int) bool { return st[due[i]].Due.Before(st[due[j]].Due) })
	return due, fresh
}

func reviewCmd() *cobra.Command {
	var n int
	c := &cobra.Command{
		Use:     "review",
		Aliases: []string{"r"},
		Short:   "Quiz due words and sentences",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			st, err := states(s)
			if err != nil {
				return err
			}
			now := time.Now()
			due, fresh := dueItems(s, st, now)
			items := append(due, fresh...)
			if len(items) > n {
				items = items[:n]
			}
			if len(items) == 0 {
				next := time.Time{}
				for _, x := range st {
					if next.IsZero() || x.Due.Before(next) {
						next = x.Due
					}
				}
				if next.IsZero() {
					u.printf("Nothing to review yet. Teach some words first: lang add word <meaning> <word>\n")
				} else {
					u.printf("Nothing due. Next review in %s.\n", human(next.Sub(now)))
				}
				return nil
			}
			u.printf("%s\n", u.dim("Type the answer. Enter or ? shows it, q stops."))
			right, asked := 0, 0
			for i, id := range items {
				var prompt, answer string
				var accept func(string) bool
				if g := s.Grams[id]; g != nil && s.Words[id] == nil {
					prompt = fmt.Sprintf("Translate: %q", g.From)
					answer = g.To
					want := s.Norm.NormAll(g.To)
					accept = func(a string) bool { return s.Norm.NormAll(a) == want }
				} else {
					w := s.Words[id]
					prompt = strings.Join(w.Means, " / ")
					if len(w.Groups) > 0 {
						prompt += u.dim("  (" + strings.Join(w.Groups, ", ") + ")")
					}
					answer = id
					accept = func(a string) bool {
						k, ok := s.Lookup(strings.TrimSpace(a))
						if !ok {
							return false
						}
						if k == id {
							return true
						}
						for _, m := range s.Words[k].Means {
							if store.Contains(w.Means, m) {
								return true
							}
						}
						return false
					}
				}
				u.printf("\n[%d/%d] %s\n", i+1, len(items), prompt)
				a, ok := u.readLine("> ")
				if !ok || strings.TrimSpace(a) == "q" {
					break
				}
				a = strings.TrimSpace(a)
				asked++
				e := store.ReviewEntry{Time: time.Now(), Item: id}
				if a != "" && a != "?" && accept(a) {
					e.OK = true
					right++
					box := 1
					if x := st[id]; x != nil {
						box = min(x.Box+1, len(store.Intervals)-1)
					}
					extra := ""
					if s.Norm.NormAll(a) != s.Norm.NormAll(answer) || (a != answer && strings.ToLower(a) != strings.ToLower(answer)) {
						extra = u.dim("  (" + answer + ")")
					}
					u.printf("  %s%s  next in %s\n", u.green("✓"), extra, human(store.Intervals[box]))
				} else {
					if a != "?" {
						e.Answer = a
					}
					u.printf("  %s %s  back in %s\n", u.red("✗"), u.bold(answer), human(store.RetryAfterMiss))
				}
				if err := s.AppendReview(e); err != nil {
					return err
				}
			}
			if asked == 0 {
				return nil
			}
			u.printf("\n%d/%d right\n", right, asked)
			return s.Commit(fmt.Sprintf("review: %d/%d right", right, asked), store.ReviewLog)
		},
	}
	c.Flags().IntVarP(&n, "number", "n", 10, "how many items")
	return c
}

func checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "check <sentence>",
		Aliases: []string{"c"},
		Short:   "Check a sentence against what you taught (exit 1 if it finds corrections)",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			r := check.Check(s, strings.Join(args, " "))
			if opt.json {
				printJSON(resultJSON(r))
			} else {
				printResult(s, r)
			}
			if r.Errors() {
				return exitError{1}
			}
			return nil
		},
	}
}

func writeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "write",
		Aliases: []string{"wr"},
		Short:   "Check sentences as you type them",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			if u.tty {
				u.printf("%s\n", u.dim("One sentence per line. Ctrl-D or q to stop."))
			}
			for {
				prompt := ""
				if u.tty {
					prompt = s.Config.Target + "> "
				}
				line, ok := u.readLine(prompt)
				if !ok || strings.TrimSpace(line) == "q" {
					return nil
				}
				if strings.TrimSpace(line) == "" {
					continue
				}
				r := check.Check(s, line)
				printResult(s, r)
				if !u.tty {
					continue
				}
				for _, f := range r.Findings {
					if f.Kind != check.Unknown {
						continue
					}
					m, ok := u.readLine(fmt.Sprintf("  Meaning of %s? (Enter to skip) ", u.bold(f.Token)))
					if !ok {
						return nil
					}
					if m = strings.TrimSpace(m); m == "" {
						continue
					}
					key, msg := addWord(s, m, f.Token, nil, "")
					suggestGroups(s, key)
					if err := s.SaveAndCommit(fmt.Sprintf("add word %s (%s)", key, m), store.WordsFile); err != nil {
						return err
					}
					u.printf("  %s %s\n", u.green("✓"), msg)
				}
			}
		},
	}
}

func printResult(s *store.Store, r check.Result) {
	for _, f := range r.Findings {
		switch f.Kind {
		case check.Fix:
			src := s.Fixes[f.Source]
			u.printf("  %s %s → %s   %s\n", u.red("✗"), f.Token, u.green(f.Suggest),
				u.dim(fmt.Sprintf("[%s: %s → %s]", f.Source, src.Wrong, src.Right)))
		case check.Group:
			g := s.Grams[f.Source]
			groups := strings.Join(s.Words[f.Suggest].Groups, ", ")
			u.printf("  %s %s → %s   %s\n", u.red("✗"), f.Token, u.green(f.Suggest),
				u.dim(fmt.Sprintf("[group %s; %s: %s]", groups, f.Source, g.To)))
		case check.Unknown:
			msg := fmt.Sprintf("  %s %s is not in your words", u.yellow("?"), u.bold(f.Token))
			if len(f.Close) > 0 {
				var cs []string
				for _, c := range f.Close {
					d := c.Word
					if len(c.Means) > 0 {
						d += " (" + strings.Join(c.Means, ", ") + ")"
					} else if c.Source != "" {
						d += " (in " + c.Source + ")"
					}
					cs = append(cs, d)
				}
				msg += ". Close: " + strings.Join(cs, ", ")
			}
			u.printf("%s\n", msg)
		case check.Spelling:
			u.printf("  %s\n", u.dim(fmt.Sprintf("· spelling: %s → %s", f.Token, f.Suggest)))
		}
	}
	switch {
	case r.Corrected != "":
		u.printf("  → %s\n", u.bold(r.Corrected))
	case r.Match != "":
		u.printf("  %s matches %s\n", u.green("✓"), r.Match)
	case len(r.Findings) == 0 && len(r.Tokens) > 0:
		u.printf("  %s looks good\n", u.green("✓"))
	}
}

func resultJSON(r check.Result) map[string]any {
	kinds := []string{"fix", "group", "unknown", "spelling"}
	var fs []map[string]any
	for _, f := range r.Findings {
		m := map[string]any{"kind": kinds[f.Kind], "word": f.Token, "position": f.Pos}
		if f.Suggest != "" {
			m["suggest"] = f.Suggest
		}
		if f.Source != "" {
			m["source"] = f.Source
		}
		if len(f.Close) > 0 {
			var cs []string
			for _, c := range f.Close {
				cs = append(cs, c.Word)
			}
			m["close"] = cs
		}
		fs = append(fs, m)
	}
	if fs == nil {
		fs = []map[string]any{}
	}
	return map[string]any{"words": text.Lowers(r.Tokens), "findings": fs, "match": r.Match, "corrected": r.Corrected}
}
