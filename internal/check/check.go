// Package check compares a sentence against what the user has taught: fixes,
// groups used in sentence pairs, and known words. It knows nothing about any
// particular language.
package check

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"lang/internal/store"
	"lang/internal/text"
)

type Kind int

const (
	Fix      Kind = iota // corrected before in this spot (cites fN)
	Group                // a sibling word from the same group fits here (cites gN)
	Unknown              // not a known word
	Spelling             // known, spelled differently from the stored form
)

// Close is a known word that resembles an unknown one.
type Close struct {
	Word   string
	Means  []string
	Source string // gN when the word is only known from a sentence pair
}

// Finding is one problem or hint at a span of words.
type Finding struct {
	Kind    Kind
	Pos     int // index of first word
	Len     int // number of words
	Token   string
	Suggest string
	Source  string // fN or gN
	Close   []Close
}

// Result is the outcome of checking one sentence.
type Result struct {
	Tokens    []text.Token
	Findings  []Finding
	Match     string // gram id when the whole sentence matches one
	Corrected string // sentence with fix and group suggestions applied; "" if none
}

// Errors reports whether any finding is a fix or group correction.
func (r Result) Errors() bool {
	for _, f := range r.Findings {
		if f.Kind == Fix || f.Kind == Group {
			return true
		}
	}
	return false
}

type known struct {
	word   string // stored spelling
	inDict bool   // in words.toml
	gram   string // first gram it appears in, if not in words.toml
}

// Check runs every check on sentence.
func Check(s *store.Store, sentence string) Result {
	toks := text.Tokens(sentence)
	res := Result{Tokens: toks}
	if len(toks) == 0 {
		return res
	}
	n := s.Norm
	norms := make([]string, len(toks))
	for i, t := range toks {
		norms[i] = n.Norm(t.Lower)
	}
	joined := strings.Join(norms, " ")
	gramIDs := store.SortedKeys(s.Grams)
	for _, id := range gramIDs {
		if n.NormAll(s.Grams[id].To) == joined {
			res.Match = id
			break
		}
	}

	claimed := map[int]bool{}
	add := func(f Finding) {
		res.Findings = append(res.Findings, f)
		for i := f.Pos; i < f.Pos+f.Len; i++ {
			claimed[i] = true
		}
	}

	// 1. Fixes recorded before.
	for _, id := range store.SortedKeys(s.Fixes) {
		fx := s.Fixes[id]
		wt, rt := text.Tokens(fx.Wrong), text.Tokens(fx.Right)
		w := normAll(n, wt)
		if len(wt) == len(rt) {
			r := normAll(n, rt)
			for i := range w {
				if w[i] == r[i] {
					continue
				}
				for j := range norms {
					if claimed[j] || norms[j] != w[i] || !neighbourMatch(w, i, norms, j, len(w) == 1) {
						continue
					}
					add(Finding{Kind: Fix, Pos: j, Len: 1, Token: toks[j].Raw, Suggest: rt[i].Lower, Source: id})
				}
			}
			continue
		}
		if j := indexSeq(norms, w); j >= 0 && !anyClaimed(claimed, j, len(w)) {
			add(Finding{Kind: Fix, Pos: j, Len: len(w), Token: rawSpan(toks, j, len(w)),
				Suggest: strings.Join(text.Lowers(rt), " "), Source: id})
		}
	}

	// 2. Group siblings: a sentence pair uses a different word of the same group
	// next to the same neighbour, and never this word there.
	for j := range norms {
		if claimed[j] {
			continue
		}
		key, ok := s.Lookup(toks[j].Lower)
		if !ok || len(s.Words[key].Groups) == 0 {
			continue
		}
		groups := s.Words[key].Groups
		validated := false
		var sugg, src string
		for _, id := range gramIDs {
			gt := s.GramTokens(id)
			g := normAll(n, gt)
			for k := range g {
				if !neighbourMatch(g, k, norms, j, false) {
					continue
				}
				if g[k] == norms[j] {
					validated = true
					continue
				}
				if sugg != "" {
					continue
				}
				if gk, ok := s.Lookup(gt[k].Lower); ok && sharesAny(groups, s.Words[gk].Groups) {
					sugg, src = gk, id
				}
			}
		}
		if !validated && sugg != "" {
			add(Finding{Kind: Group, Pos: j, Len: 1, Token: toks[j].Raw, Suggest: sugg, Source: src})
		}
	}

	// 3. Unknown words and spelling hints.
	idx := knownIndex(s)
	for j, t := range toks {
		if claimed[j] {
			continue
		}
		if k, ok := idx[norms[j]]; ok {
			if t.Lower != k.word {
				res.Findings = append(res.Findings, Finding{Kind: Spelling, Pos: j, Len: 1, Token: t.Raw, Suggest: k.word})
			}
			continue
		}
		if j > 0 && startsUpper(t.Raw) {
			continue // treated as a name
		}
		res.Findings = append(res.Findings, Finding{Kind: Unknown, Pos: j, Len: 1, Token: t.Raw,
			Close: closest(s, idx, norms[j], 3)})
	}

	sort.SliceStable(res.Findings, func(a, b int) bool { return res.Findings[a].Pos < res.Findings[b].Pos })

	if res.Errors() {
		var out []string
		repl := map[int]Finding{}
		for _, f := range res.Findings {
			if f.Kind == Fix || f.Kind == Group {
				repl[f.Pos] = f
			}
		}
		for j := 0; j < len(toks); j++ {
			if f, ok := repl[j]; ok {
				out = append(out, f.Suggest)
				j += f.Len - 1
				continue
			}
			out = append(out, toks[j].Raw)
		}
		res.Corrected = strings.Join(out, " ")
	}
	return res
}

