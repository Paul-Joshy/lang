package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"

	"lang/internal/store"
)

func getCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <address>",
		Aliases: []string{"gt"},
		Short:   "Print one value, e.g. g3.order or words.dog.means",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			a, err := s.ParseAddress(args[0])
			if err != nil {
				return err
			}
			v, err := s.Get(a)
			if err != nil {
				return err
			}
			if opt.json {
				return printJSON(v)
			}
			return printValue(v)
		},
	}
}

func printValue(v any) error {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			fmt.Fprintln(u.out, e)
		}
	case map[string]any:
		b, err := toml.Marshal(x)
		if err != nil {
			return err
		}
		fmt.Fprint(u.out, string(b))
	default:
		fmt.Fprintln(u.out, x)
	}
	return nil
}

func catCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "cat <entry>",
		Aliases: []string{"ct"},
		Short:   "Print an entry exactly as stored",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			a, err := s.ParseAddress(args[0])
			if err != nil {
				return err
			}
			if len(a.Path) > 0 {
				return fmt.Errorf("cat prints whole entries; use: lang get %s", args[0])
			}
			if a.File == store.ConfigFile {
				b, err := os.ReadFile(filepath.Join(s.Dir, store.ConfigFile))
				if err != nil {
					return err
				}
				fmt.Fprint(u.out, string(b))
				return nil
			}
			out, err := encodeEntry(s, a)
			if err != nil {
				return err
			}
			fmt.Fprint(u.out, out)
			return nil
		},
	}
}

func encodeEntry(s *store.Store, a store.Address) (string, error) {
	switch a.File {
	case store.WordsFile:
		return store.EncodeEntry(a.Entry, s.Words[a.Entry])
	case store.GramsFile:
		return store.EncodeEntry(a.Entry, s.Grams[a.Entry])
	case store.FixesFile:
		return store.EncodeEntry(a.Entry, s.Fixes[a.Entry])
	case store.GroupsFile:
		return store.EncodeEntry(a.Entry, s.Groups[a.Entry])
	}
	return "", fmt.Errorf("cannot cat %s", a.File)
}

func setCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <address> <value>",
		Short: "Change one value (lists take commas; empty value removes the field)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			a, err := s.ParseAddress(args[0])
			if err != nil {
				return err
			}
			if err := s.Set(a, args[1]); err != nil {
				return err
			}
			if err := s.SaveAndCommit(fmt.Sprintf("set %s = %s", args[0], args[1]), a.File); err != nil {
				return err
			}
			v, _ := s.Get(a)
			b, _ := toml.Marshal(map[string]any{"v": v})
			shown := strings.TrimSpace(strings.TrimPrefix(string(b), "v = "))
			u.printf("%s %s = %s\n", u.green("✓"), args[0], shown)
			return nil
		},
	}
}

func dumpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dump [words|grams|fixes|groups|config]",
		Short: "Print a whole file, or everything",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			all := map[string]any{
				"words": s.Words, "grams": s.Grams, "fixes": s.Fixes, "groups": s.Groups, "config": s.Config,
			}
			names := []string{"config", "words", "grams", "fixes", "groups"}
			if len(args) == 1 {
				if _, ok := all[args[0]]; !ok {
					return fmt.Errorf("unknown file %q (words, grams, fixes, groups, config)", args[0])
				}
				names = []string{args[0]}
			}
			if opt.json {
				js := map[string]any{}
				for _, n := range names {
					m, err := store.AsMap(all[n])
					if err != nil {
						return err
					}
					js[n] = m
				}
				if len(names) == 1 {
					return printJSON(js[names[0]])
				}
				return printJSON(js)
			}
			for i, n := range names {
				file := n + ".toml"
				if n == "config" {
					file = store.ConfigFile
				}
				b, err := os.ReadFile(filepath.Join(s.Dir, file))
				if err != nil {
					return err
				}
				if len(names) > 1 {
					if i > 0 {
						fmt.Fprintln(u.out)
					}
					fmt.Fprintf(u.out, "# %s\n", file)
				}
				fmt.Fprint(u.out, string(b))
			}
			return nil
		},
	}
}
