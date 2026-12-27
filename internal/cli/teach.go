package cli

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"lang/internal/store"
	"lang/internal/text"
)

func initCmd() *cobra.Command {
	var target, native string
	var noGit bool
	c := &cobra.Command{
		Use:   "init [dir] --target <lang> --native <lang>",
		Short: "Create a language directory",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			if err := store.Init(abs, target, native, !noGit); err != nil {
				return err
			}
			u.printf("%s Created %s (target %s, native %s)\n", u.green("✓"), abs, target, native)
			u.printf("  Settings: %s\n", filepath.Join(abs, store.ConfigFile))
			return nil
		},
	}
	c.Flags().StringVar(&target, "target", "", "language you are learning (required)")
	c.Flags().StringVar(&native, "native", "", "language you already know (required)")
	c.Flags().BoolVar(&noGit, "no-git", false, "do not create a git repository")
	c.MarkFlagRequired("target")
	c.MarkFlagRequired("native")
	return c
}

func addCmd() *cobra.Command {
	c := &cobra.Command{
		Use:     "add",
		Aliases: []string{"a"},
		Short:   "Teach a word, sentence pair or fix",
	}
	c.AddCommand(addWordCmd(), addGramCmd(), addFixCmd())
	return c
}

func addWordCmd() *cobra.Command {
	var groups []string
	var note string
	c := &cobra.Command{
		Use:     "word <native> <target>",
		Aliases: []string{"w"},
		Short:   "Add a word, or another meaning for a known word",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			meaning := strings.TrimSpace(args[0])
			if len(text.Tokens(args[1])) != 1 {
				return fmt.Errorf("add one word at a time; for phrases use: lang add gram")
			}
			key, msg := addWord(s, meaning, args[1], groups, note)
			if len(groups) == 0 {
				suggestGroups(s, key)
			}
			if err := s.SaveAndCommit(fmt.Sprintf("add word %s (%s)", key, meaning), store.WordsFile); err != nil {
				return err
			}
			u.printf("%s %s\n", u.green("✓"), msg)
			return nil
		},
	}
	c.Flags().StringSliceVarP(&groups, "group", "g", nil, "group(s) to put the word in")
	c.Flags().StringVar(&note, "note", "", "a note")
	return c
}

// addWord adds or extends a word in memory and returns its key and a summary.
func addWord(s *store.Store, meaning, target string, groups []string, note string) (string, string) {
	key := strings.ToLower(text.Tokens(target)[0].Raw)
	if existing, ok := s.Lookup(key); ok && existing != key {
		u.printf("  %s matches %s under your spelling rules.\n", key, u.bold(existing))
		if u.confirm(fmt.Sprintf("  Add the meaning to %s instead?", existing)) {
			key = existing
		}
	}
	w := s.Words[key]
	isNew := w == nil
	if isNew {
		w = &store.Word{Added: store.Today()}
		s.Words[key] = w
	}
	if meaning != "" {
		w.Means = store.AddUnique(w.Means, meaning)
	}
	for _, g := range groups {
		w.Groups = store.AddUnique(w.Groups, g)
	}
	if note != "" {
		w.Note = note
	}
	msg := fmt.Sprintf("Added %s ↔ %s", u.bold(key), strings.Join(w.Means, ", "))
	if !isNew {
		msg = fmt.Sprintf("Updated %s ↔ %s", u.bold(key), strings.Join(w.Means, ", "))
	}
	if len(w.Groups) > 0 {
		msg += u.dim("   groups: " + strings.Join(w.Groups, ", "))
	}
	return key, msg
}