// Closest returns up to max known words resembling w (already normalised).
func closest(s *store.Store, idx map[string]known, w string, max int) []Close {
	limit := utf8.RuneCountInString(w) / 3
	if limit < 1 {
		limit = 1
	}
	type cand struct {
		k known
		d int
	}
	var cs []cand
	for nw, k := range idx {
		if d := text.Distance(nw, w); d <= limit {
			cs = append(cs, cand{k, d})
		}
	}
	sort.Slice(cs, func(a, b int) bool {
		if cs[a].d != cs[b].d {
			return cs[a].d < cs[b].d
		}
		return cs[a].k.word < cs[b].k.word
	})
	var out []Close
	for i := 0; i < len(cs) && i < max; i++ {
		c := Close{Word: cs[i].k.word, Source: cs[i].k.gram}
		if cs[i].k.inDict {
			c.Means = s.Words[cs[i].k.word].Means
		}
		out = append(out, c)
	}
	return out
}

func knownIndex(s *store.Store) map[string]known {
	idx := map[string]known{}
	for _, k := range store.SortedKeys(s.Words) {
		nk := s.Norm.Norm(k)
		if _, ok := idx[nk]; !ok {
			idx[nk] = known{word: k, inDict: true}
		}
	}
	for _, id := range store.SortedKeys(s.Grams) {
		for _, t := range s.GramTokens(id) {
			nk := s.Norm.Norm(t.Lower)
			if _, ok := idx[nk]; !ok {
				idx[nk] = known{word: t.Lower, gram: id}
			}
		}
	}
	return idx
}

func normAll(n *text.Normalizer, ts []text.Token) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = n.Norm(t.Lower)
	}
	return out
}

// neighbourMatch reports whether a[i] and b[j] share a word on either side.
// When alone is true (a one-word pattern), there is no context to require.
func neighbourMatch(a []string, i int, b []string, j int, alone bool) bool {
	if alone {
		return true
	}
	if i > 0 && j > 0 && a[i-1] == b[j-1] {
		return true
	}
	return i < len(a)-1 && j < len(b)-1 && a[i+1] == b[j+1]
}

func indexSeq(hay, needle []string) int {
	if len(needle) == 0 {
		return -1
	}
outer:
	for i := 0; i+len(needle) <= len(hay); i++ {
		for k := range needle {
			if hay[i+k] != needle[k] {
				continue outer
			}
		}
		return i
	}
	return -1
}

func anyClaimed(c map[int]bool, pos, n int) bool {
	for i := pos; i < pos+n; i++ {
		if c[i] {
			return true
		}
	}
	return false
}

func rawSpan(ts []text.Token, pos, n int) string {
	var xs []string
	for _, t := range ts[pos : pos+n] {
		xs = append(xs, t.Raw)
	}
	return strings.Join(xs, " ")
}

func sharesAny(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func startsUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}
