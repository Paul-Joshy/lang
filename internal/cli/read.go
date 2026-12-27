package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"lang/internal/store"
	"lang/internal/text"
)

func printJSON(v any) error {
	enc := json.NewEncoder(u.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// table prints rows aligned, or tab-separated with --plain.
func table(rows [][]string) {
	if opt.plain {
		for _, r := range rows {
			fmt.Fprintln(u.out, strings.Join(r, "\t"))
		}
		return
	}
	tw := tabwriter.NewWriter(u.out, 0, 0, 3, ' ', 0)
	for _, r := range rows {
		fmt.Fprintln(tw, "  "+strings.Join(r, "\t"))
	}
	tw.Flush()
}

func human(d time.Duration) string {
	switch {
	case d <= 0:
		return "now"
	case d < time.Hour:
		return plural(int(d.Minutes()+0.5), "minute")
	case d < 24*time.Hour:
		return plural(int(d.Hours()+0.5), "hour")
	default:
		return plural(int(d.Hours()/24+0.5), "day")
	}
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return strconv.Itoa(n) + " " + w + "s"
}

func states(s *store.Store) (map[string]*store.ItemState, error) {
	log, err := s.ReadReviews()
	if err != nil {
		return nil, err
	}
	return store.Replay(log), nil
}

func stateLine(st *store.ItemState, now time.Time) string {
	if st == nil {
		return "not reviewed yet"
	}
	due := "due now"
	if st.Due.After(now) {
		due = "next due in " + human(st.Due.Sub(now))
	}
	return fmt.Sprintf("box %d · %s · %d right, %d missed", st.Box, due, st.OKs, st.Misses)
}

// ---- ls ----

func lsCmd() *cobra.Command {
	var group string
	c := &cobra.Command{
		Use:     "ls [words|grams|fixes|groups]",
		Aliases: []string{"l"},
		Short:   "List entries (w, g, f, gp for short)",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			kind := "words"
			if len(args) == 1 {
				kind = args[0]
			}
			switch kind {
			case "w", "word", "words":
				var rows [][]string
				var js []map[string]any
				for _, k := range store.SortedKeys(s.Words) {
					w := s.Words[k]
					if group != "" && !store.Contains(w.Groups, group) {
						continue
					}
					rows = append(rows, []string{k, strings.Join(w.Means, ", "), strings.Join(w.Groups, ", ")})
					js = append(js, map[string]any{"word": k, "means": w.Means, "groups": w.Groups})
				}
				if opt.json {
					return printJSON(orEmpty(js))
				}
				table(rows)
				countLine(len(rows), "word")
			case "g", "gram", "grams":
				var rows [][]string
				var js []map[string]any
				for _, id := range store.SortedKeys(s.Grams) {
					g := s.Grams[id]
					rows = append(rows, []string{id, g.From, g.To})
					js = append(js, map[string]any{"id": id, "from": g.From, "to": g.To, "order": g.Order})
				}
				if opt.json {
					return printJSON(orEmpty(js))
				}
				table(rows)
				countLine(len(rows), "gram")
			case "f", "fix", "fixes":
				var rows [][]string
				var js []map[string]any
				for _, id := range store.SortedKeys(s.Fixes) {
					f := s.Fixes[id]
					rows = append(rows, []string{id, f.Wrong, "→ " + f.Right})
					js = append(js, map[string]any{"id": id, "wrong": f.Wrong, "right": f.Right})
				}
				if opt.json {
					return printJSON(orEmpty(js))
				}
				table(rows)
				countLine(len(rows), "fix")
			case "gp", "group", "groups":
				var rows [][]string
				var js []map[string]any
				for _, g := range s.GroupNames() {
					m := s.Members(g)
					rows = append(rows, []string{g, strings.Join(m, ", ")})
					js = append(js, map[string]any{"group": g, "words": m})
				}
				if opt.json {
					return printJSON(orEmpty(js))
				}
				table(rows)
				countLine(len(rows), "group")
			default:
				return fmt.Errorf("unknown list %q (words, grams, fixes, groups)", kind)
			}
			return nil
		},
	}
	c.Flags().StringVarP(&group, "group", "g", "", "only words in this group")
	return c
}

func orEmpty(js []map[string]any) []map[string]any {
	if js == nil {
		return []map[string]any{}
	}
	return js
}

func countLine(n int, what string) {
	if opt.plain {
		return
	}
	noun := what + "s"
	if what == "fix" {
		noun = "fixes"
	}
	if n == 1 {
		noun = what
	}
	u.printf("  %s\n", u.dim(fmt.Sprintf("%d %s", n, noun)))
}

// ---- show ----

func showCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "show <word|group|gN|fN>",
		Aliases: []string{"sh"},
		Short:   "Everything about one item",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			st, err := states(s)
			if err != nil {
				return err
			}
			q := args[0]
			shown := 0
			sep := func() {
				if shown > 0 {
					u.printf("\n")
				}
				shown++
			}
			if g := s.Grams[q]; g != nil {
				sep()
				showGram(s, q, st[q])
			}
			if f := s.Fixes[q]; f != nil {
				sep()
				showFix(s, q)
			}
			if k, ok := s.Lookup(q); ok {
				sep()
				showWord(s, k, st[k])
			}
			if store.Contains(s.GroupNames(), q) {
				sep()
				showGroup(s, q)
			}
			if shown == 0 {
				return fmt.Errorf("nothing named %q (try: lang find %s)", q, q)
			}
			return nil
		},
	}
}

