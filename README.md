# go-arbaso

`arbaso` is a command-line genealogy assistant built around three
main areas of work:

1. **Synchronization** — download/grow a GEDCOM file straight from
   FamilySearch (`familysearch`).
2. **Graph generation** — ancestor fan/pedigree/trunk/rose SVG charts
   (`fan`, `pedigree`, `trunkgraph`, `rosegraph`).
3. **Analysis** — individual summaries, flat ancestor/descendant
   trees, data-quality warnings, a running "what's still
   unresearched" list, and how any two people in the tree are
   related, with the chain of ancestors connecting them (`summary`,
   `tree`, `warnings`, `research`, `relationship`, `inbreeding`,
   `completeness`, `relatedness`, `audit`, ...).

"Arbaso" is Basque for "family tree"/"lineage".

**Full documentation lives in the `arbaso(1)` manpage** (`arbaso.1.md`
in this repository, or `man arbaso` once installed), itself organized
around the same three areas: every operation's arguments and
examples, the `select`/relative-path syntax, templates, SVG fan/
pedigree/trunk/rose charts, warning and research codes, the research
file format, the `arbaso.json` configuration file (including
FamilySearch download defaults), and the `familysearch` operation.
Run `arbaso help` for a quick in-terminal summary.

![Ancestor fan chart colored by birth town](examples/img/harkaitz_towns.svg)

## Install

POSIX makefile (`make`, `gmake`, `pdpmake`, `bmake` all work):

    make
    sudo make install

Or, as a library:

    go get github.com/harkaitz/go-arbaso

## Examples

All the commands below are also wired up as `examples/makefile`/
`examples/notebook.org` targets (run `make` inside `examples/` to
regenerate them); `summary`/`tree`/`warnings`/`relationship` outputs
are the real, unedited output `arbaso` produces against the example
GEDCOM files/configs checked into that directory.

### 1. Synchronization: `familysearch` — download/grow a tree

    arbaso -c domingo_ezama_aguirre.json familysearch

(Credentials, starting individuals, ascend/descend depth etc. all
come from `domingo_ezama_aguirre.json`'s `"FamilySearch"` section —
see `arbaso.1.md`, "SYNCHRONIZATION" and "CONFIGURATION FILE".)

### 2. Graph generation

All the charts below (and the commands that produced them) are also
in `examples/notebook.org`, which doubles as a runnable, re-executable
log of these examples (org-babel re-runs each `arbaso` command and
regenerates the PNG/SVG output in place).

#### `fan`: ancestor fan chart, colored by birth town

    $ arbaso -c domingo_ezama_aguirre.json \
             fan:10,o=img/domingo_fan10_town.svg,color=town,ratio=7:4,title='Domingo Ezama Aguirre',subtitle=Jatorriak

