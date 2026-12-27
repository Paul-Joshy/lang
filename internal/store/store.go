// Package store reads and writes a language directory: the TOML data files,
// the review log, and the git commits that record each change.
package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"lang/internal/text"
)

const (
	MarkerDir  = ".lang"
	ConfigFile = ".lang/config.toml"
	WordsFile  = "words.toml"
	GramsFile  = "grams.toml"
	FixesFile  = "fixes.toml"
	GroupsFile = "groups.toml"
	ReviewLog  = "review.log"
)

type Config struct {
	Target     string `toml:"target"`
	Native     string `toml:"native"`
	AutoCommit *bool  `toml:"autocommit,omitempty"`
	Spelling   struct {
		Same []string `toml:"same"`
	} `toml:"spelling"`
	Meaning struct {
		Ignore []string `toml:"ignore"`
	} `toml:"meaning"`
	Similar struct {
		Shared int `toml:"shared"`
	} `toml:"similar"`
	Alias map[string]string `toml:"alias,omitempty"`
}

type Word struct {
	Means  []string       `toml:"means"`
	Groups []string       `toml:"groups,omitempty"`
	Added  toml.LocalDate `toml:"added,omitempty"`
	Note   string         `toml:"note,omitempty"`
}

type Gram struct {
	From  string         `toml:"from"`
	To    string         `toml:"to"`
	Order string         `toml:"order,omitempty"`
	Added toml.LocalDate `toml:"added,omitempty"`
	Note  string         `toml:"note,omitempty"`
}

type Fix struct {
	Wrong string         `toml:"wrong"`
	Right string         `toml:"right"`
	Added toml.LocalDate `toml:"added,omitempty"`
	Note  string         `toml:"note,omitempty"`
}

type Group struct {
	Note string `toml:"note,omitempty"`
}

// Store is a loaded language directory.
type Store struct {
	Dir    string
	Config Config
	Words  map[string]*Word
	Grams  map[string]*Gram
	Fixes  map[string]*Fix
	Groups map[string]*Group // notes only; membership lives on words
	Norm   *text.Normalizer
	Ignore map[string]bool
}

// ErrNotFound means no language directory was found.
var ErrNotFound = errors.New("not in a language directory (run: lang init)")

// Discover walks up from start to the nearest directory holding .lang/config.toml.
func Discover(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNotFound
		}
		dir = parent
	}
}

// Init creates a language directory. It does not overwrite existing data.
func Init(dir, target, native string, git bool) error {
	if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil {
		return fmt.Errorf("%s is already a language directory", dir)
	}
	if err := os.MkdirAll(filepath.Join(dir, MarkerDir), 0o755); err != nil {
		return err
	}
	cfg := Config{Target: target, Native: native}
	cfg.Spelling.Same = []string{}
	cfg.Meaning.Ignore = []string{}
	cfg.Similar.Shared = 4
	if err := writeConfig(dir, &cfg); err != nil {
		return err
	}
	for _, f := range []string{WordsFile, GramsFile, FixesFile, GroupsFile, ReviewLog} {
		p := filepath.Join(dir, f)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				return err
			}
		}
	}
	if !git {
		return nil
	}
	if !inGit(dir) {
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			return fmt.Errorf("git init: %s", out)
		}
	}
	s, err := Open(dir)
	if err != nil {
		return err
	}
	return s.Commit(fmt.Sprintf("init %s (native %s)", target, native),
		ConfigFile, WordsFile, GramsFile, FixesFile, GroupsFile, ReviewLog)
}

// Open loads a language directory.
func Open(dir string) (*Store, error) {
	s := &Store{Dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, ConfigFile))
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(b, &s.Config); err != nil {
		return nil, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	if s.Config.Similar.Shared <= 0 {
		s.Config.Similar.Shared = 4
	}
	if s.Norm, err = text.NewNormalizer(s.Config.Spelling.Same); err != nil {
		return nil, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	s.Ignore = map[string]bool{}
	for _, w := range s.Config.Meaning.Ignore {
		s.Ignore[strings.ToLower(w)] = true
	}
	if s.Words, err = loadFile[Word](dir, WordsFile); err != nil {
		return nil, err
	}
	if s.Grams, err = loadFile[Gram](dir, GramsFile); err != nil {
		return nil, err
	}
	if s.Fixes, err = loadFile[Fix](dir, FixesFile); err != nil {
		return nil, err
	}
	if s.Groups, err = loadFile[Group](dir, GroupsFile); err != nil {
		return nil, err
	}
	return s, nil
}

func loadFile[T any](dir, name string) (map[string]*T, error) {
	m := map[string]*T{}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	dec := toml.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		var sm *toml.StrictMissingError
		if errors.As(err, &sm) {
			return nil, fmt.Errorf("%s: unknown field\n%s", name, sm.String())
		}
		var de *toml.DecodeError
		if errors.As(err, &de) {
			row, col := de.Position()
			return nil, fmt.Errorf("%s:%d:%d: %s", name, row, col, de.Error())
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for k, v := range m {
		if v == nil {
			m[k] = new(T)
		}
	}
	return m, nil
}

// SortedKeys returns map keys in natural order.
func SortedKeys[T any](m map[string]*T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return text.NaturalLess(keys[i], keys[j]) })
	return keys
}

