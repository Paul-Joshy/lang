# lang — spec

A command-line tool that learns a language along with you. You teach it words,
sentence pairs and corrections; it checks your writing and quizzes you, using only
what you taught it. No grammar terms anywhere: the tool works with **words**,
**groups** of related words, **sentence pairs** with word order, and **fixes**.

Status markers: **[v1]** is in the MVP, **[later]** is planned.

---

## 1. Language directories

Each language lives in its own directory, found like git finds `.git`:

```
~/lang/
  ml/                     # lang init --target ml --native en
    .lang/config.toml     # settings (marks the directory)
    words.toml            # words and their meanings
    grams.toml            # sentence pairs + word order
    fixes.toml            # corrections
    groups.toml           # optional notes on groups
    review.log            # every review answer, append-only
  en/                     # lang init --target en --native ml
```

- Commands use the nearest directory above the current one that holds `.lang/config.toml`.
- `-C <dir>` picks a directory explicitly, as in git.
- `lang init` runs `git init` unless the directory is already inside a git repo.
- Every change is committed automatically (turn off with `autocommit = false`).

## 2. File formats (TOML)

Files hold only what you taught. Anything worked out from them is recomputed.
The tool writes entries in a stable order (natural sort: `g2` before `g10`) so git
diffs show only real changes. Comments in data files are not preserved; use `note`.

The code knows nothing about any particular language. Everything language-specific
is configuration you write. Word examples in this spec are illustrations only.

### `.lang/config.toml`
`lang init` writes this with every list empty:
```toml
target = "xx"
native = "yy"

[spelling]            # spellings treated as the same when matching
same = []             # e.g. ["ph=f", "double-letters"]

[meaning]
ignore = []           # native words skipped when comparing meanings, e.g. ["the", "a"]

[similar]
shared = 4            # words sharing a beginning or ending this long count as similar

[alias]               # your own short forms
aw = "add word"
```
Spelling rules: `x=y` rewrites `x` to `y` before comparing; `double-letters`
collapses repeated letters. Rules apply in order. Stored spellings are never
changed; this only affects matching.

### `words.toml` — keyed by the target-language word
```toml
[veettil]
means  = ["in the house"]
groups = ["house"]
added  = 2026-12-02
note   = "optional"
```

### `grams.toml` — sentence pairs, keyed `g1`, `g2`, …
```toml
[g3]
from  = "I came from the house"
to    = "njaan veettilninnu vannu"
order = "1 3+4+5 2"
added = 2026-12-01
```
`order` has one field per word of `to`, giving the position(s) of the matching
word(s) in `from`. `+` joins several; `-` means no counterpart. Fields are separated
by spaces or commas; a digits-only string like `1243` is read one digit per word.
`order` is optional.

### `fixes.toml` — corrections, keyed `f1`, `f2`, …
```toml
[f2]
wrong = "njaan veedilninnu vannu"
right = "njaan veettilninnu vannu"
note  = "optional"
added = 2026-12-01
```

### `groups.toml` — optional notes; membership lives on the words
```toml
[house]
note = "veedu and its forms"
```

### `review.log` — tab-separated, append-only
```
2026-12-02T09:14:00+05:30	g3	ok
2026-12-02T09:15:00+05:30	veettil	miss	veedil
```

## 3. Commands

Argument order is always **native first, then target**.

### Teaching
| Command | Short | |
|---|---|---|
| `lang init [dir] --target ml --native en` | | Create a language directory **[v1]** |
| `lang add word <native> <target> [-g group]… [--note]` | `a w` | Add a word, or add a meaning to an existing one; suggests groups for similar words **[v1]** |
| `lang add gram <native> <target> [order] [--note]` | `a g` | Add a sentence pair; offers to add unknown words using the order **[v1]** |
| `lang add fix <wrong> <right> [--note]` | `a f` | Record a correction **[v1]** |
| `lang group <name> [word…] [--note]` | `gp` | Put words into a group (or show it) **[v1]** |

### Reading
| Command | Short | |
|---|---|---|
| `lang ls [words\|grams\|fixes\|groups] [-g group]` | `l` (`w`,`g`,`f`,`gp`) | List entries **[v1]** |
| `lang show <word\|group\|gN\|fN>` | `sh` | Everything about one item **[v1]** |
| `lang find <text>` | `fd` | Search spelling (variant-tolerant), meaning, groups, sentences **[v1]** |
| `lang log [-n N]` | `lg` | What you taught, from git history **[v1]** |
| `lang status` | `st` | Due reviews, uncommitted edits, counts **[v1]** |
| `lang stats` | | Progress numbers **[v1]** |
| `lang mistakes` | `m` | Most-missed items and recorded fixes **[v1]** |
| `lang translate <sentence>` | `tr` | Translate using only what you know **[later]** |
| `lang why <thing>` | | Explain a suggestion and its sources **[later]** |

### Exact data (plumbing)
Addresses are `file.entry.field`; the file can be left out when the entry is
unique: `naaya.means`, `g3.order`, `config.spelling.same`, `words."the dog's"`.

| Command | Short | |
|---|---|---|
| `lang get <address>` | `gt` | Print one value (lists one item per line) **[v1]** |
| `lang cat <entry>` | `ct` | Print an entry exactly as stored **[v1]** |
| `lang set <address> <value>` | | Change one value; lists take commas; validated, then committed **[v1]** |
| `lang dump [file] [--json]` | | Print a whole file, or everything **[v1]** |
| `lang edit <entry>` | `e` | Edit one entry in `$EDITOR` **[later]** |

### Practice
| Command | Short | |
|---|---|---|
| `lang review [-n N]` | `r` | Quiz due words and sentences **[v1]** |
| `lang check <sentence>` | `c` | Check one sentence **[v1]** |
| `lang write` | `wr` | Check sentences as you type them **[v1]** |

### Global flags
`-C <dir>`, `--json` (read commands), `--plain` (tab-separated, no colour),
`--no-color` (also honours `NO_COLOR`), `-y` (accept suggestions without asking).

## 4. Behaviour

**Matching.** Words are compared after lowercasing and applying the spelling
rules. Fuzzy suggestions use edit distance on the normalised forms.

**Check** reports, per word:
1. **Fix** — the word was corrected before in the same spot (a neighbouring word
   matches the recorded fix). Cites `fN`.
2. **Group** — the word is a known word, but a sentence pair uses a different word
   from the same group next to the same neighbour, and never this word. Cites `gN`.
3. **Unknown** — not in words or any sentence pair; suggests the closest known
   words. Capitalised words after the first are treated as names and skipped.
4. **Spelling hint** — known, but spelled differently from the stored form.

A whole sentence that matches a sentence pair is reported as such. Fixes and group
suggestions are applied to produce a corrected sentence.

**Review.** Items are words (prompt: meaning → type the word) and sentence pairs
(prompt: native sentence → type the translation). Answers are compared after
spelling normalisation; for a word, any word sharing a meaning is accepted.
Spacing: a correct answer moves the item up a box
(now → 1d → 3d → 7d → 14d → 30d → 60d); a miss resets it and brings it back in
10 minutes. State is replayed from `review.log`.

**Group suggestions on add.** Words are similar when their normalised forms share
a beginning or an ending of at least `similar.shared` letters, or their meanings
share a word not in `meaning.ignore`. Groups
of similar words are offered (`-y` accepts; without a terminal, a hint is printed).

## 5. Later
- Guessing `order` from known words; learned word-order patterns.
- `translate`, `why`, `edit`, pager for long output.
- Code as a language: token splitting, nesting (brackets, indentation).
- Syllable splitting for other scripts.
