package arbaso

// kinship computes the kinship coefficient φ(x, y): the probability
// that a random allele from x and a random allele from y are
// identical by descent. This is the standard recursive population-
// genetics definition (rather than the classic "Wright's path
// method", which requires manually identifying non-overlapping paths
// through each common ancestor - painful to get right once a
// pedigree has several shared ancestors reappearing at different
// depths on both sides, eg. the Habsburgs):
//
//   - φ(x, x) = 0.5*(1 + F(x)), where F(x) is x's own inbreeding
//     coefficient (see Indi.InbreedingCoefficient) - this is exactly
//     what makes an ancestor's own inbreeding correctly propagate
//     into their descendants' coefficients.
//   - φ(x, y), x != y: expand whichever of x/y is *younger* (later
//     birth year - see yearOf), recursing on that individual's own
//     two parents plus the other, unchanged, argument, eg. when x is
//     younger:
//     φ(x, y) = 0.5*(φ(father(x), y) + φ(mother(x), y)).
//     Expanding the younger individual (rather than always preferring
//     a fixed side) matters a lot in practice: always preferring eg.
//     x would walk x's *entire* lineage down to its founders before
//     ever touching y at all, so a depth budget (maxDepth) gets
//     consumed lopsidedly - potentially leaving y almost no budget to
//     expand into at all, badly undercounting any shared ancestry
//     that only shows up once both sides are expanded a comparable
//     number of generations. Expanding whoever is younger keeps both
//     sides shrinking in step with each other (matching the way real
//     genealogical generations actually interleave), so maxDepth ends
//     up meaning something close to "generations back from the
//     younger of the two", not "total recursive steps across both
//     lineages combined".
//   - Neither x nor y having known parents (both founders) means
//     they're assumed unrelated: φ(x, y) = 0.
//
// memo caches results keyed by the unordered pair of x/y's own GEDCOM
// xref (see indiKey), so a chart-wide computation across many
// overlapping ancestors (eg. the Habsburgs, where the same few
// ancestors reappear on both sides again and again) only ever
// recomputes each actual pair once, however many times it's reached
// through different branches - callers computing this for many
// individuals in the same tree (see collectInbreedingMax/wedgeFill's
// "inbreeding" colorMode) should share one memo across all of them
// for exactly this reason.
//
// maxDepth bounds how many generations back the recursion is allowed
// to expand, treating "ran out of allowed depth" the same as "ran out
// of recorded ancestors" (base case: assumed unrelated, contributes
// 0). This matters for two different reasons:
//
//   - Safety: well-formed GEDCOM ancestor trees are always
//     finite/acyclic, but malformed data (eg. a data-entry error that
//     makes someone their own ancestor) would otherwise recurse
//     forever - maxDepth is always an upper bound regardless.
//   - Performance: this is the main reason to ever pass a value lower
//     than "just large enough to reach every founder". Unlike eg.
//     Warnings/Research (which walk a single ancestor list), kinship
//     explores PAIRS of ancestors, memoized per pair - so for a very
//     deep, densely-connected real pedigree (eg. 20 generations of
//     ordinary genealogy, not even deliberately royal inbreeding) the
//     number of distinct pairs reachable can explode into the
//     hundreds of millions, taking minutes and gigabytes of memory to
//     fully memoize. Capping maxDepth to the range that's actually
//     useful (research on Habsburg-level inbreeding puts the sweet
//     spot around 16 generations - see Álvarez, Ceballos & Quinteiro
//     2009 - with each further generation's contribution roughly
//     halving anyway) keeps this fast while barely affecting the
//     result's accuracy.
func kinship(x, y *Indi, memo map[string]float64, depth, maxDepth int) float64 {
	if x == nil || y == nil {
		return 0
	}
	if depth > maxDepth {
		return 0
	}
	kx, ky := indiKey(x), indiKey(y)
	key := kx + "|" + ky
	if ky < kx {
		key = ky + "|" + kx
	}
	if v, ok := memo[key]; ok {
		return v
	}
	// Seed the memo with 0 before recursing, so a (shouldn't-happen,
	// see maxDepth above) cycle hitting this very same pair again
	// mid-computation reads back a harmless 0 instead of recursing
	// forever.
	memo[key] = 0

	var result float64
	if kx == ky {
		f := kinship(x.GetRelated("F"), x.GetRelated("M"), memo, depth+1, maxDepth)
		result = 0.5 * (1 + f)
	} else {
		xf, xm := x.GetRelated("F"), x.GetRelated("M")
		yf, ym := y.GetRelated("F"), y.GetRelated("M")
		expandX, expandY := xf != nil || xm != nil, yf != nil || ym != nil
		// Prefer expanding whichever of x/y is younger (see doc
		// comment above); fall back to "whichever still has known
		// parents" when both are expandable but birth years are
		// unknown/equal, or when only one side can expand at all.
		if expandX && expandY && yearOf(y) > yearOf(x) {
			expandX, expandY = false, true
		}
		switch {
		case expandX:
			result = 0.5 * (kinship(xf, y, memo, depth+1, maxDepth) + kinship(xm, y, memo, depth+1, maxDepth))
		case expandY:
			result = 0.5 * (kinship(yf, x, memo, depth+1, maxDepth) + kinship(ym, x, memo, depth+1, maxDepth))
		default:
			result = 0
		}
	}
	memo[key] = result
	return result
}