// EncodeEntry renders one entry as TOML, header included.
func EncodeEntry[T any](key string, v *T) (string, error) {
	b, err := toml.Marshal(map[string]*T{key: v})
	return string(b), err
}

func writeFile[T any](dir, name string, m map[string]*T) error {
	var buf strings.Builder
	for i, k := range SortedKeys(m) {
		e, err := EncodeEntry(k, m[k])
		if err != nil {
			return fmt.Errorf("%s [%s]: %w", name, k, err)
		}
		if i > 0 {
			buf.WriteString("\n")
		}
		buf.WriteString(e)
	}
	return atomicWrite(filepath.Join(dir, name), []byte(buf.String()))
}

func writeConfig(dir string, c *Config) error {
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, ConfigFile), b)
}

func atomicWrite(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Save writes the named files from memory.
func (s *Store) Save(files ...string) error {
	for _, f := range files {
		var err error
		switch f {
		case WordsFile:
			err = writeFile(s.Dir, f, s.Words)
		case GramsFile:
			err = writeFile(s.Dir, f, s.Grams)
		case FixesFile:
			err = writeFile(s.Dir, f, s.Fixes)
		case GroupsFile:
			err = writeFile(s.Dir, f, s.Groups)
		case ConfigFile:
			err = writeConfig(s.Dir, &s.Config)
		default:
			err = fmt.Errorf("unknown file %s", f)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// SaveAndCommit writes files then records them in git.
func (s *Store) SaveAndCommit(msg string, files ...string) error {
	if err := s.Save(files...); err != nil {
		return err
	}
	return s.Commit(msg, files...)
}

func (s *Store) autoCommit() bool {
	return s.Config.AutoCommit == nil || *s.Config.AutoCommit
}

// Commit records files in git when autocommit is on and the directory is in a repo.
func (s *Store) Commit(msg string, files ...string) error {
	if !s.autoCommit() || !inGit(s.Dir) {
		return nil
	}
	args := append([]string{"-C", s.Dir, "add", "--"}, files...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %s", out)
	}
	diff := append([]string{"-C", s.Dir, "diff", "--cached", "--quiet", "--"}, files...)
	if exec.Command("git", diff...).Run() == nil {
		return nil // nothing changed
	}
	args = append([]string{"-C", s.Dir, "commit", "-q", "-m", msg, "--"}, files...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("git commit: %s", out)
	}
	return nil
}

// Git runs a git command in the language directory and returns its output.
func (s *Store) Git(args ...string) (string, error) {
	if !inGit(s.Dir) {
		return "", errors.New("not a git repository")
	}
	out, err := exec.Command("git", append([]string{"-C", s.Dir}, args...)...).Output()
	return string(out), err
}

func inGit(dir string) bool {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Today returns the current local date.
func Today() toml.LocalDate {
	t := time.Now()
	return toml.LocalDate{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
}

// NextID returns the next free id with the given prefix: g1, g2, …
func NextID[T any](m map[string]*T, prefix string) string {
	max := 0
	for k := range m {
		if n, err := strconv.Atoi(strings.TrimPrefix(k, prefix)); err == nil && strings.HasPrefix(k, prefix) && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s%d", prefix, max+1)
}

// Lookup finds the stored word matching w, exactly or by spelling rules.
// It returns the stored key.
func (s *Store) Lookup(w string) (string, bool) {
	w = strings.ToLower(w)
	if _, ok := s.Words[w]; ok {
		return w, true
	}
	n := s.Norm.Norm(w)
	for _, k := range SortedKeys(s.Words) {
		if s.Norm.Norm(k) == n {
			return k, true
		}
	}
	return "", false
}

// GroupNames returns every group in use, from word memberships and notes.
func (s *Store) GroupNames() []string {
	set := map[string]*Group{}
	for _, w := range s.Words {
		for _, g := range w.Groups {
			set[g] = nil
		}
	}
	for g := range s.Groups {
		set[g] = nil
	}
	return SortedKeys(set)
}

// Members returns the words in group g, in natural order.
func (s *Store) Members(g string) []string {
	var out []string
	for _, k := range SortedKeys(s.Words) {
		if contains(s.Words[k].Groups, g) {
			out = append(out, k)
		}
	}
	return out
}

// GramTokens is a gram's target sentence split into words.
func (s *Store) GramTokens(id string) []text.Token {
	return text.Tokens(s.Grams[id].To)
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// AddUnique appends x to xs if not already present.
func AddUnique(xs []string, x string) []string {
	if contains(xs, x) {
		return xs
	}
	return append(xs, x)
}

// Contains reports whether xs holds x.
func Contains(xs []string, x string) bool { return contains(xs, x) }

func tokensOf(s string) []text.Token { return text.Tokens(s) }

func newNorm(rules []string) (*text.Normalizer, error) { return text.NewNormalizer(rules) }

// DateString formats a date, or returns "" when it is unset.
func DateString(d toml.LocalDate) string {
	if d == (toml.LocalDate{}) {
		return ""
	}
	return d.String()
}

// AsMap converts an entry (or any TOML-encodable value) to a generic map using
// the file's field names; unset fields are left out.
func AsMap(v any) (map[string]any, error) { return toMap(v) }