// similarWords returns words resembling key by spelling (shared beginning or
// ending) or by meaning (a shared word not in meaning.ignore).
func similarWords(s *store.Store, key string) []string {
	nk := s.Norm.Norm(key)
	mine := map[string]bool{}
	for _, m := range s.Words[key].Means {
		for _, w := range text.ContentWords(m, s.Ignore) {
			mine[w] = true
		}
	}
	shared := s.Config.Similar.Shared
	var out []string
	for _, k := range store.SortedKeys(s.Words) {
		if k == key {
			continue
		}
		nw := s.Norm.Norm(k)
		if text.CommonPrefix(nk, nw) >= shared || text.CommonSuffix(nk, nw) >= shared {
			out = append(out, k)
			continue
		}
		for _, m := range s.Words[k].Means {
			hit := false
			for _, w := range text.ContentWords(m, s.Ignore) {
				if mine[w] {
					hit = true
					break
				}
			}
			if hit {
				out = append(out, k)
				break
			}
		}
	}
	return out
}

// suggestGroups offers the groups of similar words for key.
func suggestGroups(s *store.Store, key string) {
	sim := similarWords(s, key)
	if len(sim) == 0 {
		return
	}
	byGroup := map[string][]string{}
	for _, k := range sim {
		for _, g := range s.Words[k].Groups {
			if !store.Contains(s.Words[key].Groups, g) {
				byGroup[g] = append(byGroup[g], k)
			}
		}
	}
	u.printf("  Similar: %s\n", strings.Join(sim, ", "))
	if len(byGroup) == 0 {
		u.printf("  %s\n", u.dim(fmt.Sprintf("Group them with: lang group <name> %s %s", key, strings.Join(sim, " "))))
		return
	}
	names := make([]string, 0, len(byGroup))
	for g := range byGroup {
		names = append(names, g)
	}
	sort.Strings(names)
	for i, g := range names {
		if i == 3 {
			break
		}
		if u.confirm(fmt.Sprintf("  Add to group %s (%s)?", u.bold(g), strings.Join(byGroup[g], ", "))) {
			s.Words[key].Groups = store.AddUnique(s.Words[key].Groups, g)
		} else if !u.tty && !opt.yes {
			u.printf("  %s\n", u.dim(fmt.Sprintf("Add to %s with: lang group %s %s", g, g, key)))
		}
	}
}

func addGramCmd() *cobra.Command {
	var note string
	c := &cobra.Command{
		Use:     "gram <native> <target> [order]",
		Aliases: []string{"g"},
		Short:   "Add a sentence pair, with optional word order",
		Args:    cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			g := &store.Gram{From: args[0], To: args[1], Added: store.Today(), Note: note}
			from, to := text.Tokens(g.From), text.Tokens(g.To)
			if len(from) == 0 || len(to) == 0 {
				return fmt.Errorf("both sentences need at least one word")
			}
			var align [][]int
			if len(args) == 3 {
				g.Order = strings.TrimSpace(args[2])
				if align, err = store.ParseOrder(g.Order, len(from), len(to)); err != nil {
					return err
				}
			}
			id := store.NextID(s.Grams, "g")
			s.Grams[id] = g
			u.printf("  %s  %s → %s\n", u.bold(id), g.From, g.To)
			files := []string{store.GramsFile}
			if align != nil {
				printAlignment(from, to, align)
				var added []string
				for i, t := range to {
					if _, ok := s.Lookup(t.Lower); ok || len(align[i]) == 0 {
						continue
					}
					meaning := nativeSpan(from, align[i])
					if u.confirm(fmt.Sprintf("  New word %s ↔ %s. Add it?", u.bold(t.Lower), meaning)) {
						addWord(s, meaning, t.Lower, nil, "")
						added = append(added, t.Lower)
					} else if !u.tty && !opt.yes {
						u.printf("  %s\n", u.dim(fmt.Sprintf("New word: lang add word %q %s", meaning, t.Lower)))
					}
				}
				if len(added) > 0 {
					files = append(files, store.WordsFile)
				}
			} else {
				var unknown []string
				for _, t := range to {
					if _, ok := s.Lookup(t.Lower); !ok {
						unknown = append(unknown, t.Lower)
					}
				}
				if len(unknown) > 0 {
					u.printf("  Not in your words: %s %s\n", strings.Join(unknown, ", "),
						u.dim("(give an order to add them from this sentence)"))
				}
			}
			if err := s.SaveAndCommit("add gram "+id+": "+g.From, files...); err != nil {
				return err
			}
			u.printf("%s Saved %s\n", u.green("✓"), id)
			return nil
		},
	}
	c.Flags().StringVar(&note, "note", "", "a note")
	return c
}

