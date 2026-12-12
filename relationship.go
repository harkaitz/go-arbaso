package arbaso

import (
	"fmt"
	"strings"
)

// Relationship describes how two individuals are related, found by
// walking both their ancestor trees (father/mother, recursively) up
// to maxDepth generations and picking the common ancestor reached by
// the shortest combined path (DepthA+DepthB) from both.
type Relationship struct {
	Common *Indi
	// DepthA/DepthB are how many generations back the common ancestor
	// is from a/b respectively (0 means a/b *is* the common ancestor).
	DepthA int
	DepthB int
	// PathA/PathB are the "F"/"M" relative paths (see GetRelated) from
	// a/b down to the common ancestor.
	PathA string
	PathB string
	// ChainA/ChainB are the intermediate ancestors from a/b down to
	// (and including) Common, one entry per generation (eg. ChainA[0]
	// is a's parent, ChainA[1] a's grandparent, ..., ChainA[len-1] ==
	// Common). Empty when DepthA/DepthB is 0 (a/b *is* Common).
	ChainA []*Indi
	ChainB []*Indi
}

// FindRelationship finds the closest common ancestor of a and b (by
// combined generation distance), searching up to maxDepth generations
// back from each. found is false if no common ancestor could be
// found within that depth.
func FindRelationship(a, b *Indi, maxDepth int) (rel *Relationship, found bool) {
	if a == nil || b == nil {
		return nil, false
	}
	pathsA := ancestorPaths(a, maxDepth)
	pathsB := ancestorPaths(b, maxDepth)

	bestKey := ""
	bestTotal := -1
	for key, pa := range pathsA {
		pb, ok := pathsB[key]
		if !ok {
			continue
		}
		total := len(pa.chain) + len(pb.chain)
		if bestTotal < 0 || total < bestTotal {
			bestTotal = total
			bestKey = key
		}
	}
	if bestKey == "" {
		return nil, false
	}

	pa := pathsA[bestKey]
	pb := pathsB[bestKey]
	common := a
	if len(pa.chain) > 0 {
		common = pa.chain[len(pa.chain)-1]
	}
	rel = &Relationship{
		Common: common,
		DepthA: len(pa.chain),
		DepthB: len(pb.chain),
		PathA:  pa.path,
		PathB:  pb.path,
		ChainA: pa.chain,
		ChainB: pb.chain,
	}
	return rel, true
}

// ancestorEntry is what ancestorPaths records for each ancestor
// reached: path is kept only so Relationship.Describe's generation
// math (len(path)) keeps working; chain is the actual list of
// individuals from the start down to this ancestor (chain[len-1] ==
// the ancestor itself), recorded directly as the walk happens rather
// than re-derived afterwards via Indi.GetRelated — which only ever
// follows an individual's *first* FAMC, so it cannot reconstruct a
// path that needed a later FAMC entry (see ancestorPaths below) in
// the first place.
type ancestorEntry struct {
	path  string
	chain []*Indi
}

// ancestorPaths returns, for every ancestor of i reachable within
// maxDepth generations (plus i itself, at ""), an ancestorEntry
// recording both the "F"/"M" relative path (see Indi.GetRelated) from
// i down to it (kept for Relationship.Describe's generation counts)
// and the actual chain of individuals walked to reach it, keyed by a
// stable per-individual identifier. Each individual is only ever
// visited once, via the first (shortest) path found to reach it.
//
// Unlike Indi.GetRelated (which only ever follows an individual's
// *first* FAMC), every FAMC a given ancestor has is explored here:
// some individuals (eg. merged FamilySearch records) end up with more
// than one recorded set of parents, and the blood line actually
// connecting to the other individual being related isn't always the
// first one listed — so relying on FAMC[0] alone can silently miss a
// real, findable common ancestor.
func ancestorPaths(i *Indi, maxDepth int) map[string]ancestorEntry {
	paths := map[string]ancestorEntry{indiKey(i): {path: "", chain: nil}}

	var walk func(cur *Indi, path string, chain []*Indi, depth int)
	walk = func(cur *Indi, path string, chain []*Indi, depth int) {
		if depth > maxDepth {
			return
		}
		famcs, err := cur.Famc()
		if err != nil || len(famcs) == 0 {
			return
		}
		for _, f := range famcs {
			if h, e := f.Husband(); e == nil && h != nil {
				if k := indiKey(h); k != indiKey(i) {
					if _, seen := paths[k]; !seen {
						newChain := append(append([]*Indi{}, chain...), h)
						paths[k] = ancestorEntry{path: path + "F", chain: newChain}
						walk(h, path+"F", newChain, depth+1)
					}
				}
			}
			if w, e := f.Wife(); e == nil && w != nil {
				if k := indiKey(w); k != indiKey(i) {
					if _, seen := paths[k]; !seen {
						newChain := append(append([]*Indi{}, chain...), w)
						paths[k] = ancestorEntry{path: path + "M", chain: newChain}
						walk(w, path+"M", newChain, depth+1)
					}
				}
			}
		}
	}
	walk(i, "", nil, 1)
	return paths
}


// indiKey returns a stable identifier for an individual record: its
// GEDCOM xref (eg. "@I5@"), since Indi values returned by different
// lookups (Husband(), Wife(), ...) are independent copies and can't
// be compared by pointer.
func indiKey(i *Indi) string {
	return i.Val
}

// Describe returns a short human-readable description of how a and b
// (the same two individuals FindRelationship was called with, named
// here nameA/nameB) are related, eg. "nameA is nameB's great-
// grandparent", "siblings", "aunt/uncle or niece/nephew", "1st
// cousins", "2nd cousins once removed".
func (rel *Relationship) Describe(nameA, nameB string) string {
	a, b := rel.DepthA, rel.DepthB
	switch {
	case a == 0 && b == 0:
		return "same individual"
	case a == 0:
		return fmt.Sprintf("%s is %s's %s", nameA, nameB, ancestorNoun(b))
	case b == 0:
		return fmt.Sprintf("%s is %s's %s", nameB, nameA, ancestorNoun(a))
	}

	m := a
	if b < m {
		m = b
	}
	removed := a - b
	if removed < 0 {
		removed = -removed
	}
	cousinDegree := m - 1

	if cousinDegree == 0 {
		switch removed {
		case 0:
			return "siblings"
		case 1:
			return "aunt/uncle or niece/nephew"
		default:
			return strings.Repeat("great-", removed-1) + "aunt/uncle or niece/nephew"
		}
	}

	label := fmt.Sprintf("%s cousins", ordinal(cousinDegree))
	if removed > 0 {
		label += fmt.Sprintf(", %s removed", removedTimes(removed))
	}
	return label
}

// ancestorNoun names the direct-line ancestor relationship n
// generations up: 1=parent, 2=grandparent, 3+=great-...-grandparent.
func ancestorNoun(n int) string {
	switch n {
	case 1:
		return "parent"
	case 2:
		return "grandparent"
	default:
		return strings.Repeat("great-", n-2) + "grandparent"
	}
}

func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
		suffix = "th"
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

func removedTimes(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	default:
		return fmt.Sprintf("%d times", n)
	}
}
