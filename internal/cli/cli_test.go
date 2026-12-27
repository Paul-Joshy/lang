package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// run executes the CLI with output captured. Prompts are off (no terminal).
func run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var buf bytes.Buffer
	u.out = &buf
	opt = options{}
	code := Run(args)
	return buf.String(), code
}

func TestFlow(t *testing.T) {
	dir := t.TempDir() + "/xx"
	mustRun := func(args ...string) string {
		t.Helper()
		out, code := run(t, append([]string{"-C", dir}, args...)...)
		if code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, code, out)
		}
		return out
	}
	if _, code := run(t, "init", dir, "--target", "xx", "--native", "yy", "--no-git"); code != 0 {
		t.Fatal("init failed")
	}
	mustRun("a", "w", "house", "bo", "-g", "house")
	mustRun("a", "w", "in the house", "bori", "-g", "house")
	mustRun("a", "w", "I", "ka")
	mustRun("-y", "a", "g", "I sit in the house", "ka bori tem", "1 3+4+5 2")
	if out := mustRun("gt", "tem.means"); strings.TrimSpace(out) != "sit" {
		t.Fatalf("gram should have added tem: %q", out)
	}
	mustRun("a", "f", "ka lumi tem", "ka lumo tem")

	out, code := run(t, "-C", dir, "--json", "c", "ka bo tem")
	if code != 1 {
		t.Fatalf("check should exit 1, got %d", code)
	}
	var r map[string]any
	if err := json.Unmarshal([]byte(out), &r); err != nil || r["corrected"] != "ka bori tem" {
		t.Fatalf("check json: %v %s", err, out)
	}
	if _, code := run(t, "-C", dir, "c", "ka bori tem"); code != 0 {
		t.Fatal("correct sentence should exit 0")
	}
	if out := mustRun("fd", "house"); !strings.Contains(out, "bori") {
		t.Fatalf("find: %s", out)
	}
	mustRun("set", "config.alias.aw", "add word")
	mustRun("aw", "cat", "lumo")
	if out := mustRun("gt", "lumo.means"); strings.TrimSpace(out) != "cat" {
		t.Fatalf("alias add: %q", out)
	}
	if _, code := run(t, "-C", dir, "set", "g1.order", "1 2"); code == 0 {
		t.Fatal("bad order should fail")
	}
	if out := mustRun("sh", "house"); !strings.Contains(out, "bo") || !strings.Contains(out, "bori") {
		t.Fatalf("show group: %s", out)
	}
}