func nativeSpan(from []text.Token, idx []int) string {
	var xs []string
	for _, n := range idx {
		xs = append(xs, from[n-1].Raw)
	}
	return strings.Join(xs, " ")
}

func printAlignment(from, to []text.Token, align [][]int) {
	width := 0
	for _, t := range to {
		width = max(width, len([]rune(t.Raw)))
	}
	for i, t := range to {
		right := u.dim("(no counterpart)")
		if len(align[i]) > 0 {
			right = nativeSpan(from, align[i])
		}
		u.printf("    %-*s  ← %s\n", width, t.Raw, right)
	}
}

func addFixCmd() *cobra.Command {
	var note string
	c := &cobra.Command{
		Use:     "fix <wrong> <right>",
		Aliases: []string{"f"},
		Short:   "Record a correction",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			if s.Norm.NormAll(args[0]) == s.Norm.NormAll(args[1]) {
				return fmt.Errorf("wrong and right are the same under your spelling rules")
			}
			id := store.NextID(s.Fixes, "f")
			s.Fixes[id] = &store.Fix{Wrong: args[0], Right: args[1], Added: store.Today(), Note: note}
			for _, d := range fixDiff(s, s.Fixes[id]) {
				u.printf("    %s → %s\n", u.red(d[0]), u.green(d[1]))
			}
			if err := s.SaveAndCommit("add fix "+id+": "+args[0]+" → "+args[1], store.FixesFile); err != nil {
				return err
			}
			u.printf("%s Saved %s\n", u.green("✓"), id)
			return nil
		},
	}
	c.Flags().StringVar(&note, "note", "", "a note")
	return c
}

// fixDiff lists the changed words of a fix, or the whole pair if lengths differ.
func fixDiff(s *store.Store, f *store.Fix) [][2]string {
	w, r := text.Tokens(f.Wrong), text.Tokens(f.Right)
	if len(w) != len(r) {
		return [][2]string{{f.Wrong, f.Right}}
	}
	var out [][2]string
	for i := range w {
		if s.Norm.Norm(w[i].Lower) != s.Norm.Norm(r[i].Lower) {
			out = append(out, [2]string{w[i].Raw, r[i].Raw})
		}
	}
	return out
}

func groupCmd() *cobra.Command {
	var note string
	c := &cobra.Command{
		Use:     "group <name> [word…]",
		Aliases: []string{"gp"},
		Short:   "Put words into a group, or show a group",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			name := args[0]
			if len(args) == 1 && note == "" {
				return showGroup(s, name)
			}
			var keys, missing []string
			for _, w := range args[1:] {
				if k, ok := s.Lookup(w); ok {
					keys = append(keys, k)
				} else {
					missing = append(missing, w)
				}
			}
			if len(missing) > 0 {
				return fmt.Errorf("not in your words: %s (add them first: lang add word <meaning> <word>)", strings.Join(missing, ", "))
			}
			for _, k := range keys {
				s.Words[k].Groups = store.AddUnique(s.Words[k].Groups, name)
			}
			files := []string{store.WordsFile}
			if note != "" {
				s.Groups[name] = &store.Group{Note: note}
				files = append(files, store.GroupsFile)
			}
			if err := s.SaveAndCommit(fmt.Sprintf("group %s: %s", name, strings.Join(keys, ", ")), files...); err != nil {
				return err
			}
			u.printf("%s Group %s: %s\n", u.green("✓"), u.bold(name), strings.Join(s.Members(name), ", "))
			return nil
		},
	}
	c.Flags().StringVar(&note, "note", "", "a note on the group")
	return c
}
