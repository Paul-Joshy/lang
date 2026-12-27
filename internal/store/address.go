package store

import (
	"fmt"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// Address points at a file, an entry in it, and optionally a field path.
type Address struct {
	File  string   // WordsFile, GramsFile, …, or ConfigFile
	Entry string   // empty for config
	Path  []string // field path inside the entry (or inside config)
}

var fileNames = map[string]string{
	"words": WordsFile, "grams": GramsFile, "fixes": FixesFile,
	"groups": GroupsFile, "config": ConfigFile,
}

// splitAddress splits on dots outside double quotes.
func splitAddress(a string) ([]string, error) {
	var parts []string
	var cur strings.Builder
	inQ := false
	for _, r := range a {
		switch {
		case r == '"':
			inQ = !inQ
		case r == '.' && !inQ:
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if inQ {
		return nil, fmt.Errorf("address %q: unclosed quote", a)
	}
	parts = append(parts, cur.String())
	for _, p := range parts {
		if p == "" {
			return nil, fmt.Errorf("address %q: empty part", a)
		}
	}
	return parts, nil
}

// ParseAddress resolves an address like "g3.order", "words.naaya.means" or
// "config.spelling.same". Without a file prefix the entry must be unique.
func (s *Store) ParseAddress(a string) (Address, error) {
	parts, err := splitAddress(a)
	if err != nil {
		return Address{}, err
	}
	if f, ok := fileNames[parts[0]]; ok && (len(parts) > 1 || f == ConfigFile) {
		if f == ConfigFile {
			return Address{File: f, Path: parts[1:]}, nil
		}
		if !s.has(f, parts[1]) {
			return Address{}, fmt.Errorf("%s has no entry %q", f, parts[1])
		}
		return Address{File: f, Entry: parts[1], Path: parts[2:]}, nil
	}
	var found []string
	for _, f := range []string{WordsFile, GramsFile, FixesFile, GroupsFile} {
		if s.has(f, parts[0]) {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		return Address{}, fmt.Errorf("no entry named %q", parts[0])
	case 1:
		return Address{File: found[0], Entry: parts[0], Path: parts[1:]}, nil
	default:
		return Address{}, fmt.Errorf("%q is in %s; prefix the file, e.g. %s.%s",
			parts[0], strings.Join(found, " and "), strings.TrimSuffix(found[0], ".toml"), a)
	}
}

func (s *Store) has(file, entry string) bool {
	switch file {
	case WordsFile:
		return s.Words[entry] != nil
	case GramsFile:
		return s.Grams[entry] != nil
	case FixesFile:
		return s.Fixes[entry] != nil
	case GroupsFile:
		return s.Groups[entry] != nil
	}
	return false
}

// entryValue returns a pointer to the typed entry (or config).
func (s *Store) entryValue(a Address) any {
	switch a.File {
	case WordsFile:
		return s.Words[a.Entry]
	case GramsFile:
		return s.Grams[a.Entry]
	case FixesFile:
		return s.Fixes[a.Entry]
	case GroupsFile:
		return s.Groups[a.Entry]
	case ConfigFile:
		return &s.Config
	}
	return nil
}

func toMap(v any) (map[string]any, error) {
	b, err := toml.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	err = toml.Unmarshal(b, &m)
	return m, err
}

// Get returns the value at an address: a string, []any, map or other scalar.
func (s *Store) Get(a Address) (any, error) {
	m, err := toMap(s.entryValue(a))
	if err != nil {
		return nil, err
	}
	var cur any = m
	for _, p := range a.Path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s is not a table", p)
		}
		v, ok := mm[p]
		if !ok {
			return nil, fmt.Errorf("no field %q", p)
		}
		cur = v
	}
	return cur, nil
}

// listFields are fields whose values are lists; set splits them on commas.
var listFields = map[string]bool{"means": true, "groups": true, "same": true, "ignore": true}

// Set changes one field and validates the result by decoding it back into the
// typed entry. It does not save.
func (s *Store) Set(a Address, value string) error {
	if len(a.Path) == 0 {
		return fmt.Errorf("give a field, e.g. %s.<field>", a.Entry)
	}
	m, err := toMap(s.entryValue(a))
	if err != nil {
		return err
	}
	parent := m
	for _, p := range a.Path[:len(a.Path)-1] {
		next, ok := parent[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			parent[p] = next
		}
		parent = next
	}
	field := a.Path[len(a.Path)-1]
	var v any = value
	switch {
	case listFields[field]:
		var xs []any
		for _, x := range strings.Split(value, ",") {
			if x = strings.TrimSpace(x); x != "" {
				xs = append(xs, x)
			}
		}
		if xs == nil {
			xs = []any{}
		}
		v = xs
	case field == "added":
		var d toml.LocalDate
		if err := d.UnmarshalText([]byte(value)); err != nil {
			return fmt.Errorf("added: expected YYYY-MM-DD")
		}
		v = d
	case field == "shared":
		var n int
		if _, err := fmt.Sscan(value, &n); err != nil {
			return fmt.Errorf("shared: expected a number")
		}
		v = n
	case field == "autocommit":
		v = value == "true"
	}
	if value == "" && !listFields[field] {
		delete(parent, field)
	} else {
		parent[field] = v
	}
	b, err := toml.Marshal(m)
	if err != nil {
		return err
	}
	dec := toml.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	target := s.entryValue(a)
	switch t := target.(type) {
	case *Word:
		var w Word
		if err := dec.Decode(&w); err != nil {
			return fmt.Errorf("unknown field %q for a word", field)
		}
		*t = w
	case *Gram:
		var g Gram
		if err := dec.Decode(&g); err != nil {
			return fmt.Errorf("unknown field %q for a gram", field)
		}
		if g.Order != "" {
			if _, err := ParseOrder(g.Order, len(tokensOf(g.From)), len(tokensOf(g.To))); err != nil {
				return err
			}
		}
		*t = g
	case *Fix:
		var f Fix
		if err := dec.Decode(&f); err != nil {
			return fmt.Errorf("unknown field %q for a fix", field)
		}
		*t = f
	case *Group:
		var g Group
		if err := dec.Decode(&g); err != nil {
			return fmt.Errorf("unknown field %q for a group", field)
		}
		*t = g
	case *Config:
		var c Config
		if err := dec.Decode(&c); err != nil {
			return fmt.Errorf("unknown config field %s", strings.Join(a.Path, "."))
		}
		if _, err := newNorm(c.Spelling.Same); err != nil {
			return err
		}
		*t = c
	}
	return nil
}