// yearOf returns ind's birth year (falling back to its death year
// when no birth year is recorded), or 0 when neither is known/usable
// - used only to decide which of two individuals is "younger" (see
// kinship's doc comment); an unknown year sorting as 0 (ie. "oldest
// possible") is a deliberately safe default here, since it just makes
// kinship prefer expanding the OTHER side first when one side's age
// can't be determined, rather than risking lopsided recursion on
// unknown data.
func yearOf(ind *Indi) int {
	if ind == nil {
		return 0
	}
	if y, ok := DateIsYear(ind.Birth().Date()); ok {
		return y
	}
	if y, ok := DateIsYear(ind.Death().Date()); ok {
		return y
	}
	return 0
}

// defaultKinshipDepth is the maxDepth used by the no-depth-argument
// public API (Indi.InbreedingCoefficient, Kinship): deep enough to
// match the published reference figure for Carlos II of Spain's
// inbreeding coefficient (~16 generations), generous enough for
// ordinary (non-royal) genealogies to reach their actual founders
// well before hitting the cap, while still bounding the worst-case
// pair-explosion cost (see kinship's doc comment) to something that
// finishes in a reasonable time even on very deep real pedigrees.
// Callers who need a different tradeoff (eg. a quick/shallow estimate
// on a huge file, or pushing past 20 generations deliberately) should
// use InbreedingCoefficientDepth/KinshipDepth instead.
const defaultKinshipDepth = 20

// inbreedingCoefficient returns i's own inbreeding coefficient F(i) =
// φ(father(i), mother(i)) (see kinship), using/populating the given
// shared memo (see kinship's own doc comment on why sharing it across
// many individuals matters). Returns 0 when i is nil or either parent
// is unknown (no inbreeding measurable from the data at hand).
func (i *Indi) inbreedingCoefficient(memo map[string]float64, maxDepth int) float64 {
	if i == nil {
		return 0
	}
	return kinship(i.GetRelated("F"), i.GetRelated("M"), memo, 0, maxDepth)
}

// InbreedingCoefficient returns i's own inbreeding coefficient F(i):
// the probability that i's two alleles at a random locus are
// identical by descent, computed as the kinship coefficient (see
// kinship) of i's own two parents. 0 means "no inbreeding detectable
// from the recorded ancestry" (either genuinely unrelated parents, or
// simply not enough recorded ancestry to tell); common real-world
// values are tiny fractions (eg. first cousins' children land around
// 0.0625 = 1/16); the famously inbred Habsburgs (eg. Carlos II of
// Spain) are a rare case reaching values comparable to a sibling or
// parent-child pairing (0.25+). Each call starts its own fresh memo,
// so computing this for many individuals in the same tree is better
// done via a shared memo (see inbreedingCoefficient) instead of
// calling this repeatedly. Uses defaultKinshipDepth - see
// InbreedingCoefficientDepth to control that tradeoff directly (eg.
// on a very deep/large GEDCOM where even defaultKinshipDepth is too
// slow, or to deliberately push past it).
func (i *Indi) InbreedingCoefficient() float64 {
	return i.inbreedingCoefficient(map[string]float64{}, defaultKinshipDepth)
}

