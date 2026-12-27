// Package cli wires the commands together.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"lang/internal/store"
)

type options struct {
	dir     string
	json    bool
	plain   bool
	noColor bool
	yes     bool
}

var opt options

// ui handles output styling and questions.
type ui struct {
	out   io.Writer
	in    *bufio.Reader
	tty   bool // stdin is a terminal
	color bool
}

var u = &ui{out: os.Stdout, in: bufio.NewReader(os.Stdin)}

func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

func (u *ui) style(code, s string) string {
	if !u.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func (u *ui) green(s string) string  { return u.style("32", s) }
func (u *ui) red(s string) string    { return u.style("31", s) }
func (u *ui) yellow(s string) string { return u.style("33", s) }
func (u *ui) dim(s string) string    { return u.style("2", s) }
func (u *ui) bold(s string) string   { return u.style("1", s) }

func (u *ui) printf(format string, a ...any) { fmt.Fprintf(u.out, format, a...) }

// readLine reads one line; ok is false at end of input.
func (u *ui) readLine(prompt string) (string, bool) {
	u.printf("%s", prompt)
	line, err := u.in.ReadString('\n')
	if err != nil && line == "" {
		if u.tty {
			u.printf("\n")
		}
		return "", false
	}
	return strings.TrimRight(line, "\r\n"), true
}

// confirm asks a yes/no question defaulting to yes. Without a terminal it
// answers no unless -y was given, so scripts never block.
func (u *ui) confirm(q string) bool {
	if opt.yes {
		u.printf("%s %s\n", q, u.dim("[y]"))
		return true
	}
	if !u.tty {
		return false
	}
	ans, ok := u.readLine(q + " [Y/n] ")
	if !ok {
		return false
	}
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "" || ans == "y" || ans == "yes"
}

func openStore() (*store.Store, error) {
	start := opt.dir
	if start == "" {
		start = "."
	}
	dir, err := store.Discover(start)
	if err != nil {
		return nil, err
	}
	return store.Open(dir)
}

// exitError carries an exit status without printing anything extra.
type exitError struct{ code int }

func (e exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "lang",
		Short:         "A language notebook that learns along with you",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			u.tty = isTerminal(os.Stdin)
			u.color = !opt.noColor && !opt.plain && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		},
	}
	pf := root.PersistentFlags()
	pf.StringVarP(&opt.dir, "dir", "C", "", "language directory to use")
	pf.BoolVar(&opt.json, "json", false, "JSON output (read commands)")
	pf.BoolVar(&opt.plain, "plain", false, "tab-separated output, no colour")
	pf.BoolVar(&opt.noColor, "no-color", false, "no colour")
	pf.BoolVarP(&opt.yes, "yes", "y", false, "accept suggestions without asking")

	root.AddCommand(initCmd(), addCmd(), groupCmd(),
		lsCmd(), showCmd(), findCmd(), logCmd(), statusCmd(), statsCmd(), mistakesCmd(),
		getCmd(), catCmd(), setCmd(), dumpCmd(),
		reviewCmd(), checkCmd(), writeCmd())
	return root
}

// expandAlias replaces a user alias from config.toml with its expansion.
func expandAlias(args []string) []string {
	dir := "."
	first := -1
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-C" || a == "--dir" {
			if i+1 < len(args) {
				dir = args[i+1]
			}
			i++
			continue
		}
		if strings.HasPrefix(a, "--dir=") {
			dir = strings.TrimPrefix(a, "--dir=")
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		first = i
		break
	}
	if first < 0 {
		return args
	}
	d, err := store.Discover(dir)
	if err != nil {
		return args
	}
	s, err := store.Open(d)
	if err != nil {
		return args
	}
	exp, ok := s.Config.Alias[args[first]]
	if !ok {
		return args
	}
	out := append([]string{}, args[:first]...)
	out = append(out, strings.Fields(exp)...)
	return append(out, args[first+1:]...)
}

// Run executes the CLI and returns the process exit status.
func Run(args []string) int {
	root := newRoot()
	root.SetArgs(expandAlias(args))
	if err := root.Execute(); err != nil {
		var ee exitError
		if errors.As(err, &ee) {
			return ee.code
		}
		fmt.Fprintln(os.Stderr, "lang:", err)
		return 1
	}
	return 0
}