func field(label, value string) {
	u.printf("  %-9s %s\n", u.dim(label), value)
}

func showWord(s *store.Store, k string, st *store.ItemState) {
	w := s.Words[k]
	u.printf("%s — %s\n", u.bold(k), strings.Join(w.Means, ", "))
	for _, g := range w.Groups {
		var others []string
		for _, m := range s.Members(g) {
			if m != k {
				others = append(others, m)
			}
		}
		field("group", g+u.dim("  "+strings.Join(others, ", ")))
	}
	if d := store.DateString(w.Added); d != "" {
		field("added", d)
	}
	if w.Note != "" {
		field("note", w.Note)
	}
	nk := s.Norm.Norm(k)
	for _, id := range store.SortedKeys(s.Grams) {
		for _, t := range s.GramTokens(id) {
			if s.Norm.Norm(t.Lower) == nk {
				field("in "+id, s.Grams[id].To+u.dim("  ("+s.Grams[id].From+")"))
				break
			}
		}
	}
	for _, id := range store.SortedKeys(s.Fixes) {
		f := s.Fixes[id]
		if strings.Contains(" "+s.Norm.NormAll(f.Wrong+" "+f.Right)+" ", " "+nk+" ") {
			field("in "+id, f.Wrong+" → "+f.Right)
		}
	}
	field("review", stateLine(st, time.Now()))
	if st != nil && len(st.Wrong) > 0 {
		field("typed", strings.Join(st.Wrong, ", "))
	}
}

func showGram(s *store.Store, id string, st *store.ItemState) {
	g := s.Grams[id]
	u.printf("%s  %s → %s\n", u.bold(id), g.From, g.To)
	if g.Order != "" {
		from, to := text.Tokens(g.From), text.Tokens(g.To)
		if align, err := store.ParseOrder(g.Order, len(from), len(to)); err == nil {
			field("order", g.Order)
			printAlignment(from, to, align)
		} else {
			field("order", g.Order+u.red("  ("+err.Error()+")"))
		}
	}
	if d := store.DateString(g.Added); d != "" {
		field("added", d)
	}
	if g.Note != "" {
		field("note", g.Note)
	}
	field("review", stateLine(st, time.Now()))
}

func showFix(s *store.Store, id string) {
	f := s.Fixes[id]
	u.printf("%s  %s → %s\n", u.bold(id), f.Wrong, f.Right)
	for _, d := range fixDiff(s, f) {
		u.printf("    %s → %s\n", u.red(d[0]), u.green(d[1]))
	}
	if d := store.DateString(f.Added); d != "" {
		field("added", d)
	}
	if f.Note != "" {
		field("note", f.Note)
	}
}

func showGroup(s *store.Store, name string) error {
	m := s.Members(name)
	if len(m) == 0 && s.Groups[name] == nil {
		return fmt.Errorf("no group %q", name)
	}
	u.printf("%s %s\n", u.bold(name), u.dim("(group)"))
	if g := s.Groups[name]; g != nil && g.Note != "" {
		field("note", g.Note)
	}
	var rows [][]string
	for _, k := range m {
		rows = append(rows, []string{k, strings.Join(s.Words[k].Means, ", ")})
	}
	table(rows)
	return nil
}

