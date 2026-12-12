# NAME

arbaso - Command line local family tree maintenance and report generation tool.

# SYNOPSIS

    arbaso [CONFIG_OPTIONS...] OPERATIONS...

    arbaso select:name=NAME,surname=SURNAME summary
    arbaso select:ABCD-123 tree:7
    arbaso familysearch:a=6,o=arbaso.ged

# DESCRIPTION

**arbaso** is a command line tool to explore and maintain a family tree
stored as a GEDCOM file. It can search individuals, print summaries
and flat tree listings, generate text/SVG reports from templates
(including fan and pedigree charts), detect data inconsistencies
("warnings"), keep track of pending genealogical research, and
download/grow a tree directly from FamilySearch into a GEDCOM file.

"Arbaso" is Basque for "family tree"/"lineage".

Operations are applied in order, left to right, and work on a list of
individuals built incrementally by `select`.

# CONFIGURING YOUR TREE

Rather than passing `-i`/`-c`/`-r` on every invocation, it is strongly
recommended to set up a persistent configuration directory (defaults
to `~/.config/arbaso/`, overridable via `$ARBASO_GEDFILE`,
`$ARBASO_CONFIG` and `$ARBASO_RESEARCH`), containing:

- **`arbaso.ged`**: your GEDCOM file, either hand-maintained or
  produced/grown by the `familysearch` operation.
