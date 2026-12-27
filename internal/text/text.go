// Package text holds the language-independent string handling: splitting
// sentences into words, spelling normalisation, edit distance and natural sort.
package text

import (
	"fmt"
	"strings"
	"unicode"
)

// Token is one word of a sentence.
type Token struct {
	Raw   string // as typed, punctuation trimmed
	Lower string
}

// Tokens splits a sentence on whitespace and trims punctuation from the ends of
// each word. Empty results are dropped.
func Tokens(s string) []Token {
	var out []Token
	for _, f := range strings.Fields(s) {
		raw := strings.TrimFunc(f, func(r rune) bool { return unicode.IsPunct(r) })
		if raw == "" {
			continue
		}
		out = append(out, Token{Raw: raw, Lower: strings.ToLower(raw)})
	}
	return out
}

// Lowers returns the lowercase form of each token.
func Lowers(ts []Token) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Lower
	}
	return out
}

// Normalizer maps spelling variants onto one form for comparison.
type Normalizer struct {
	pairs    [][2]string
	collapse bool
}

// NewNormalizer builds a normalizer from rules like "aa=a" or "double-letters".
func NewNormalizer(rules []string) (*Normalizer, error) {
	n := &Normalizer{}
	for _, r := range rules {
		r = strings.TrimSpace(r)
		switch {
		case r == "":
		case r == "double-letters":
			n.collapse = true
		case strings.Count(r, "=") == 1:
			p := strings.SplitN(r, "=", 2)
			from, to := strings.ToLower(strings.TrimSpace(p[0])), strings.ToLower(strings.TrimSpace(p[1]))
			if from == "" {
				return nil, fmt.Errorf("spelling rule %q: left side is empty", r)
			}
			n.pairs = append(n.pairs, [2]string{from, to})
		default:
			return nil, fmt.Errorf("spelling rule %q: expected x=y or double-letters", r)
		}
	}
	return n, nil
}

// Norm returns the comparison form of s.
func (n *Normalizer) Norm(s string) string {
	s = strings.ToLower(s)
	for _, p := range n.pairs {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	if n.collapse {
		var b strings.Builder
		var prev rune = -1
		for _, r := range s {
			if r == prev && unicode.IsLetter(r) {
				continue
			}
			b.WriteRune(r)
			prev = r
		}
		s = b.String()
	}
	return s
}

// NormAll normalizes and joins a sentence's words with single spaces.
func (n *Normalizer) NormAll(s string) string {
	ts := Tokens(s)
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = n.Norm(t.Lower)
	}
	return strings.Join(out, " ")
}

// Distance is the Levenshtein edit distance between a and b, by rune.
func Distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// CommonPrefix returns the length in runes of the shared beginning of a and b.
func CommonPrefix(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && ra[n] == rb[n] {
		n++
	}
	return n
}

// NaturalLess orders strings with embedded numbers numerically: g2 < g10.
func NaturalLess(a, b string) bool {
	for a != "" && b != "" {
		ca, ra := chunk(a)
		cb, rb := chunk(b)
		if ca != cb {
			da, db := isDigits(ca), isDigits(cb)
			if da && db {
				ta, tb := strings.TrimLeft(ca, "0"), strings.TrimLeft(cb, "0")
				if len(ta) != len(tb) {
					return len(ta) < len(tb)
				}
				if ta != tb {
					return ta < tb
				}
			} else {
				return ca < cb
			}
		}
		a, b = ra, rb
	}
	return len(a) < len(b)
}

func chunk(s string) (string, string) {
	digit := s[0] >= '0' && s[0] <= '9'
	i := 1
	for i < len(s) && (s[i] >= '0' && s[i] <= '9') == digit {
		i++
	}
	return s[:i], s[i:]
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ContentWords returns the lowercase words of a phrase, minus those in ignore.
// Which words to ignore is per-language configuration; nothing is built in.
func ContentWords(s string, ignore map[string]bool) []string {
	var out []string
	for _, t := range Tokens(s) {
		if !ignore[t.Lower] {
			out = append(out, t.Lower)
		}
	}
	return out
}

// CommonSuffix returns the length in runes of the shared ending of a and b.
func CommonSuffix(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && ra[len(ra)-1-n] == rb[len(rb)-1-n] {
		n++
	}
	return n
}