![Domingo Ezama Aguirre's ancestor fan, colored by birth town](examples/img/domingo_fan10_town.svg)

Each wedge is a known ancestor, 10 generations back; same-color
wedges share a birth town, so geographic clusters (and migration
between them, generation by generation) jump out immediately — far
more directly than scanning a flat list of place names ever would.

#### `fan`: same chart, colored by `siblings`/`warnings` (research progress)

`color=MODE` isn't just for places: `siblings` and `warnings` turn
the very same fan into a research-progress heatmap instead —
greener wedges mean more siblings found / fewer data-inconsistency
warnings raised for that ancestor, redder wedges flag ancestors
worth digging into further.

    $ arbaso -c domingo_ezama_aguirre.json fan:10,color=siblings,ratio=75:40,o=img/domingo_fan10_siblings.svg

![Same fan, colored by how many siblings are known per ancestor](examples/img/domingo_fan10_siblings.svg)

    $ arbaso -c domingo_ezama_aguirre.json fan:10,color=warnings,ratio=75:40,o=img/domingo_fan10_warnings.svg

![Same fan, colored by how many data-inconsistency warnings each ancestor raises](examples/img/domingo_fan10_warnings.svg)

#### `rosegraph`: connecting two individuals through their common ancestor

    $ arbaso -c josefa_arrizavalaga_querejeta.json \
             select:=Josefa select:=Barbarosa \
             rosegraph:color=gender,o=img/josefa_rose.svg

![Rose chart connecting two individuals through their shared ancestor, colored by gender](examples/img/josefa_rose.png)

Unlike `fan`/`pedigree` (which always expand one individual's own
ancestry), `rosegraph` instead draws the two separate lineages of
*any two* selected individuals converging on whichever common
ancestor they actually share — handy for visualizing exactly how two
people in the tree are related (see `relationship` below for the
same question answered as text).

Besides `fan`/`rosegraph` above, `arbaso.1.md`'s "GRAPH GENERATION"
section also covers `pedigree` (hourglass-style ancestor tree,
used in "Historical research" below) and `trunkgraph` (converging
chains to a shared ancestor, similar idea to `rosegraph` but as a
straight "tree trunk" shape), all with background images,
per-individual color modes (`town`, `sources`, `warnings`, `gender`,
...) and title/subtitle support.

### 3. Analysis

#### `summary`: full report on one individual

    $ arbaso -c domingo_ezama_aguirre.json select:PWRK-J2L summary

    Domingo Ezama Aguirre
    FSID:  PWRK-J2L
    Sex:   M
    Born:  26 de marzo de 1896, Errezil, Gipuzkoa, Basque Country
    Chr:   26 de marzo de 1896, Errezil, Gipuzkoa, Basque Country
    Research: r=6
    Family:
      * Domingo Ezama Aguirre (*1896, Errezil) [PWRK-J2L]
        Sebastiana Macazaga Buenechea (*1897, Zestoa) [PWR2-32N]
          José Julian Ezama Macazaga (*1930, Irun) [PCWX-ZZ3]
          Eugenio Ezama Macazaga (1935-2025, Irun) [PWFT-PCX]
    Parents:
        Valerio Ezama Galarraga (*1864, Errezil) [PWBL-Y6B]
        Venancia Aguirre Cincunegui (*1865, Errezil) [PWBL-1KC]
      Marr:  14 Feb 1888, Errezil, Gipuzkoa, Basque Country
          Ysabel Ezama Aguirre (*1894, Errezil) [PHT5-CDQ]
          Jose Bernardo Ezama Aguirre (*1898, Errezil) [PHT5-DLV]
          Juan Eugenio Ezama Aguirre (*1888) [PW18-XPG]
          Maria Prudencia Ezama Aguirre (*1891, Errezil) [PW1D-ZNY]
      *   Domingo Ezama Aguirre (*1896, Errezil) [PWRK-J2L]

#### `completeness`: pedigree completeness.

    $ arbaso completeness:14
    Harkaitz Agirre Ezama (*1991, Azpeitia) [PWB3-BYY]: pedigree completeness
      gen  1:      2 / 2      (100.0%)  avg birth 1962  avg marriage 1989  avg death -    
      gen  2:      4 / 4      (100.0%)  avg birth 1937  avg marriage -     avg death 2026 
      gen  3:      8 / 8      (100.0%)  avg birth 1893  avg marriage 1921  avg death 1963 
      gen  4:     16 / 16     (100.0%)  avg birth 1861  avg marriage 1886  avg death -    
      gen  5:     32 / 32     (100.0%)  avg birth 1831  avg marriage 1857  avg death 1881 
      gen  6:     63 / 64     ( 98.4%)  avg birth 1797  avg marriage 1824  avg death 1863 
      gen  7:    120 / 128    ( 93.8%)  avg birth 1764  avg marriage 1789  avg death 1826 
      gen  8:    238 / 256    ( 93.0%)  avg birth 1730  avg marriage 1756  avg death 1798 
      gen  9:    476 / 512    ( 93.0%)  avg birth 1697  avg marriage 1722  avg death 1764 
      gen 10:    860 / 1024   ( 84.0%)  avg birth 1664  avg marriage 1690  avg death 1727 
      gen 11:   1251 / 2048   ( 61.1%)  avg birth 1632  avg marriage 1658  avg death 1693 
      gen 12:   1800 / 4096   ( 43.9%)  avg birth 1600  avg marriage 1625  avg death 1661 
      gen 13:   2427 / 8192   ( 29.6%)  avg birth 1570  avg marriage 1595  avg death 1628 
      gen 14:   2714 / 16384  ( 16.6%)  avg birth 1542  avg marriage 1567  avg death 1608 
      overall: 10011 / 32766 (30.6%)

#### `tree`: flat CSV tree (ancestors + children/siblings)

    $ arbaso -c domingo_ezama_aguirre.json select:PWRK-J2L tree:5

    SELF;Domingo;Ezama Aguirre;*1896, Errezil;PWRK-J2L
    C1;José Julian;Ezama Macazaga;*1930, Irun;PCWX-ZZ3
    C2;Eugenio;Ezama Macazaga;1935-2025, Irun;PWFT-PCX
    F;Valerio;Ezama Galarraga;*1864, Errezil;PWBL-Y6B
    FF;Jose Bernardo;Ezama Sasiain;*1827, Errezil;GR1M-K3P
    FFF;Juan Ygnacio;Ezama Texeria;1787-1850, Errezil;GRBP-THR
    ...

#### `warnings`: data-inconsistency report

    $ arbaso -c domingo_ezama_aguirre.json select:PWRK-J2L warnings:10

    Domingo Ezama Aguirre: analyzed 921 ancestors

(No warnings listed below that line means none were raised across all
921 analyzed ancestors.)

#### `DefaultIndividuals`: run without any `select:` at all

`josefa_arrizavalaga_querejeta.json` sets `"DefaultIndividuals":
["PWR2-H2S"]`, so a bare `summary` (no `select:` on the command line)
already reports on Josefa:

    $ arbaso -c josefa_arrizavalaga_querejeta.json summary

    Josefa Arrizabalaga Querejeta
    FSID:  PWR2-H2S
    Sex:   F
    Born:  1905, Zestoa, Gipuzkoa, Basque Country
    Family:
        Francisco Huegun Arizaga (*1900, Zarautz) [PWR2-T38]
      * Josefa Arrizabalaga Querejeta (*1905, Zestoa) [PWR2-H2S]
      Marr:  20 de enero de 1927, Aizarnazabal, Gipuzkoa, Basque Country
    Parents:
        Jose Ramon Arrizabalaga Unanue (*1877, Aizarnazabal) [PW16-84V]
        Mª Josefa Querejeta (*1881, Zestoa) [PW16-2MY]
      *   Josefa Arrizabalaga Querejeta (*1905, Zestoa) [PWR2-H2S]

#### `relationship`: how two individuals are related, and the chain between them

    $ arbaso -c josefa_arrizavalaga_querejeta.json \
        select:PWR2-H2S select:LHVL-VZ4 relationship

    Josefa Arrizabalaga Querejeta and Carlos III «el Noble» Navarra: Carlos III «el Noble» Navarra is Josefa Arrizabalaga Querejeta's great-great-great-great-great-great-great-great-great-great-great-great-great-great-grandparent
      common ancestor: Carlos III «el Noble» Navarra (LHVL-VZ4), 16 generations from Josefa Arrizabalaga Querejeta, 0 generations from Carlos III «el Noble» Navarra
      Josefa Arrizabalaga Querejeta (*1905, Zestoa) [PWR2-H2S]
      -> Jose Ramon Arrizabalaga Unanue (*1877, Aizarnazabal) [PW16-84V]
      -> Jose Manuel Arrizabalaga Oliden (*1849, Aizarnazabal) [P43V-TBV]
      -> Jose Maria Arrizabalaga Echezarreta (1805-1883, Aizarnazabal) [P43V-GSL]
      -> Josef Ygnacio Arrizabalaga Berachotegui (1747-1816, Azkoitia) [P449-Y5N]
      -> Josepha Cathalina Berasategui Errasquin (*1724, Azpeitia) [KZGB-FD6]
      -> Martin Berasategui, Berunça Sagasti (1684-1751, Gipuzkoa) [GW83-H9T]
      -> ANTONIA BERUNZASAGASTI LAZCANO (1658-1721, Zegama) [GWFV-ZQJ]
      -> Mariandres Lazcano Lece (1627-1689, San Martín) [K8NQ-4NP]
      -> Domingo, Lazcano Iturburu, Arrieta (1581-1666, San Martín) [LY3H-QJS]
      -> Domingo Lazcano Yturburu Mendalde (1560-1635, Zegama) [GX49-ZSS]
      -> Pedro Lazcano Yturburu Gorospe (*1521) [GXD3-LFT]
      -> Domingo Lazcano Yturburu Cabrera (*1505, Zegama) [GXD4-JFW]
      -> Bernardino Lazcano Zuñiga (1470-1522) [GKWN-MWR]
      -> Leonor Zúñiga Navarra (1420-1489) [L7R9-75N]
      -> Juana Navarra Esparza (1395-1455) [G7RF-Y3L]
      -> Carlos III «el Noble» Navarra (1361-1425, Mantes-la-Jolie) [LHVL-VZ4]

Other analysis operations documented in `arbaso.1.md`'s "ANALYSIS"
section: `template` (text/report templates), `inbreeding`,
`completeness`, `relatedness`, `research`, `researchfile` (the
per-individual research-notes file) and `audit` (data-completeness
report over the whole tree or a selection).

## Historical research

Graph generation and analysis combine well for historical research:
a `pedigree` chart colored by `inbreeding` makes a famously inbred
lineage visible at a glance, while `inbreeding`/`summary`/`warnings`
back it up with hard numbers.

**Carlos II of Spain**, last Habsburg king of Spain, is the textbook
case: centuries of Habsburg/Habsburg and Habsburg/Trastámara
intermarriage (meant to keep thrones and territory within the
family) left him with severe health problems and no surviving
children, ending the Spanish Habsburg line.

    arbaso -c carlos_ii.json \
           pedigree:7,title='Carlos II',subtitle='House of Habsburg - Inbreeding graph',color=inbreeding,o=carlos_ii_inbred.svg

![Carlos II of Spain, pedigree colored by inbreeding coefficient](examples/img/carlos_ii_inbred.png)

#### `summary`

    $ arbaso -c carlos_ii.json summary

    Carlos de España
    FSID:  PHYZ-MZ5
    Sex:   M
    Born:  6 listopada 1661 r., Madrid, Hiszpania
    Died:  1 Nov 1700, Madrid, Madrid, España
    Buri:  Real Sitio de San Lorenzo de El Escorial San Lorenzo de El Escorial, Provincia de Madrid, Madrid, Spain
    Family:
      * Carlos de España (1661-1700, Madrid) [PHYZ-MZ5]
        Mariana de Neoburgo (1667-1740, Schloss Benrath) [G7Y3-5YS]
      Marr:  4 de mayo de 1690, Valladolid, Valladolid, Castilla y León, España
      * Carlos de España (1661-1700, Madrid) [PHYZ-MZ5]
        Marie-Louise d'Orléans (1662-1689, Paris) [PHLB-SS6]
      Marr:  31 de agosto de 1679, Francia
    Parents:
        Felipe De Habsbourg D' Espagne (1605-1665, Valladolid) [LJLR-Z1Q]
        Maria Anna von Österreich (1634-1696, Wien) [LZ6B-LST]
      Marr:  7 de octubre de 1649, Navalcarnero, Madrid, España
      *   Carlos de España (1661-1700, Madrid) [PHYZ-MZ5]

His own parents (Felipe IV and Mariana of Austria) were uncle and
niece — one of several repeated close family marriages up his
lineage.

#### `inbreeding`: a single number telling the whole story

    $ arbaso -c carlos_ii.json inbreeding

    Carlos de España (1661-1700, Madrid) [PHYZ-MZ5]: F = 24.8668% (0.248668)

An inbreeding coefficient (`F`) this high — close to what full
siblings' own children would have (25%) — is extraordinary for a
single individual several generations removed from any one shared
ancestor; it reflects just how small and closed the pool of
intermarrying Habsburg/Spanish/Austrian royals had become by his
generation.

#### `warnings`: data quality issues surface real historical patterns too

    $ arbaso -c carlos_ii.json warnings:12

    W Carlos de España (1661-1700, Madrid) [PHYZ-MZ5]: analyzed 773 ancestors
    W[9] Felipe De Habsbourg D' Espagne (1605-1665, Valladolid) [LJLR-Z1Q]: has a 29 year age gap with spouse Maria Anna von Österreich
    W[8] Felipe De Habsbourg D' Espagne (1605-1665, Valladolid) [LJLR-Z1Q]: was only 10 years old when getting married
    W[8] Élisabeth de France (1602-1644, Fontainebleau) [GXVZ-PZT]: was only 13 years old when getting married
    ...

Here these "warnings" aren't data-entry mistakes to fix: they're
genuine historical facts about royal marriage customs of the era
(child betrothals/marriages, large spouse age gaps) surfacing
automatically from the same data-quality checks meant to catch
typos in a regular family tree.

## Quick start

    # One-off: explore a GEDCOM file directly.
    arbaso -i tree.ged select:ABCD-123 summary

    # Recommended: set up ~/.config/arbaso/{arbaso.ged,arbaso.json,research.csv}
    # (see arbaso.1.md, "CONFIGURING YOUR TREE") and then just run:
    arbaso select:surname=Agirre,birth=1800:1850:Bizkaia summary
    arbaso select:ABCD-123 tree:7
    arbaso familysearch:a=6,o=arbaso.ged

See `arbaso.1.md` for everything else, including using `go-arbaso` as
a Go library.