- **`arbaso.json`**: the main configuration file (see "CONFIGURATION
  FILE" below). This is where you set lifespan/warning-silencing
  rules, name/place style shrinking, and the FamilySearch download
  defaults (username, starting individuals/files, ascend/descend
  depth, siblings/marriage), so they don't need to be repeated on
  every command line.
- **`research.csv`**: a per-individual research/ignore file (see
  "RESEARCH FILE" below), generated/updated with the `researchfile`
  operation and then hand-edited.

# OPTIONS

    -i, --input GEDFILE   : GED file to explore. Precedence: -i/--input flag,
                            then $ARBASO_GEDFILE, then the config file's
                            "GedFile" field, then ~/.config/arbaso/arbaso.ged.
    -c, --config CONFIG   : Configuration file. Precedence: -c/--config
                            flag, then $ARBASO_CONFIG, then
                            ~/.config/arbaso/arbaso.json.
    -r, --research RESEARCH : Research/ignore file. Precedence: -r/--research
                            flag, then $ARBASO_RESEARCH, then
                            ~/.config/arbaso/research.csv.
    -h, --help             : Show a short usage summary.
    --dry-run              : For write-producing operations (fan, pedigree,
                            trunkgraph, rosegraph, researchfile, familysearch),
                            print a one-line "[dry-run] ..." summary of what
                            would be written instead of actually writing it.
                            Read-only operations (summary, tree, warnings,
                            research, inbreeding, relatedness, relationship,
                            select, help) are unaffected.
    --bash-completion      : Print a bash completion script to stdout and
                            exit (completes operation names). Install with
                            `arbaso --bash-completion >> ~/.bashrc` (or save
                            its output to a file sourced from your shell rc).

# OPERATIONS

Every operation below that takes a `DEPTH` as its first, bare
(key-less) argument also accepts the equivalent `depth=N` key=value
form anywhere in its argument list (eg. `pedigree:8,color=town` and
`pedigree:depth=8,color=town` are equivalent); an explicit `depth=N`
always wins over a bare positional value if both are given.
`help:OPERATION` (or, equivalently, `help OPERATION` as a separate
word) prints just that operation's short description, eg. `arbaso help
pedigree`. Plain `help` (no argument) lists all available operations;
the warning/research code listings themselves are only printed by
`help warnings` and `help research` respectively.

    select:@I...@|ID|SEARCH,...        : Add individuals by GEDCOM xref, FamilySearch id, search criteria, or "=ALIAS" (see the config file's "Aliases" and the "aliases" operation).
    help[:OPERATION]                   : With no argument, list all operations. With an OPERATION argument, print that operation's own short help (`help warnings`/`help research` also list the respective codes).

## Synchronization operations

    familysearch:[KEY=VAL,...]         : Download a family tree from FamilySearch as GEDCOM.

## Graph generation operations

    fan:[DEPTH,o=FILE,tmpl=TMPL,font=N,ring=N,color=MODE,bg=FILE,style=CULTURE]        : Write an ancestor fan chart as SVG (o=FILE optional: a temp file is created and its path printed).
    pedigree:[DEPTH,o=FILE,tmpl=TMPL,font=N,boxw=N,boxh=N,bg=FILE,style=CULTURE,opacity=N,title=TITLE,subtitle=SUB] : Write an hourglass-style ancestor tree as SVG (o=FILE optional, as above).
    trunkgraph:[DEPTH,o=FILE,tmpl=TMPL,font=N,boxw=N,boxh=N,bg=FILE,style=CULTURE,color=MODE,title=TITLE,subtitle=SUB,ratio=RATIO] : Write a converging "tree trunk" chart of the first/last selected individuals' own lineages as SVG (o=FILE optional, as above).
    rosegraph:[DEPTH,o=FILE,tmpl=TMPL,font=N,boxw=N,boxh=N,bg=FILE,style=CULTURE,color=MODE,title=TITLE,subtitle=SUB,ratio=RATIO] : Write a "rose" chart connecting the first/last selected individuals through their common ancestor as SVG (o=FILE optional, as above).

## Analysis operations

    summary                            : Print a summary of each individual in the list.
    tree:[DEPTH,STYLE]                 : Print a flat "LABEL;firstnames;lastnames;birthdeathplace;fsid" tree.
    template:[DEPTH,i=SRC,o=DST,STYLE] : Expand a %KEY_FIELD% template file against the first selected individual.
    warnings:[DEPTH]                   : Print data inconsistencies found on the list and its ancestors.
    research:[DEPTH]                   : Print pending research tasks on the list and its ancestors.
    inbreeding:[DEPTH]                  : Print each selected individual's own inbreeding coefficient (kinship of their parents).
    completeness:[DEPTH]                : Print each selected individual's pedigree completeness (known/possible ancestors) per generation, with average birth/marriage/death years.
    relatedness:[DEPTH]                : Print the kinship coefficient between the first and last selected individuals, plus an ancestry-depth/count quality indicator for each.
    relationship:[DEPTH]               : Print how the first and last selected individuals are related.
    researchfile:[DEPTH,o=FILE,prune=BOOL] : Generate/update a research file silencing warnings/research per individual.
    aliases                            : List the individual aliases defined in the config file's "Aliases" (name = id, with the resolved individual if found).
    styles                             : List the embedded styles (cultures usable with `style=CULTURE`) with the description from each `style/CULTURE/description.txt`. Needs no GEDCOM file.
    audit:[kinds=LIST,list=KIND,v=BOOL] : Report data completeness (portraits, sources, notes, marriage dates, birth/death dates/places) over the selection, or the whole file if nothing was selected. See "THE audit OPERATION" below.

If the command line has no `select` operation at all, the list starts
out pre-filled from the config file's `"DefaultIndividuals"` (see
"CONFIGURATION FILE" below), so eg. `arbaso -c FILE.json summary`
works without repeating `select:ID` every time.

## Selection (select)

`select` accepts, comma-separated:

- `@I12@` or an FamilySearch id (eg. `ABCD-123`): select that individual directly.
- `name=REGEX` / `surname=REGEX`: match by (first|last) name.
- `birth=START:END:PLACE_REGEX` / `death=START:END:PLACE_REGEX`: match
  by year range (either side may be omitted) and/or place.
- `rel=PATH` (eg. `rel=F`, `rel=FF`, `rel=C1`, `rel=S2`): instead of
  keeping the matched individuals, keep their relative at `PATH`
  (see "RELATIVE PATHS" below). Can be repeated.

## Relationship (relationship)

`relationship:[DEPTH]` (default depth 20) finds the closest common
ancestor of the first and last currently selected individuals, by
walking up to `DEPTH` generations of ancestors from each, and prints
a short description of how they're related: direct line (eg. "X is
Y's great-grandparent"), `siblings`, `aunt/uncle or niece/nephew`
(with a `great-` prefix for further-removed versions), or `Nth
cousins[, M removed]`. It then prints the chain of people in between
(using the same "Name (birth-death, place) [FSID]" format as
`summary`'s family listings), one per line, from the first selected
individual up to the common ancestor (`->`), then back down to the
second (`<-`) when that one isn't the common ancestor itself. Needs
at least two individuals selected, eg.:

    arbaso -i tree.ged select:ABCD-123 select:WXYZ-789 relationship
    arbaso -i tree.ged select:surname=Agirre select:rel=FF select:ABCD-123 relationship:30


## Flat tree and template

`tree`/`template` accept, comma-separated, besides `depth=N` (or a bare
number for the depth):

    firstnames=N     : Max width of first names.
    lastnames=N      : Max width of last names.
    place=N          : Max width of birth/death date and place.
    excludeself=BOOL : Include self among its own siblings?

`template` additionally requires `i=SRC` (template file) and `o=DST`
(output file).

# RELATIVE PATHS

Used by `select:rel=PATH` and as the `KEY` part of template
placeholders (`%KEY_FIELD%`, see below). A path is a sequence of:

- `F` / `M`: father / mother (can be chained: `FF`, `FM`, `MFM`, ...).
- `C1`, `C2`, ...: first/second/... child (ordered by birth year,
  then name), from the first spouse family found.
- `S1`, `S2`, ...: first/second/... sibling (ordered the same way).
- (empty string / `SELF`): the individual itself.

# TEMPLATES

A template file is plain text containing placeholders of the form
`%KEY_FIELD%`, where `KEY` is a relative path (see above, or `SELF`)
and `FIELD` is one of:

    name1      : First names (style-shrunk).
    name2      : Last names (style-shrunk).
    name       : name1 + name2.
    date       : "birth-death" years (eg. "1900-1980", "*1900", "†1980").
    place-name, place : Birth town.
    date_place : date + ", " + place-name (style-shrunk together).

Example template:

    %SELF_name% (%SELF_date_place%)
    Father: %F_name% (%F_date%)
    Mother: %M_name% (%M_date%)
    Paternal grandfather: %FF_name%
    Children:
      1. %C1_name% (%C1_date%)
      2. %C2_name% (%C2_date%)

# GRAPH GENERATION

The `fan`, `pedigree`, `trunkgraph` and `rosegraph` operations all
generate SVG charts from the selected individuals' ancestry. This
section documents the shared and operation-specific layout/coloring
details for all four.

## SVG CHARTS (fan, pedigree)

Both draw only ancestors (father/mother, recursively), up to `DEPTH`
generations (default 6), and write the result to `o=FILE`. If `o=FILE`
is omitted, a temporary `arbaso-fan-*.svg`/`arbaso-pedigree-*.svg`
file is created instead and its path printed to stdout. `fan` draws
the selected individual as its own center circle; `pedigree` instead
splits its father/mother onto a left/right hourglass layout (see
below) and doesn't draw the selected individual as a box at all.
Besides `depth=N` (or a bare number for the depth) and `o=FILE`, both
accept:

    tmpl=TMPL : Per-individual label template (see below).
    font=N    : Font size in pixels [11].

`tmpl` is a `%KEY_FIELD%` template, always expanded relative to that
one individual as `SELF` (so only `SELF_*` placeholders make sense
here, see "TEMPLATES" above), with `|` marking a line break, eg.
`tmpl=%SELF_name1%|%SELF_date%`. Default:
`%SELF_name1%|%SELF_name2%|%SELF_date_place%` (first names, last
names, birth-death years + birthplace, each on its own line). Since
operation arguments are themselves comma-separated, `tmpl` can't
contain a literal `,`.
Ancestors missing from the GEDCOM simply leave their wedge/box (and
everything behind it) blank, so the chart stays compact instead of
reserving space for unknown lineage.

`fan:[DEPTH,o=FILE,tmpl=TMPL,font=N,ring=N,color=MODE,bg=FILE,style=CULTURE]` draws a
half-circle (180°) fan chart: self as a center circle, each generation
drawn as a wider ring split into twice as many wedges as the one
before (father's side towards the left, mother's side towards the
right). `DEPTH` (default 6, maximum 10: deeper is rejected outright,
since the number of wedges per ring doubles with every further
generation and quickly becomes impractical both to render and to
actually read) counts generations from the selected individual, same
as `pedigree`'s own `DEPTH` below. `ring=N` sets the base ring width in pixels [90]; generations
1-3 are drawn thinner (70% of it) since their wide wedges don't need
the room, generations 4 onwards slightly taller (115% of it) to fit
their tangential text (see below); wedge borders also get gradually
slimmer with depth (1px at generation 1, linearly down to 0.4px by
generation 10, staying there beyond), since otherwise the many thin,
tightly packed wedges of the outer rings would look cluttered. Each
wedge's label is rotated to run along its own bisector (radially) up
through generation 3, swinging further clockwise ("right") on the
mother's side and further counter-clockwise ("left") on the father's
side the narrower/deeper the wedge is; from generation 4 on, labels
instead rotate a further 90° on top of that ("right" on the mother's
side, "left" on the father's side), ie. run tangentially (along the
arc) rather than radially, since by then wedges are too narrow
radially but still have enough arc length sideways. `font=N` sets the
font size for the center and generation 1 [11], shrinking by one point
per further generation up to generation 6, then four times as fast
(4pt/generation) from generation 7 on (floor of 3 — or 2 from
generation 10 on, since otherwise generations 7-9 and 10+ would all
get clamped to the same minimum); from generation 7 on, labels are
also left-aligned, anchored at whichever ring edge their reading
direction starts from (the inner edge on the mother's/right side,
which reads outward; the outer edge on the father's/left side, which
reads inward) with a small padding so they don't start flush against
that edge, and no longer stack their usual 3 lines: generation 7 folds
them down to 2 (name on one, place+date on the other — still including
the birthplace, unlike the normal 3-line default), and generation 8
onwards folds them all the way down to a single row, since wedges no
longer have room to stack several lines or center text without it
spilling into a neighboring wedge. The last/outermost ring (ie.
whatever generation `DEPTH` itself lands on, eg. generation 7 for
`fan:7`) is special-cased regardless of how deep it is: it always
folds its label down to a single row (even generation 7, which
otherwise still gets 2) and keeps the same gentle 1pt/generation font
falloff generations 1-6 use rather than the steeper 4pt/generation
used by non-final deep rings, since it no longer needs the extra
vertical room a second line would've needed — giving the chart's
final ring noticeably larger, more readable labels than an equally
deep but non-final ring would get (only generations 7+ get any of
this special-casing in the first place, so `fan:6` and shallower are
entirely unaffected: their own last ring keeps the plain 3-line
layout generations 1-6 always get). That same final ring's label is
also separately shrunk down to 70% of its own length (using the same
abbreviation/truncation mechanism as `pedigree` boxes — see
`Style.Abreviations`/`FitName` under "CONFIGURATION FILE" below: known
given names are abbreviated first, eg. "Maria" -> "Mª", then the
rightmost word dropped if still too long, and only as a last resort a
single word cut mid-way), so it doesn't overlap/overflow nearly as far
past its own wedge as an unshortened single-row label otherwise would.

`color=MODE` fills each wedge according to MODE (default "", plain
white/grey, no coloring); an unknown MODE is rejected with an error
(and a "did you mean ...?" suggestion for close typos) rather than
silently falling back to no coloring. Every legend built for it (see each mode
below) is drawn with a single plain white box behind its whole
block — one box per corner for `town`'s swatch+label columns, one box
around the whole gradient bar+labels for every heatmap mode — rather
than one box per individual label, so it stays readable over a busy
background photo without looking like a pile of separate little tags:

    town : A color automatically assigned by how prominent the birth town
           is across the whole chart: the towns most individuals were
           born in get the most visually distinct colors (from a curated
           palette), rarer towns further down the ranking still get a
           color (generated from an evenly-spaced hue sequence), just
           less carefully separated from the rest. Same town always gets
           the same color everywhere in the chart. Blank/unknown birth
           town gets a neutral grey instead. A swatch+label legend (town
           name and how many individuals were born there) is drawn into
           the chart's top-left and top-right corners — split between
           them, most prominent first — since the half-circle shape
           otherwise leaves those corners empty; capped at 24 entries
           total, then "+N more".

    province : Same idea as "town", but keyed by the birth place's
           second comma-separated segment (the province, eg. "Gipuzkoa"
           in "Oñati, Gipuzkoa, España") instead of the town itself.
           Blank birth place, or one with no province segment, gets a
           neutral grey instead.

    country : Same idea as "town", but keyed by the birth place's last
           comma-separated segment (the country, eg. "España" in
           "Oñati, Gipuzkoa, España") instead of the town itself. Blank
           birth place, or one with no comma (so no separate country
           segment), gets a neutral grey instead.

    sources : A heatmap by how many sources (SOUR citations) each
           individual has: 0 sources = red ("needs more research"), 1
           source = green, and anything beyond 1 shifts further towards
           blue-green/teal the closer it gets to the best-documented
           individual in the whole chart (so extra sources still show,
           just via a subtler shift instead of racing back towards red).
           A gradient bar legend (labeled "0" to "N sources") is drawn
           into the chart's top-left corner. Nobody having any sources
           yet leaves everyone a neutral grey instead of a meaningless
           all-red chart.

    siblings : Same scale as "sources" above (0 = red, more = green then
           blue-green/teal), but by how many siblings are known for each
           individual instead, scaled against whoever in the chart has
           the most. Discovering more siblings counts as more complete
           research, same direction as sources, not a problem to flag.

    children : Same scale as "sources"/"siblings" above (0 = red, more =
           green then blue-green/teal), but by how many children are
           recorded across each individual's own spouse families instead,
           scaled against whoever in the chart has the most. More
           recorded children counts as more complete research, same
           direction as sources/siblings, not a problem to flag.

    marriage : A heatmap (same "0 = green, more = red" direction as
           "warnings" below) by how many of the individual's own spouse
           families have no marriage date recorded, scaled against
           whoever in the chart is missing the most. Individuals with no
           spouse family at all here (never married, or simply not
           recorded as a spouse) get a neutral grey instead, since
           there's no marriage to know the date of in the first place.
           A gradient bar legend (labeled "0" to "N missing marriage
           dates") is drawn into the chart's top-left corner.

    warnings : A heatmap by how many data-inconsistency warnings (see
           "WARNING CODES" below) are actually about each individual: 0
           warnings = green ("no issues found"), scaling up to red at
           whichever individual in the chart has the most. Unlike the
           "warnings" operation, this always counts every warning found,
           even ones silenced via "IgnoreWarnings"/the research file's
           "w=" column for display elsewhere — the heatmap is meant to
           show the full underlying picture regardless of what's been
           silenced. A gradient bar legend (labeled "0" to "N warnings")
           is drawn into the chart's top-left corner. Needs a Calculator
           attached (see "CONFIGURATION FILE" below) and -c/-r loaded as
           usual; without one, everyone gets a neutral grey instead of a
           meaningless all-green chart.

    research : Same as "warnings" above, but by how many pending research
           tasks (see "RESEARCH CODES" below) are about each individual
           instead (0 = green, most pending = red), also always counting
           every item regardless of "IgnoreResearch"/the research file's
           "r=" column. A gradient bar legend (labeled "0" to "N research
           items") is drawn into the chart's top-left corner.

    gender : A fixed light pastel color depending on each individual's
           recorded sex: light blue for male, light pink for female,
           neutral grey for blank/unrecognized. A swatch+label legend
           ("Male"/"Female" and how many drawn individuals are each) is
           drawn into the chart's top-left corner.

(No more modes currently planned — "town", "province", "country",
"sources", "siblings", "children", "marriage", "warnings", "research"
and "gender" cover the ideas discussed so far.)

`bg=FILE` (both `fan` and `pedigree`) selects the background image: by
default (`bg` left unset) each draws its own built-in default image,
embedded directly into the `arbaso` binary (`style/CULTURE/building.png`
for `fan`, `style/CULTURE/tree.png` for `pedigree`), so a background
always shows up without needing any file on disk; `bg=none` disables
any background entirely; any other value names a `.jpg`/`.jpeg`/`.png`
file to embed instead (base64-encoded directly into the SVG, so the
output stays a single self-contained file) — a blank, unreadable or
unrecognized file simply falls back to no background instead of
failing. `style=CULTURE` (also accepted by `trunkgraph`/`rosegraph`)
selects which embedded culture's default `building.png`/`tree.png` set
to use (eg. `style=basque`); available cultures: `african`, `andean`,
`basque` (default), `chinese`, `csa`, `english`, `french`, `german`,
`indian`, `irish`, `italian`, `japanese`, `jewish`, `mexican`,
`moroccan`, `nordic`, `polish`, `royal`, `scottish`, `usa`; more may
be added over time; an
explicit `bg=FILE` always overrides this; an unknown/unrecognized
`style` value silently falls back to the default culture rather than
failing. Either way the image (its own aspect ratio preserved) is

scaled to exactly fill the chart's height and horizontally centered;
an explicit `<clipPath>` then crops off whatever spills past the
chart's own left/right edges, so the image fits vertically (rather
than being cropped top/bottom or letterboxed) without ever growing
the chart's own bounds. `fan`'s own background stays fully opaque;
instead it's the fan's own shapes (center circle + every wedge, see
`color=MODE` above) that default to 80% fill-opacity (ie. 20%
transparent), so the background photo shows through them a little,
and every label additionally gets a plain white box drawn behind it
(see below) so it stays readable over a busy photo — both only kick
in when a background is actually in play (ie. `bg` isn't `none`).
`pedigree`'s own background stays fully opaque by default (its boxes
already sit on top and hide it, see `opacity=N` above for making the
boxes themselves see-through instead). Each drawn individual's own
circle/wedge is wrapped in an SVG link to their FamilySearch page when
a FamilySearch id is known (blank/undrawn individuals, or ones with no
known FamilySearch id, get no link).

`pedigree:[DEPTH,o=FILE,tmpl=TMPL,font=N,boxw=N,boxh=N,bg=FILE,style=CULTURE,opacity=N,title=TITLE,subtitle=SUB]` draws an
"hourglass" rectangular ancestor tree instead: the selected
individual isn't drawn as a box itself; instead its father is placed
just left of center and its mother just right of center, and each
further ancestor generation expands outward from there — the
father's own ancestors further to the left, the mother's further to
the right — each still showing their own father above and mother
below (recursively); each box is connected to its own father's/
mother's box by a manhattan-style (axis-aligned, right-angle) arrow
running center-to-center, pointing at the ancestor — drawn before any
box, so every box ends up painted on top of (and hides) whatever
stub of an arrow would otherwise run underneath it, including the
arrowhead itself where it lands inside the ancestor box it points to.
The selected individual's full
sibling group (itself included, marked `* `, same convention as
`summary`'s family listing) is listed as its own column of full-size
(`boxw`x`boxh`), 3-row boxes — same style/size as every ancestor box
— ordered from youngest to oldest, growing downward starting right
below father/mother's own row (rather than after the whole ancestors
area, which would otherwise leave a lot of empty space above the
siblings whenever deeper generations make the chart much taller than
father/mother's own row needs). `boxw=N`/`boxh=N` set the box size in pixels
[150/50]. `opacity=N` (0-1, default 1/fully opaque) sets every box's
fill transparency (borders/text stay fully opaque), handy together
with `bg=FILE` so the background image shows through the boxes a bit.
`title=TITLE`/`subtitle=SUB`, when given, are drawn centered at the
very top of the canvas (title bold at 40pt, subtitle plain in a
softer grey at 28pt right below it), each first shrunk (via the same
abbreviation/truncation mechanism as elsewhere, see `Style.FitName`
under "CONFIGURATION FILE" below) to fit within half the canvas's own
width, so the title block shares the top of the chart with the tree
rather than spanning edge to edge over it; a single semi-transparent
white box is then drawn behind the whole (possibly shrunk) block,
sized to roughly fit the longer of the two, same idea as the legend
boxes under `fan`'s `color=MODE` above. Either way the whole rest of
the chart is pushed down to make room. Left unset (the default),
neither reserves nor draws anything.
`DEPTH` (default 6, maximum 9: deeper is rejected outright, since the
number of stacked boxes per side doubles with every further
generation and quickly becomes impractical both to render and to
actually read) counts generations from the selected
individual as usual, so depth 1 only shows father+mother (plus
siblings), depth 2 adds grandparents on both sides, etc. Since each
ancestor generation needs twice as many stacked boxes as the one
before (unlike `fan`'s rings, which only grow thinner wedges rather
than needing more vertical room), boxes only shrink (`boxh=N`/`font=N`
down to a readable floor) for the generations deep enough that their
own share of a landscape A4 page's worth of height (210mm @ 96dpi) can
no longer fit a full-size box — shallower generations (father/mother,
grandparents, ...) always keep their full requested size regardless
of how deep `DEPTH` goes, since this layout gives every generation the
very same overall vertical span to share, just among exponentially
more boxes the deeper it goes. Past a large enough depth even that
per-generation floor isn't enough and the chart grows tall again
anyway (there's only so far a box can shrink and stay readable).
Independently of all that, generation 5 onwards also halves `boxw`
(deep ancestor boxes don't need the full name/place to stay readable
at their already-shrunk height); see below for how each generation's
label itself is laid out. Generation 5 additionally always uses a
somewhat smaller font than its box size alone would otherwise call
for (still 3 stacked rows, just a bit smaller), easing the transition
into generation 6, which instead folds those same 3 rows down to 2
(name on one row, place+date on the other); generation 7 onwards
folds all the way down to a single row. Generations 2-3 also use a
smaller font (75% of it) whenever their own box had to fall back to
the narrower, non-overlapping half-width layout instead (see below;
eg. `pedigree:2`'s grandparents). On top of all of that, every box's
label lines are also individually fitted to that box's own actual
width (whatever generation/font-size/shrinking combination applies)
via the same abbreviation/truncation mechanism used for
`MaxFirstNames`/`MaxLastNames`/`MaxBirthDeathPlace` (see "CONFIGURATION
FILE" below): known given names are abbreviated first (eg. "Maria" ->
"Mª", per `Style.Abreviations`), then the rightmost word is dropped if
still too long, and only as a last resort is a single word cut
mid-way (with a trailing "-"), so a box's text stays inside its own
border instead of spilling out past it. Box corners are drawn only
lightly rounded. Between father (generation 1), grandfather
(generation 2) and great-grandfather (generation 3) only, and only
where their own box, at its natural (non-shrunk) height, is actually
small enough to not collide vertically with its own parent generation
(always the case at deeper `DEPTH`, where there are many more stacked
boxes to share the same vertical span; not always the case at shallow
`DEPTH`, eg. `pedigree:2`, where generation 2's box is still
full-size), consecutive columns are spaced closer together than a
full box width apart (each only adds 60% of the previous one's own
box width, plus a small gap, since consecutive generations are never
drawn at the same height), so those columns partially share
horizontal space and the chart stays a little narrower; whenever that
isn't safe, that generation instead falls back to its full,
non-overlapping width, but drawn at half `boxw` (so it still stays
reasonably compact without actually touching its parent generation).
Deeper generations (great-great-grandfather onwards) always get their
full, non-overlapping width, since their own increasingly cramped
vertical slots leave much less room to safely overlap. Generations 5,
6 and 7 additionally use half the usual horizontal gap between
columns (those columns are already narrower, see above, and don't
need as much breathing room between them).

    arbaso -i tree.ged select:ABCD-123 fan:6,o=fan.svg
    arbaso -i tree.ged select:ABCD-123 pedigree:8,o=pedigree.svg,tmpl=%SELF_name1%|%SELF_date%,boxw=120,boxh=40

`trunkgraph:[DEPTH,o=FILE,tmpl=TMPL,font=N,boxw=N,boxh=N,bg=FILE,style=CULTURE,color=MODE,title=TITLE,subtitle=SUB,ratio=RATIO]`
draws the first and last selected individuals' own lineages (found
the same way as `relationship:[DEPTH]`, ie. the shortest path to a
common ancestor, within at most `DEPTH` generations back, default 40)
as two separate chains of boxes converging on that shared ancestor,
rather than `pedigree`'s single individual expanding outward into two
whole ancestor trees, or `fan`'s rings: the first selected individual
starts at the top-left of the canvas and its own chain of ancestors
runs downward, drifting rightward generation by generation; the last
selected individual starts at the top-right and its own chain runs
downward drifting leftward; the two converge into an upside-down
"V"/tree-trunk shape, meeting at their shared common ancestor, drawn
once at the bottom-center. If either individual already *is* the
common ancestor, that side is just that single box, still anchored at
the bottom-center (so, eg., a parent/child or sibling pair just draws
two boxes total, one directly below the other/each other). Each
ancestor along either chain is drawn alongside their own spouse (the
other parent of the next generation down along that particular
lineage), same idea as `fan`/`pedigree`'s own father+mother boxes,
placed further outward (away from the center) than their own chain's
main box so the spouse columns don't collide with the opposing,
converging chain. Portraits (see `Indi.PhotoFile`/the `images.list`
example file under "CONFIGURATION FILE" below) are drawn above any
box whose individual has one on file, same as `fan`/`pedigree`.
`tmpl=TMPL`/`font=N`/`boxw=N`/`boxh=N`/`bg=FILE`/`ratio=RATIO` behave
the same as the other SVG operations above. `color=MODE` colors each
box the same way as `fan`'s own `color=MODE` (see above for the full
list of modes); unlike the heatmap modes (`sources`/`siblings`/
`children`/`marriage`/`warnings`/`research`, which still get their own
legend), `color=town`/`province`/`country` draw no legend here either,
same as `pedigree`, since every box already shows its own place name
as text, and the stats behind whichever `MODE` is picked are collected
only from the handful of boxes actually drawn in this chart (both
chains, their spouses, and the shared common ancestor), not from
either individual's much larger full ancestry. `title=TITLE`/
`subtitle=SUB` are drawn the same centered, shrunk-to-fit, semi-
transparent-boxed way as `pedigree`'s own (see above). Since both
chains are hard-bounded by `DEPTH` and always converge to a single
point (unlike `pedigree`'s exponentially-growing hourglass, or
`fan`'s rings), there's no column-wrapping to do; deep enough chains
instead simply shrink `boxh`/`font` (down to a readable floor) to
still fit a landscape A4 page's worth of height, same general idea as
`pedigree`'s own per-generation shrinking. Each drawn individual (and
their portrait, if any) links to their FamilySearch page whenever a
FamilySearch id is known, same as `fan`/`pedigree` above.

    arbaso -i tree.ged select:ABCD-123 select:WXYZ-456 trunkgraph:color=town,title=Shared+ancestor,o=trunk.svg

# ANALYSIS

The `summary`, `tree`, `template`, `warnings`, `research`,
`relationship`, `inbreeding`, `completeness`, `relatedness`,
`researchfile` and `audit` operations all report on, rather than
write out, your tree's data: data-inconsistency warnings, pending
research, relatedness/completeness statistics, and the per-individual
research-tracking file. This section documents the warning/research
code listings, the research file format, and the `audit` operation.

## WARNING CODES

Raised by `warnings:[DEPTH]`, run `arbaso ... help` to list them with
their current numbering (codes may grow over time):

    [1]  died before birth
    [2]  too old at death
    [3]  parent too young
    [4]  parent too old
    [5]  parent died before child
    [6]  child older than parent
    [7]  married before birth
    [8]  married too young
    [9]  large spouse age gap
    [10] too many children
    [11] wide childbearing span
    [12] married after death
    [13] siblings too close

`[13] siblings too close` only compares birth dates that carry full
day/month precision (a bare/approximate/ranged year, eg. "1850",
"ABT 1850" or "BET 1518 AND 1522", is never enough to tell two
siblings apart, so it's ignored). Note that it does **not** try to
tell true duplicates (the same person recorded twice under slightly
different name spellings) from genuine data errors or rare same-date
twins: it deliberately doesn't look at names at all, since siblings
*always* share surnames by definition (that's not evidence of
anything) and comparing given names reliably (spelling drift,
translated/Basque-Spanish name variants, word order, ...) would need
more than a simple heuristic to avoid false positives/negatives. Treat
it as a prompt to go check the two records by hand, and silence it
per-individual (see "RESEARCH FILE" below) once reviewed.

## RESEARCH CODES

Raised by `research:[DEPTH]`:

    [1]  missing parents
    [2]  no sources
    [3]  missing birth date
    [4]  missing death date
    [5]  missing FamilySearch ID
    [6]  missing marriage date
    [7]  missing birth place
    [8]  only one parent known
    [9]  no siblings
    [10] not yet scored (is=) in the research file

Both warnings and research items can be silenced per-individual (by
FamilySearch id) or globally, via the config file (see below), or via
a dedicated research file (recommended once the list of silenced
items per individual grows beyond a handful of entries).

## RESEARCH FILE (`-r`, `researchfile`)

Defaults to `~/.config/arbaso/research.csv` (or `$ARBASO_RESEARCH`).
Loaded automatically, in addition to whatever `IgnoreWarnings`/
`IgnoreResearch` is set in the config file. One line per individual:

    CODE;NAME;PLACE;w=NUM1,NUM2,...;r=NUM1,NUM2,...;is=N;ps=N;KEY=VAL;...

- `CODE` is the individual's FamilySearch id (the same key used by
  `IgnoreWarnings`/`IgnoreResearch` in the config file).
- `NAME`/`PLACE` are just shown for readability/searchability when
  editing the file by hand; they are ignored on load and refreshed on
  every `researchfile` run.
- `w`/`r` list the warning/research codes (see above) to silence for
  that individual.
- `is` is a certainty score (any scale you like, eg. 0-100) for how
  confident the research is about the individual's own data (dates,
  place, identity). Leaving it empty raises research code `[10]`, so
  every individual gets reviewed and scored at least once.
- `ps` is a certainty score for the individual's *parentage* (how
  confident the research is that the recorded father/mother are
  indeed the real parents) — handy to flag shaky links without
  dropping the whole lineage.
- Any further `KEY=VAL` fields are free-form notes (eg. `next=ask
  aunt about this`): they are kept as-is across `researchfile` runs
  and shown back by `select:... summary` under a `Research:` line, so
  this doubles as a simple per-individual research notebook.

Run `researchfile:[DEPTH,o=FILE,prune=BOOL]` (defaults: depth 7, file
`-r`, prune `false`) to create or update the file for the currently
selected list and its ancestors: existing lines keep their
`w`/`r`/`is`/`ps`/`KEY=VAL` values untouched, new individuals are
appended with empty `w`/`r` and unset `is`/`ps`, ready to be filled in
by hand, eg.:

    arbaso select:ABCD-123 researchfile:10

    123-4567;Maria Agirre                                     ;1850-1920, Bilbao            ;w=2,9;r=;is=;ps=
    ABCD-123;Jon Agirre                                       ;1820-1890, Bilbao            ;w=;r=7;is=80;ps=40;next=ask aunt about ship records

### What about people deleted from the GEDCOM?

By default, nothing: `researchfile` only ever updates/adds entries it
actually encounters while walking the current selection and its
ancestors. An entry whose individual was deleted (or merged away, or
is simply outside this run's selection/depth) is left exactly as it
was, forever — harmless dead weight, except that if FamilySearch ever
reassigns that same id to someone else, the newcomer would silently
inherit the old `w`/`r`/`is`/`ps`/notes.

Pass `prune=true` to drop entries whose FamilySearch id can no longer
be found *anywhere* in the GEDCOM (not just outside the current
selection), eg.:

    arbaso select:ABCD-123 researchfile:10,prune=true

    researchfile: pruned 2 stale entries (no longer in the GEDCOM): OLD1-234, OLD5-678

Run it without `prune` for routine updates (safe, additive-only), and
occasionally with `prune=true` (ideally selecting your whole tree, so
every surviving individual gets a chance to be walked) to clean out
truly deleted people.

## THE `audit` OPERATION

Reports data completeness over the current selection (`list`), or -
if nothing was `select:`ed - the whole GEDCOM file. Several
independent checks ("kinds") are available:

    portraits : has a portrait (OBJE/FILE) attached?
    fsid      : has a FamilySearch id (_FSFTID)?
    sources   : has at least one cited source (own or via a marriage)?
    notes     : were FamilySearch notes ever checked, and were any found?
    marriages : for every family in scope, is there a marriage date?
    dates     : has a birth date? a death date?
    places    : has a birth place? a death place?

Arguments (as always a comma-separated `key=val` list after `audit:`;
since `kinds=`'s own value is itself a list, it is `;`-separated):

    kinds=LIST : ";"-separated subset of the kinds above [all of them].
    list=KIND  : instead of (or alongside, with v=true) the summary,
                 print the individuals/families failing that one
                 check, one per line as "id  name".
    v=BOOL     : also print the gap list for every kind in "kinds=".

A special `list=portraitfiles` mode prints, instead of any gap list,
the absolute portrait file path of every individual in scope that
*does* have one, one per line and nothing else - meant to be piped
straight into a script that copies just the needed files somewhere
else, eg. to keep only the portraits actually used by a trimmed-down
example GEDCOM:

    arbaso -i tree.ged audit:list=portraitfiles | xargs -I{} cp {} examples/photos/

Examples:

    # Whole-file summary across every check.
    arbaso -i tree.ged audit

    # Just the marriage-date coverage, with the list of families missing one.
    arbaso -i tree.ged audit:kinds=marriages,list=marriages

    # Full report + every gap list, scoped to one lineage.
    arbaso -i tree.ged select:ABCD-123 select:rel=FFFF audit:v=true

# CONFIGURATION FILE (`arbaso.json`)

Defaults to `~/.config/arbaso/arbaso.json` (or `$ARBASO_CONFIG`). JSON
with `//` comments allowed. All sections are optional.

    {
        // GEDCOM file to use when -i/$ARBASO_GEDFILE isn't given.
        // Relative paths are resolved relative to this config file's
        // own directory.
        "GedFile": "arbaso.ged",

        // Used to compute "too old at death" / parent age range warnings.
        "MaleLifespan": 90,
        "FemaleLifespan": 95,
        // Max age gap (years) between spouses before "large spouse
        // age gap" is raised. Defaults to 25 if unset/zero.
        "SpouseAgeGap": 25,

        // Silence specific warning/research codes, globally ("all") or
        // per FamilySearch id.
        "IgnoreWarnings": {
            "all": [9],
            "ABCD-123": [2, 4]
        },
        "IgnoreResearch": {
            "all": [2]
        },
        "DisableWarnings": false,
        "DisableResearch": false,

        // Selected automatically when the command line has no "select"
        // operation at all (see "OPERATIONS" above).
        "DefaultIndividuals": ["ABCD-123"],

        // Short, memorable names for "select:=ALIAS" (see "OPERATIONS"
        // above and the "aliases" operation, which lists these). Values
        // are a FamilySearch id or GEDCOM xref, same as DefaultIndividuals.
        "Aliases": {"CarlosII": "ABCD-123"},

        // Style: name/place shortening used by tree/template/summary.
        "Provinces": ["Bizkaia", "Gipuzkoa"],
        "Towns": ["Bilbao", "Donostia"],
        // Country/region names a place is cut off at (that segment
        // kept, anything after it dropped, eg. the real country that
        // usually follows it): "Donostia, Gipuzkoa, Basque Country,
        // Espainia" -> "Donostia, Gipuzkoa, Basque Country".
        "Countries": ["Basque Country"],
        "Particles": ["de", "del", "la"],
        "Abreviations": {"Francisco": "Fco.", "Ygnacio": "Yg."},
        "PlaceAliases": {"Donostia-San Sebastián": "Donostia", "País Vasco": "Basque Country"},
        "MaxFirstNames": 20,
        "MaxLastNames": 20,
        "MaxBirthDeathPlace": 30,

        // Used by the "familysearch" operation (see "SYNCHRONIZATION" below).
        "FamilySearch": {
            "Username": "me@example.com",
            "Password": "...",
            "Individuals": ["ABCD-123"],
            "Files": ["arbaso.ged"],
            "Ascend": 6,
            "Descend": 1,
            "Siblings": true,
            "Marriage": true
        }
    }

This single file is the recommended place to keep everything specific
to your own tree: which GEDCOM individuals/files to seed FamilySearch
downloads from, which warnings/research items you've already reviewed
and want silenced, and how names/places should be abbreviated for
printed reports. Keep it (and the matching `research.csv`) alongside
your `arbaso.ged`, under version control if you like, instead of
re-typing configuration flags on every command.

# SYNCHRONIZATION

The `familysearch` operation downloads/grows a GEDCOM tree directly
from FamilySearch. Its own defaults can be preset in the config
file's `"FamilySearch"` section (see "CONFIGURATION FILE" above).

## THE `familysearch` OPERATION

Downloads a family tree from FamilySearch and writes it as GEDCOM
(5.5.1). Arguments are given as a comma-separated `key=val` list after
`familysearch:`, same convention as every other operation. Since
individual ids and file paths may themselves contain commas, use `;`
to separate several values within `i=` and `f=`.

    u=USERNAME       : FamilySearch username (prompted if omitted).
    p=PASSWORD       : FamilySearch password (prompted if omitted).
    i=IDS            : ";"-separated FamilySearch IDs to start from (default: logged-in user).
    f=FILES          : ";"-separated GEDCOM files to merge (seeds the tree, skips re-download).
    a=N              : Generations to ascend [4].
    d=N              : Generations to descend, applied to the whole tree built
                        so far (ancestors included), not just the starting
                        individuals [0].
    s=BOOL           : Also download siblings for every individual in the whole
                        ascended tree, so starting from one individual this also
                        brings in their children, brothers/sisters, uncles/aunts
                        and so on up the tree.
    m=BOOL           : Add spouses and marriage information.
    nosources=BOOL   : Skip downloading cited sources [true].
    notes=BOOL       : Download research notes (opt-in, off by default since
                       notes tend to be long free-form text) [false]. Already
                       re-exported individuals/families (see merged GEDCOM
                       files) that were already checked for notes in a past
                       run are not re-queried, even if no notes were found.
    notescache=FILE  : JSON cache file recording which ids were already
                       checked for notes (and what was found), independent
                       of the GEDCOM output file itself
                       [~/.config/arbaso/notes_cache.json]. Can also be set
                       via the config file's "FamilySearch":"NotesCacheFile".
    nophotos=BOOL    : Skip downloading new portraits [false]. The photos
                       directory is still checked and already-cached
                       portraits are still referenced in the GEDCOM
                       output - this just avoids new FamilySearch API
                       calls, it doesn't drop portraits already fetched
                       in a past run. Can also be set via the config
                       file's "FamilySearch":"NoPhotos".
    steps=LIST       : ";"-separated list of pipeline phases to run, out of
                       start,ascend,descend,siblings,marriage,sources,notes,
                       photos. Default: all of them. Each phase still only
                       actually does anything if its own switch/count is
                       also enabled (eg. "steps=start;ascend" with the
                       default s=false,m=false still won't fetch siblings
                       or marriages); steps= is for skipping whole phases
                       outright (eg. to re-run only "sources;notes" against
                       an already-downloaded tree via f=, without re-walking
                       ascend/descend at all).
    concurrency=N    : Number of concurrent HTTP requests used by the bulk
                       downloads (spouses/sources/notes/photos) [6]. Can
                       also be set via the config file's
                       "FamilySearch":"Concurrency". Lower it if you see
                       429 ("Too Many Requests") errors or the odd hang.
    minrequestms=N   : Minimum milliseconds enforced between the start of
                       any two outgoing requests, session-wide [150]. Can
                       also be set via the config file's
                       "FamilySearch":"MinRequestMs".
    o=FILE           : Output GEDCOM file [$ARBASO_GEDFILE].
    t=SECONDS        : HTTP timeout in seconds [60].
    v=BOOL           : Increase output verbosity.
    clientid=ID      : Use a specific OAuth2 client id.
    redirecturi=URI  : Use a specific OAuth2 redirect uri.
    c=FILE           : Config file with FamilySearch defaults. Precedence:
                       this c=FILE argument, then the top-level -c/--config
                       flag (or $ARBASO_CONFIG/default if that wasn't given
                       either).

Unset arguments fall back to the `"FamilySearch"` section of the
config file, then to the defaults shown above.

Re-running against a previous export (via `f=`) is the recommended way
to grow a tree incrementally without hammering the API:

    arbaso familysearch:f=arbaso.ged,a=6,d=1,s=true,m=true,o=arbaso.ged

# EXAMPLES

Explore a GEDCOM file interactively:

    # Full summary of one individual, by FamilySearch id.
    arbaso -i tree.ged select:ABCD-123 summary

    # All "Agirre" born in Bizkaia between 1800 and 1850.
    arbaso -i tree.ged select:surname=Agirre,birth=1800:1850:Bizkaia summary

    # Paternal grandfather of a selected individual.
    arbaso -i tree.ged select:ABCD-123 select:rel=FF summary

    # Flat tree (7 generations of ancestors + children + siblings) as CSV.
    arbaso -i tree.ged select:ABCD-123 tree:7

    # Same, but fit names/places to a narrow column width.
    arbaso -i tree.ged select:ABCD-123 tree:depth=5,firstnames=15,lastnames=15,place=20

    # Expand a report template for one individual.
    arbaso -i tree.ged select:ABCD-123 template:depth=5,i=report.tpl,o=report.txt

    # Half-circle ancestor fan chart, 6 generations, as SVG.
    arbaso -i tree.ged select:ABCD-123 fan:6,o=fan.svg

    # Rectangular ancestor pedigree tree, 8 generations, compact boxes.
    arbaso -i tree.ged select:ABCD-123 pedigree:8,o=pedigree.svg,boxw=120,boxh=40

    # List data inconsistencies on an individual and up to 10 generations back.
    arbaso -i tree.ged select:ABCD-123 warnings:10

    # List pending research tasks for everyone currently selected.
    arbaso -i tree.ged select:surname=Agirre research:7

    # Chain several operations: build a list, then report on it.
    arbaso -i tree.ged select:ABCD-123 select:rel=F select:rel=M warnings:5 research:5

Download/update a tree from FamilySearch:

    # First download: logged-in user, 4 generations up, no sources (default).
    arbaso familysearch:a=4,o=arbaso.ged

    # Grow it: 6 generations up, descend 1 (over the whole tree), siblings,
    # add spouses, seeded from the previous export so already-known data
    # isn't re-fetched.
    arbaso familysearch:f=arbaso.ged,a=6,d=1,s=true,m=true,o=arbaso.ged

    # Non-interactive, explicit credentials, also download sources.
    arbaso familysearch:u=me@example.com,p=secret,i=ABCD-123,a=3,nosources=false,o=out.ged

# USING IT AS A LIBRARY

`go-arbaso` can also be used as a Go library (`github.com/harkaitz/go-arbaso`):

```go
package main

import (
	"fmt"
	"os"

	"github.com/harkaitz/go-arbaso"
)

func main() {
	gedcom, err := arbaso.ParseFilename("tree.ged")
	if err != nil {
		panic(err)
	}

	var style arbaso.Style
	var calc arbaso.Calculator
	gedcom.Style = &style
	gedcom.Calculator = &calc

	indi, err := gedcom.Indi("ABCD-123") // by _FSFTID or @I..@ xref
	if err != nil {
		panic(err)
	}

	summary, _ := indi.Summary("")
	fmt.Println(summary)

	tree := indi.GetTree(7, false)
	fmt.Println(tree["FF"].FullName()) // paternal grandfather

	warnings, analyzed := calc.Warnings(indi, 7)
	fmt.Printf("checked %d ancestors, %d warnings\n", analyzed, len(warnings))

	_ = arbaso.ExpandTemplateFile("report.tpl", "report.txt", tree)

	// FamilySearch download, as a library (what `arbaso familysearch`
	// does under the hood):
	session, err := arbaso.NewFSSession("user", "pass", "", "", false, 0)
	if err != nil {
		panic(err)
	}
	fstree := arbaso.NewFSTree(session)
	_ = fstree.AddIndis([]string{session.Fid})
	fstree.ResetNum()
	out, _ := os.Create("out.ged")
	defer out.Close()
	arbaso.GedcomPrint(out, fstree, session.DisplayName, session.Lang)
}
```

# COLLABORATING

Feel free to open bug reports and feature/pull requests.

More software like this here:

1. [https://harkadev.com/prj/](https://harkadev.com/prj/)
2. [https://devreal.org](https://devreal.org)

# SEE ALSO

**sendotza**