// ---- find ----

type hit struct {
	kind, key, detail, why string
	rank                   int
}

func findCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "find <text>",
		Aliases: []string{"fd"},
		Short:   "Search words, meanings, groups and sentences",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			hits := find(s, strings.Join(args, " "))
			if opt.json {
				var js []map[string]any
				for _, h := range hits {
					js = append(js, map[string]any{"kind": h.kind, "key": h.key, "detail": h.detail, "match": h.why})
				}
				return printJSON(orEmpty(js))
			}
			if len(hits) == 0 {
				return fmt.Errorf("nothing found for %q", strings.Join(args, " "))
			}
			var rows [][]string
			for _, h := range hits {
				rows = append(rows, []string{h.key, h.detail, u.dim(h.why)})
			}
			table(rows)
			return nil
		},
	}
}

func find(s *store.Store, q string) []hit {
	ql := strings.ToLower(strings.TrimSpace(q))
	nq := s.Norm.NormAll(q)
	single := len(text.Tokens(q)) == 1
	var hits []hit
	shared := s.Config.Similar.Shared
	for _, k := range store.SortedKeys(s.Words) {
		w := s.Words[k]
		nk := s.Norm.Norm(k)
		detail := strings.Join(w.Means, ", ")
		h := hit{kind: "word", key: k, detail: detail, rank: -1}
		switch {
		case k == ql:
			h.rank, h.why = 0, "word"
		case nk == nq:
			h.rank, h.why = 1, "spelling variant"
		case meansMatch(w.Means, ql):
			h.rank, h.why = 2, "meaning"
		case store.Contains(w.Groups, ql):
			h.rank, h.why = 3, "group "+ql
		case single && len([]rune(nq)) >= 2 && strings.HasPrefix(nk, nq):
			h.rank, h.why = 4, "starts with "+ql
		case single && (text.CommonPrefix(nk, nq) >= shared || text.CommonSuffix(nk, nq) >= shared):
			h.rank, h.why = 4, "similar spelling"
		case single && text.Distance(nk, nq) <= max(1, len([]rune(nq))/3):
			h.rank, h.why = 5, "close spelling"
		}
		if h.rank >= 0 {
			hits = append(hits, h)
		}
	}
	for _, g := range s.GroupNames() {
		if strings.Contains(strings.ToLower(g), ql) {
			hits = append(hits, hit{kind: "group", key: g, detail: strings.Join(s.Members(g), ", "), why: "group", rank: 6})
		}
	}
	for _, id := range store.SortedKeys(s.Grams) {
		g := s.Grams[id]
		if strings.Contains(strings.ToLower(g.From), ql) || strings.Contains(" "+s.Norm.NormAll(g.To)+" ", " "+nq+" ") ||
			strings.Contains(s.Norm.NormAll(g.To), nq) {
			hits = append(hits, hit{kind: "gram", key: id, detail: g.From + " → " + g.To, why: "sentence", rank: 7})
		}
	}
	for _, id := range store.SortedKeys(s.Fixes) {
		f := s.Fixes[id]
		if strings.Contains(s.Norm.NormAll(f.Wrong+" "+f.Right), nq) {
			hits = append(hits, hit{kind: "fix", key: id, detail: f.Wrong + " → " + f.Right, why: "fix", rank: 8})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].rank < hits[j].rank })
	return hits
}

func meansMatch(means []string, q string) bool {
	for _, m := range means {
		ml := strings.ToLower(m)
		if ml == q || strings.Contains(" "+strings.Join(text.Lowers(text.Tokens(ml)), " ")+" ", " "+q+" ") {
			return true
		}
	}
	return false
}

// ---- log, status, stats, mistakes ----

func logCmd() *cobra.Command {
	var n int
	c := &cobra.Command{
		Use:     "log",
		Aliases: []string{"lg"},
		Short:   "What you taught, from git history",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			out, err := s.Git("log", "-n", strconv.Itoa(n), "--format=%h%x09%ar%x09%s", "--", ".")
			if err != nil {
				return fmt.Errorf("git log: %v", err)
			}
			var rows [][]string
			for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
				if p := strings.SplitN(line, "\t", 3); len(p) == 3 {
					rows = append(rows, []string{u.yellow(p[0]), p[2], u.dim(p[1])})
				}
			}
			table(rows)
			return nil
		},
	}
	c.Flags().IntVarP(&n, "number", "n", 20, "how many entries")
	return c
}

