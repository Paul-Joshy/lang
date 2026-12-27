package check

import (
	"testing"

	"lang/internal/store"
)

// Made-up language: "ka" = I, "bo"/"bori"/"bosa" = house group, "tem" = sit.
func fixture(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	if err := store.Init(dir, "xx", "yy", false); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Config.Spelling.Same = []string{"double-letters"}
	s.Save(store.ConfigFile)
	s, _ = store.Open(dir)
	s.Words["ka"] = &store.Word{Means: []string{"I"}}
	s.Words["bo"] = &store.Word{Means: []string{"house"}, Groups: []string{"house"}}
	s.Words["bori"] = &store.Word{Means: []string{"in the house"}, Groups: []string{"house"}}
	s.Words["bosa"] = &store.Word{Means: []string{"of the house"}, Groups: []string{"house"}}
	s.Words["tem"] = &store.Word{Means: []string{"sit"}}
	s.Words["lumo"] = &store.Word{Means: []string{"cat"}}
	s.Grams["g1"] = &store.Gram{From: "I sit in the house", To: "ka bori tem"}
	s.Fixes["f1"] = &store.Fix{Wrong: "ka lumi tem", Right: "ka lumo tem"}
	return s
}

func kinds(r Result) []Kind {
	var k []Kind
	for _, f := range r.Findings {
		k = append(k, f.Kind)
	}
	return k
}

func TestWholeMatch(t *testing.T) {
	r := Check(fixture(t), "Ka bori tem.")
	if r.Match != "g1" || r.Errors() || len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestGroupSibling(t *testing.T) {
	r := Check(fixture(t), "ka bo tem")
	if len(r.Findings) != 1 || r.Findings[0].Kind != Group || r.Findings[0].Suggest != "bori" || r.Findings[0].Source != "g1" {
		t.Fatalf("%+v", r.Findings)
	}
	if r.Corrected != "ka bori tem" {
		t.Fatalf("corrected %q", r.Corrected)
	}
}

func TestFixRepeats(t *testing.T) {
	r := Check(fixture(t), "ka lumi tem")
	if len(r.Findings) != 1 || r.Findings[0].Kind != Fix || r.Findings[0].Suggest != "lumo" {
		t.Fatalf("%+v", r.Findings)
	}
}

func TestUnknownAndClose(t *testing.T) {
	r := Check(fixture(t), "ka lumu tem")
	if len(r.Findings) != 1 || r.Findings[0].Kind != Unknown {
		t.Fatalf("%+v", r.Findings)
	}
	if c := r.Findings[0].Close; len(c) == 0 || c[0].Word != "lumo" {
		t.Fatalf("close: %+v", c)
	}
}

func TestSpellingHintAndNames(t *testing.T) {
	r := Check(fixture(t), "kka bori tem Zed")
	k := kinds(r)
	if len(k) != 1 || k[0] != Spelling || r.Findings[0].Suggest != "ka" {
		t.Fatalf("%+v", r.Findings)
	}
}