// InbreedingCoefficientDepth is InbreedingCoefficient with an explicit
// maxDepth (see kinship's doc comment on what it controls and why it
// matters for performance on deep/large pedigrees).
func (i *Indi) InbreedingCoefficientDepth(maxDepth int) float64 {
	return i.inbreedingCoefficient(map[string]float64{}, maxDepth)
}

// Kinship returns the kinship coefficient φ(x, y) between any two
// individuals (see kinship): the probability that a random allele
// from x and a random allele from y are identical by descent. This is
// the general-purpose "how related are these two people" query -
// Indi.InbreedingCoefficient is just the special case φ(father(i),
// mother(i)). A value of 0 means "no relation detectable from the
// recorded ancestry" (either genuinely unrelated, or not enough
// recorded ancestry to tell); reference values for commonly-named
// relationships: full siblings or parent-child = 0.25, half-siblings/
// uncle-niece/double-first-cousins = 0.125, first cousins = 0.0625.
// x and y may be the same individual, in which case this returns
// 0.5*(1+F(x)) (their own self-kinship, reflecting their own
// inbreeding coefficient). Uses defaultKinshipDepth - see
// KinshipDepth to control that tradeoff directly.
func Kinship(x, y *Indi) float64 {
	return kinship(x, y, map[string]float64{}, 0, defaultKinshipDepth)
}

// KinshipDepth is Kinship with an explicit maxDepth (see kinship's doc
// comment on what it controls and why it matters for performance on
// deep/large pedigrees).
func KinshipDepth(x, y *Indi, maxDepth int) float64 {
	return kinship(x, y, map[string]float64{}, 0, maxDepth)
}