func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "status",
		Aliases: []string{"st"},
		Short:   "What needs attention",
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
			due, fresh := dueItems(s, st, time.Now())
			u.printf("On %s (native %s)  %s\n", u.bold(s.Config.Target), s.Config.Native, u.dim(s.Dir))
			field("review", fmt.Sprintf("%d due, %d never reviewed  %s", len(due), len(fresh), u.dim("(lang review)")))
			field("taught", taughtLine(s))
			if out, err := s.Git("status", "--porcelain", "--", "."); err == nil {
				if strings.TrimSpace(out) == "" {
					field("git", "clean")
				} else {
					var files []string
					for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
						files = append(files, strings.TrimSpace(l))
					}
					field("git", u.yellow(fmt.Sprintf("uncommitted: %s", strings.Join(files, "; "))))
				}
			}
			return nil
		},
	}
}

func statsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: "Progress numbers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			log, err := s.ReadReviews()
			if err != nil {
				return err
			}
			st := store.Replay(log)
			now := time.Now()
			var ok30, all30 int
			for _, e := range log {
				if now.Sub(e.Time) <= 30*24*time.Hour {
					all30++
					if e.OK {
						ok30++
					}
				}
			}
			strong := 0
			for _, x := range st {
				if x.Box >= 4 {
					strong++
				}
			}
			if opt.json {
				return printJSON(map[string]any{"words": len(s.Words), "groups": len(s.GroupNames()),
					"grams": len(s.Grams), "fixes": len(s.Fixes), "reviews": len(log),
					"reviewed_items": len(st), "strong_items": strong, "answers_30d": all30, "correct_30d": ok30})
			}
			field("taught", taughtLine(s))
			field("reviewed", fmt.Sprintf("%d items, %d answers in total", len(st), len(log)))
			field("strong", fmt.Sprintf("%d items at box 4 or higher (two weeks+)", strong))
			if all30 > 0 {
				field("30 days", fmt.Sprintf("%d%% right (%d of %d)", ok30*100/all30, ok30, all30))
			}
			return nil
		},
	}
}

func mistakesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "mistakes",
		Aliases: []string{"m"},
		Short:   "Most-missed items and recorded fixes",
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
			type m struct {
				item string
				st   *store.ItemState
			}
			var ms []m
			for k, x := range st {
				if x.Misses > 0 {
					ms = append(ms, m{k, x})
				}
			}
			sort.Slice(ms, func(i, j int) bool {
				if ms[i].st.Misses != ms[j].st.Misses {
					return ms[i].st.Misses > ms[j].st.Misses
				}
				return text.NaturalLess(ms[i].item, ms[j].item)
			})
			var rows [][]string
			for _, x := range ms {
				typed := ""
				if len(x.st.Wrong) > 0 {
					typed = u.dim("typed: " + strings.Join(x.st.Wrong, ", "))
				}
				rows = append(rows, []string{fmt.Sprintf("%d×", x.st.Misses), x.item, typed})
			}
			if len(rows) > 0 {
				u.printf("%s\n", u.bold("Missed in review"))
				table(rows)
			}
			if len(s.Fixes) > 0 {
				u.printf("%s\n", u.bold("Recorded fixes"))
				var fr [][]string
				for _, id := range store.SortedKeys(s.Fixes) {
					f := s.Fixes[id]
					fr = append(fr, []string{id, f.Wrong, "→ " + f.Right})
				}
				table(fr)
			}
			if len(rows) == 0 && len(s.Fixes) == 0 {
				u.printf("No mistakes recorded yet.\n")
			}
			return nil
		},
	}
}

func taughtLine(s *store.Store) string {
	fixes := plural(len(s.Fixes), "fix")
	if len(s.Fixes) != 1 {
		fixes = strconv.Itoa(len(s.Fixes)) + " fixes"
	}
	return strings.Join([]string{plural(len(s.Words), "word"), plural(len(s.GroupNames()), "group"),
		plural(len(s.Grams), "gram"), fixes}, " · ")
}
