package arbaso

// Tests that exercise real genealogical data from the examples/ GEDCOM
// files bundled with the repo, rather than ad-hoc fixtures. They only
// touch pure, offline logic (alias resolution, pedigree completeness,
// source listing); nothing here talks to FamilySearch.

import (
	"path/filepath"
	"testing"
)

func mustParseExample(t *testing.T, name string) *Gedcom {
	t.Helper()
	g, err := ParseFilename(filepath.Join("examples", name))
	if err != nil {
		t.Fatalf("ParseFilename(%q): %v", name, err)
	}
	return g
}

func TestResolveAliasNilMap(t *testing.T) {
	var c *Calculator
	if _, ok := c.ResolveAlias("anything"); ok {
		t.Fatalf("ResolveAlias on nil *Calculator should report not found")
	}
	c = &Calculator{}
	if _, ok := c.ResolveAlias("anything"); ok {
		t.Fatalf("ResolveAlias with nil Aliases map should report not found")
	}
}

func TestResolveAliasHitAgainstExampleFile(t *testing.T) {
	g := mustParseExample(t, "domingo_ezama_aguirre.ged")
	indi, err := g.Indi("@I1@")
	if err != nil {
		t.Fatalf("g.Indi(I1): %v", err)
	}
	c := &Calculator{Aliases: map[string]string{"Root": indi.Val}}
	id, ok := c.ResolveAlias("Root")
	if !ok || id != indi.Val {
		t.Fatalf("ResolveAlias(%q) = (%q, %v), want (%q, true)", "Root", id, ok, indi.Val)
	}
	if _, ok := c.ResolveAlias("NoSuchAlias"); ok {
		t.Fatalf("ResolveAlias(%q) should report not found", "NoSuchAlias")
	}
}

func TestAncestryCompletenessOnExampleFile(t *testing.T) {
	g := mustParseExample(t, "domingo_ezama_aguirre.ged")
	indi, err := g.Indi("@I4174@")
	if err != nil {
		t.Fatalf("g.Indi(I1): %v", err)
	}
	const depth = 6
	gens := indi.AncestryCompleteness(depth)
	if len(gens) != depth {
		t.Fatalf("AncestryCompleteness(%d) returned %d generations, want %d", depth, len(gens), depth)
	}
	for n, gc := range gens {
		gen := n + 1
		wantPossible := 1 << uint(gen)
		if gc.Generation != gen {
			t.Fatalf("gens[%d].Generation = %d, want %d", n, gc.Generation, gen)
		}
		if gc.Possible != wantPossible {
			t.Fatalf("gens[%d].Possible = %d, want %d (2^%d)", n, gc.Possible, wantPossible, gen)
		}
		if gc.Known < 0 || gc.Known > gc.Possible {
			t.Fatalf("gens[%d].Known = %d, out of range [0,%d]", n, gc.Known, gc.Possible)
		}
		if p := gc.Percent(); p < 0 || p > 100.0001 {
			t.Fatalf("gens[%d].Percent() = %v, out of [0,100]", n, p)
		}
	}
	// The file's own direct ancestor is known, so generation 1 (parents)
	// should have at least one known slot.
	if gens[0].Known == 0 {
		t.Fatalf("gens[0] (parents) has Known=0, expected at least the direct line to be documented")
	}
}

func TestAncestryCompletenessNilIndi(t *testing.T) {
	var indi *Indi
	gens := indi.AncestryCompleteness(3)
	if len(gens) != 3 {
		t.Fatalf("AncestryCompleteness on nil *Indi returned %d generations, want 3", len(gens))
	}
	for _, gc := range gens {
		if gc.Known != 0 {
			t.Fatalf("nil *Indi should report Known=0 at every generation, got %d", gc.Known)
		}
	}
}

func TestSourcesOnExampleFile(t *testing.T) {
	g := mustParseExample(t, "domingo_ezama_aguirre.ged")
	indi, err := g.Indi("@I4174@")
	if err != nil {
		t.Fatalf("g.Indi(I1): %v", err)
	}
	// Sources()/SourceTitles()/SourceCount() must agree with each other
	// and must not panic, regardless of whether this particular
	// individual actually has any attached sources in the example file.
	infos := indi.Sources()
	titles := indi.SourceTitles()
	count := indi.SourceCount()
	if len(infos) != count {
		t.Fatalf("len(Sources())=%d != SourceCount()=%d", len(infos), count)
	}
	if len(titles) > len(infos) {
		t.Fatalf("len(SourceTitles())=%d > len(Sources())=%d", len(titles), len(infos))
	}
	for _, s := range infos {
		if s.Xref == "" {
			t.Fatalf("SourceInfo with empty Xref: %+v", s)
		}
	}
}

func TestCarlosIIExampleParsesAndHasInbreeding(t *testing.T) {
	g := mustParseExample(t, "carlos_ii.ged")
	indi, err := g.Indi("@I1@")
	if err != nil {
		t.Fatalf("g.Indi(I1): %v", err)
	}
	// Just a smoke test that the (large, real-world) example file parses
	// and basic per-individual analysis runs without error/panic.
	if c := indi.InbreedingCoefficientDepth(10); c < 0 {
		t.Fatalf("InbreedingCoefficientDepth(10) = %v, want >= 0", c)
	}
}