// AncestryStats walks i's whole known ancestor tree and returns:
//
//   - depth: how many generations back the recorded data actually
//     reaches, i.e. the deepest generation at which *any* ancestor is
//     still present (1 = i's own parents, 2 = grandparents, etc.).
//     This is NOT "every slot at that generation is filled" (real
//     genealogical data is rarely that tidy) - it's just "the
//     recursion found something at least this deep somewhere" - so
//     it's an upper bound on how far back the data goes, not a
//     guarantee of completeness.
//   - count: the total number of distinct known ancestors reached
//     (shared ancestors, eg. through pedigree collapse, counted once).
//
// This is meant as a rough confidence/quality indicator alongside a
// Kinship/InbreedingCoefficient result: a low coefficient computed
// from a shallow, sparse ancestry (eg. depth=3, count=6) is far less
// trustworthy than the same low coefficient computed from a deep,
// dense one (eg. depth=10, count=500) - in the shallow case, a real
// shared ancestor could simply be sitting just beyond the recorded
// data, invisible to the computation.
func (i *Indi) AncestryStats(maxDepth int) (depth, count int) {
	if i == nil {
		return 0, 0
	}
	visited := map[string]bool{}
	var walk func(ind *Indi, d int)
	walk = func(ind *Indi, d int) {
		if ind == nil || d > maxDepth {
			return
		}
		k := indiKey(ind)
		if visited[k] {
			return
		}
		visited[k] = true
		count++
		if d > depth {
			depth = d
		}
		walk(ind.GetRelated("F"), d+1)
		walk(ind.GetRelated("M"), d+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return
}

// GenerationCompleteness reports, for one ancestor generation (1 =
// parents, 2 = grandparents, ...), how many ancestor slots are
// actually known (Known) out of the 2^Generation slots that exist in
// a full binary pedigree at that depth (Possible), eg. Possible=2 for
// generation 1 (father+mother), 4 for generation 2, and so on, plus
// the average birth/marriage/death year recorded for that generation
// (0 when none of the known slots/couples carry that date).
//
// Known only counts a slot once even when the same person fills more
// than one of them through pedigree collapse (eg. cousin marriages
// repeating an ancestor on both sides), since pedigree *completeness*
// is about how much of the family tree's structure is documented, not
// about how many distinct individuals were found - a cousin marriage
// legitimately fills two slots with the same person, and that's a
// correct, complete pedigree at that point, not an incomplete one.
// AvgBirth/AvgDeath follow the same per-slot counting (so a pedigree-
// collapsed ancestor's dates are averaged in once per slot they fill),
// while AvgMarriage is naturally per-couple (one marriage per pair of
// slots) since it comes from the family record shared by both.
type GenerationCompleteness struct {
	Generation  int
	Known       int
	Possible    int
	AvgBirth    float64
	AvgMarriage float64
	AvgDeath    float64
}

// Percent returns Known/Possible as a percentage (0 when Possible is
// 0, which can't actually happen for Generation >= 1 but avoids a
// division by zero defensively).
func (g GenerationCompleteness) Percent() float64 {
	if g.Possible == 0 {
		return 0
	}
	return 100 * float64(g.Known) / float64(g.Possible)
}

// AncestryCompleteness walks i's ancestor tree up to maxDepth
// generations and returns one GenerationCompleteness entry per
// generation from 1 to maxDepth (even generations where nothing at
// all is known, so callers get a full, contiguous curve to print or
// chart rather than having to fill in gaps themselves). This is the
// standard genealogical "pedigree completeness" metric: unlike
// AncestryStats's single overall depth/count, it shows exactly which
// generations are well documented and which have started thinning
// out, which is far more actionable for deciding where to research
// next.
func (i *Indi) AncestryCompleteness(maxDepth int) []GenerationCompleteness {
	known := make([]int, maxDepth+1) // index by generation, 1-based
	birthSum := make([]int, maxDepth+1)
	birthCount := make([]int, maxDepth+1)
	deathSum := make([]int, maxDepth+1)
	deathCount := make([]int, maxDepth+1)
	marriageSum := make([]int, maxDepth+1)
	marriageCount := make([]int, maxDepth+1)

	addDates := func(ind *Indi, d int) {
		if ind == nil {
			return
		}
		if y, ok := DateIsYear(ind.Birth().Date()); ok {
			birthSum[d] += y
			birthCount[d]++
		}
		if y, ok := DateIsYear(ind.Death().Date()); ok {
			deathSum[d] += y
			deathCount[d]++
		}
	}

	if i != nil {
		// walk mirrors GetRelated("F")/("M")'s own traversal (child's
		// first FAMC's husband/wife), but goes through the family
		// record directly (rather than through GetRelated twice) so the
		// couple's shared marriage date - only available on the family,
		// not on either individual - can be picked up alongside their
		// own birth/death dates.
		var walk func(child *Indi, d int)
		walk = func(child *Indi, d int) {
			if child == nil || d > maxDepth {
				return
			}
			famcs, err := child.Famc()
			if err != nil || len(famcs) == 0 {
				return
			}
			f := famcs[0]
			husb, _ := f.Husband()
			wife, _ := f.Wife()
			if husb != nil {
				known[d]++
				addDates(husb, d)
			}
			if wife != nil {
				known[d]++
				addDates(wife, d)
			}
			if husb != nil || wife != nil {
				if y, ok := DateIsYear(f.Marriage().Date()); ok {
					marriageSum[d] += y
					marriageCount[d]++
				}
			}
			walk(husb, d+1)
			walk(wife, d+1)
		}
		walk(i, 1)
	}

	avg := func(sum, count int) float64 {
		if count == 0 {
			return 0
		}
		return float64(sum) / float64(count)
	}

	out := make([]GenerationCompleteness, maxDepth)
	possible := 2
	for g := 1; g <= maxDepth; g++ {
		out[g-1] = GenerationCompleteness{
			Generation:  g,
			Known:       known[g],
			Possible:    possible,
			AvgBirth:    avg(birthSum[g], birthCount[g]),
			AvgMarriage: avg(marriageSum[g], marriageCount[g]),
			AvgDeath:    avg(deathSum[g], deathCount[g]),
		}
		possible *= 2
	}
	return out
}
