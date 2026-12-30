package food

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
)

// Match statuses of one ingredient line (spec MATCH-2).
const (
	// MatchMatched: a confident match.
	MatchMatched = "matched"
	// MatchClosest: an immaterial seasoning line uses the closest food of the
	// same kind (research section 3.2 "Materiality").
	MatchClosest = "closest"
	// MatchUnmatched: no confident match; Reason says why, Tried what ran.
	MatchUnmatched = "unmatched"
)

// Reasons a line stays unmatched.
const (
	ReasonNoCandidate = "no_candidate"
	ReasonState       = "state_mismatch"
	ReasonKcal        = "implausible_kcal"
	ReasonGrams       = "no_grams"
	ReasonNutrition   = "no_nutrition"
)

const (
	matchSearchLimit   = 5
	matchMaxCandidates = 12
	matchParallel      = 4
	// immaterialGrams and immaterialShare bound a seasoning line that may use
	// the closest food: under 5 g and under 2 % of the recipe's kcal.
	immaterialGrams = 5.0
	immaterialShare = 0.02
)

// MatchLine is one cleaned ingredient line (MATCH-1 done by the importer).
type MatchLine struct {
	Name         string
	Alternatives []string
	Note         string
	Amount       float64
	Unit         string
	// PortionGrams is the importer's grams per count unit, nil when unknown.
	PortionGrams *float64
	// ToTaste: the line has no amount ("Salz", "nach Geschmack") and needs none.
	ToTaste bool
}

// MatchRequest is one recipe's lines.
type MatchRequest struct {
	Lang  string
	Lines []MatchLine
	// Requested is work the user asked for (an import): the cap guard warns
	// at the cap instead of refusing.
	Requested bool
	// LocalOnly matches against the catalogue only: no FDC, OFF or LLM.
	LocalOnly bool
	// Ref names the recipe in the run scope (its source URL).
	Ref string
}

// LineMatch is the outcome for one line.
type LineMatch struct {
	Status     string      `json:"status"`
	Reason     string      `json:"reason,omitempty"`
	Tried      []string    `json:"tried"`
	Candidates []Candidate `json:"candidates"`
	// Pick indexes Candidates; -1 when unmatched.
	Pick int `json:"pick"`
	// Grams of the whole line, nil for a to-taste line or when unknown.
	Grams *float64 `json:"grams"`
	// PortionGrams is the grams per count unit the match used, if any.
	PortionGrams *float64 `json:"portion_grams,omitempty"`
	// Name is the line name or the alternative that matched.
	Name string `json:"name"`

	entry   *Synonym
	names   Names // the line's names for a food new to the catalogue
	state   string
	toTaste bool
	// best is the ladder's confident candidate index, -1 when none.
	best int
}

// MatchResult is a recipe's lines in order.
type MatchResult struct {
	Lines []LineMatch
	// CapWarning: the month's Chef cap is reached; the requested match ran.
	CapWarning bool
	// AIFailure is the kind of the failure of the recipe's AI work
	// (llm.FailureKind), "" when it ran or did not run: no provider and a
	// Chef that is off are no failure.
	AIFailure string
}

// MatchPermit is the answer of a MatchGuard for one recipe's AI work.
type MatchPermit struct {
	// Run: the capped chef_match run may run; Warn: it runs at the cap.
	Run, Warn bool
	// Uncapped: the Chef is off but a provider is set, so the recipe gets
	// the uncapped lookup run kind (AI translation and pick) it had before
	// the Chef existed.
	Uncapped bool
}

// MatchGuard is the Chef cap guard for one recipe's AI work.
type MatchGuard func(ctx context.Context, requested bool) (MatchPermit, error)

// LangSearcher searches Open Food Facts by name in a language.
type LangSearcher interface {
	SearchByNameLang(ctx context.Context, query, lang string, limit int) ([]Candidate, error)
}

// Matcher is the one matching path for imports, Discover and later Chef
// finds (MATCH-4): clean lines in, catalogue -> FDC -> OFF, confidence
// checks, and with a provider one chef_match call per recipe that picks
// among the fetched candidates.
type Matcher struct {
	repo  Repository
	fdc   FoodProvider // may be nil
	off   LangSearcher // may be nil
	llm   llm.Resolver
	runs  *airun.Recorder
	guard MatchGuard
}

// NewMatcher builds a Matcher without a provider.
func NewMatcher(repo Repository, fdc FoodProvider, off LangSearcher) *Matcher {
	return &Matcher{repo: repo, fdc: fdc, off: off}
}

// WithPicker enables the chef_match call: resolver, run log and cap guard.
func (m *Matcher) WithPicker(resolver llm.Resolver, runs *airun.Recorder, guard MatchGuard) *Matcher {
	m.llm, m.runs, m.guard = resolver, runs, guard
	return m
}

// WithoutPicker returns the matcher with the ladder only: no chef_match call,
// so no AI run and no cap spend (rule-based callers such as substitutions).
func (m *Matcher) WithoutPicker() *Matcher {
	c := *m
	c.llm, c.runs, c.guard = nil, nil, nil
	return &c
}

// Match matches every line of one recipe.
func (m *Matcher) Match(ctx context.Context, req MatchRequest) (*MatchResult, error) {
	leaves, err := listLeavesOf(ctx, m.repo)
	if err != nil {
		return nil, err
	}
	res, err := m.Decide(ctx, req, m.gather(ctx, req, leaves))
	if err != nil {
		return nil, err
	}
	for _, l := range res.Lines {
		if l.Pick < 0 {
			continue
		}
		c := &l.Candidates[l.Pick]
		if f := leafOf(leaves, *c); f != nil {
			c.Stored, c.LeafID = f.GateAllergens(), f.ID
		}
	}
	return res, nil
}

// leafOf is the catalogue leaf EnsureLeaf returns for c, nil when it would
// add one.
func leafOf(leaves []catalogueLeaf, c Candidate) *Food {
	if c.ExistingID == nil {
		return duplicateLeaf(leaves, c)
	}
	for _, l := range leaves {
		if l.food.ID == *c.ExistingID {
			return l.food
		}
	}
	return nil
}

// Gather runs the ladder for every line: candidates and the confident
// candidate without a provider.
func (m *Matcher) Gather(ctx context.Context, req MatchRequest) ([]LineMatch, error) {
	leaves, err := listLeavesOf(ctx, m.repo)
	if err != nil {
		return nil, err
	}
	return m.gather(ctx, req, leaves), nil
}

func (m *Matcher) gather(ctx context.Context, req MatchRequest, leaves []catalogueLeaf) []LineMatch {
	out := make([]LineMatch, len(req.Lines))
	sem := make(chan struct{}, matchParallel)
	var wg sync.WaitGroup
	for i, l := range req.Lines {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i] = m.gatherLine(ctx, req, leaves, l)
		}()
	}
	wg.Wait()
	return out
}

// Decide settles each line: the provider's pick when it is confident, else
// the ladder's; then the materiality rule for seasoning lines.
func (m *Matcher) Decide(ctx context.Context, req MatchRequest, lines []LineMatch) (*MatchResult, error) {
	res := &MatchResult{Lines: lines}
	var picks []int
	if !req.LocalOnly && m.guard != nil && m.llm != nil {
		permit, err := m.guard(ctx, req.Requested)
		if err != nil {
			return nil, fmt.Errorf("match: cap guard: %w", err)
		}
		switch {
		case permit.Run:
			res.CapWarning = permit.Warn
			picks, res.AIFailure = m.aiPass(ctx, req, lines, airun.KindChefMatch)
		case permit.Uncapped:
			picks, res.AIFailure = m.aiPass(ctx, req, lines, airun.KindLookup)
		}
	}
	for i := range lines {
		nameAsSourced(lines[i].Candidates)
		lines[i].Pick = lines[i].best
		if i < len(picks) && picks[i] >= 0 && picks[i] < len(lines[i].Candidates) && lines[i].check(lines[i].Candidates[picks[i]]) == "" {
			lines[i].Pick = picks[i]
		}
	}
	recipeKcal := 0.0
	for i := range lines {
		l := &lines[i]
		if l.Pick >= 0 {
			l.Status, l.Reason = MatchMatched, ""
			l.nameNewFood(req.Lang)
			if c := l.Candidates[l.Pick]; c.Kcal100g != nil && l.Grams != nil {
				recipeKcal += *c.Kcal100g * *l.Grams / 100
			}
		}
	}
	for i := range lines {
		l := &lines[i]
		if l.Pick < 0 {
			l.closest(recipeKcal)
		}
	}
	return res, nil
}

// nameNewFood gives a picked food that is new to the catalogue the line's
// names; SourceName keeps the database's own.
func (lm *LineMatch) nameNewFood(lang string) {
	c := &lm.Candidates[lm.Pick]
	if c.ExistingID != nil || c.Source == SourceLocal {
		return
	}
	name := lm.names[lang]
	if name == "" {
		name = lm.names[LangEN]
	}
	if name == "" {
		return
	}
	source := c.Names[LangSource]
	c.SourceName, c.Name = source, name
	c.Names = Names{LangSource: source}
	c.Names.merge(lm.names)
}

// nameAsSourced records the original database name of external candidates,
// which for FDC is the English name too when the food has no other.
func nameAsSourced(cs []Candidate) {
	for i := range cs {
		c := &cs[i]
		if c.Source == SourceLocal || c.Names != nil {
			continue
		}
		source := c.SourceName
		if source == "" {
			source = c.Name
		}
		c.Names = Names{LangSource: source}
		if c.Source == SourceFDC && c.Name == source {
			c.Names[LangEN] = source
		}
	}
}

func hasCandidates(lines []LineMatch) bool {
	for _, l := range lines {
		if len(l.Candidates) > 0 {
			return true
		}
	}
	return false
}

// gatherLine runs the ladder for one line: the name first, then each
// alternative, until one is confident. Candidates of every name tried are
// kept for the review and the provider.
func (m *Matcher) gatherLine(ctx context.Context, req MatchRequest, leaves []catalogueLeaf, l MatchLine) LineMatch {
	names := append([]string{l.Name}, l.Alternatives...)
	var all []LineMatch
	for _, name := range names {
		lm := m.gatherName(ctx, req, leaves, l, name, "")
		all = append(all, lm)
		if lm.best >= 0 {
			break
		}
	}
	out := all[len(all)-1]
	if out.best < 0 {
		out = all[0]
	}
	tried, cands := []string{}, []Candidate{}
	if out.best >= 0 {
		cands = append(cands, out.Candidates...)
	}
	for _, lm := range all {
		tried = append(tried, lm.Tried...)
		if lm.best < 0 {
			cands = append(cands, lm.Candidates...)
		}
	}
	out.Tried = tried
	out.Candidates = dedupeCandidates(cands)
	if len(out.Candidates) > matchMaxCandidates {
		out.Candidates = out.Candidates[:matchMaxCandidates]
	}
	return out
}

// gatherName runs catalogue -> FDC -> OFF for one name of a line.
func (m *Matcher) gatherName(ctx context.Context, req MatchRequest, leaves []catalogueLeaf, l MatchLine, name, term string) LineMatch {
	keys := lineKeys(name, l.Note)
	e := synonyms.lookup(keys)
	exact := e != nil
	if e == nil && len(keys) > 0 {
		e = synonyms.suffix(keys[0])
	}
	lm := LineMatch{Name: name, entry: e, best: -1, Pick: -1, Tried: []string{}, Candidates: []Candidate{}, toTaste: l.ToTaste}
	lm.names = newNames(e, exact, name, req.Lang)
	lm.state = lineState(e, name, l)
	lm.Grams, lm.PortionGrams = lineGrams(l, e)
	reason := ReasonNoCandidate

	// 1. Catalogue: the entry's names, then the exact key; prefix and
	// contains matches are candidates only.
	lm.Tried = append(lm.Tried, "catalogue")
	var confident []Candidate
	for _, lf := range leaves {
		if catalogueIdentity(lf.names, e, keys) {
			confident = append(confident, localCandidate(lf))
		}
	}
	if len(keys) > 0 {
		fuzzy, _ := localCandidates(leaves, keys[0])
		confident = append(confident, fuzzy...)
	}
	if len(keys) > 0 {
		// The line's own name beats another name of the same entry: "Sea salt"
		// is the library's "Sea salt", not its "Salt".
		own := func(i int) bool { return confident[i].hasName(keys[0]) }
		sort.SliceStable(confident, func(i, j int) bool { return own(i) && !own(j) })
	}
	lm.Candidates = dedupeCandidates(confident)
	// Exact marks a catalogue leaf that is safe to link without asking: the
	// same name, or the confident match below.
	for i := range lm.Candidates {
		if len(keys) > 0 && lm.Candidates[i].hasName(keys[0]) {
			lm.Candidates[i].Exact = true
		}
	}
	for i, c := range lm.Candidates {
		if i >= len(confident) || !catalogueIdentity(c.leafNames, e, keys) {
			continue
		}
		if r := lm.check(c); r == "" {
			lm.best = i
			lm.Candidates[i].Exact = true
			return lm
		} else if reason == ReasonNoCandidate {
			reason = r
		}
	}
	if req.LocalOnly {
		lm.Reason = reason
		return lm
	}

	// 2. FDC with the entry's English term, the name of an English line, or
	// the provider's translation of a line the table does not know.
	q := fdcQuery(e, keys, req.Lang)
	if q == "" && e == nil {
		q = term
	}
	if q != "" && m.fdcUsable(ctx) {
		lm.Tried = append(lm.Tried, "fdc:"+q)
		cs, err := m.fdc.SearchByName(ctx, q, matchSearchLimit)
		if err != nil {
			slog.WarnContext(ctx, "match: fdc search failed", "query", q, "error", err)
			lm.Tried[len(lm.Tried)-1] += " (failed)"
		}
		fillMissingKcal(cs)
		enrichExistingIDs(leaves, cs)
		if i, r := lm.add(rankExternal(cs, q, preferOf(e), lm.state, ownWords(e, keys))); i >= 0 {
			lm.best = i
			return lm
		} else if r != "" && reason == ReasonNoCandidate {
			reason = r
		}
	}

	// 3. Open Food Facts for branded, regional and composite products.
	if m.off != nil {
		q := name
		if e != nil && e.OFF != "" {
			q = e.OFF
		}
		lang := req.Lang
		if lang != "de" {
			lang = "en"
		}
		lm.Tried = append(lm.Tried, "off:"+lang+":"+q)
		cs, err := m.off.SearchByNameLang(ctx, q, lang, matchSearchLimit)
		if err != nil {
			slog.WarnContext(ctx, "match: off search failed", "query", q, "error", err)
			lm.Tried[len(lm.Tried)-1] += " (failed)"
		}
		fillMissingKcal(cs)
		if i, r := lm.add(rankExternal(cs, matchKey(q), "", lm.state, nil)); i >= 0 {
			lm.best = i
			return lm
		} else if r != "" && reason == ReasonNoCandidate {
			reason = r
		}
	}
	lm.Reason = reason
	return lm
}

// add appends ranked external candidates; the first identity-passing one
// that is confident is returned with its index, else the first reason.
func (lm *LineMatch) add(ranked []rankedCandidate) (int, string) {
	reason := ""
	best := -1
	for _, rc := range ranked {
		lm.Candidates = append(lm.Candidates, rc.c)
		if !rc.identity || best >= 0 {
			continue
		}
		if r := lm.check(rc.c); r == "" {
			best = len(lm.Candidates) - 1
		} else if reason == "" {
			reason = r
		}
	}
	return best, reason
}

func (m *Matcher) fdcUsable(ctx context.Context) bool {
	if m.fdc == nil {
		return false
	}
	if c, ok := m.fdc.(configurable); ok && !c.Configured(ctx) {
		return false
	}
	return true
}

// check applies MATCH-2 to one candidate: nutrition, same state, plausible
// kcal for the group, and an amount in grams. "" means confident.
func (lm *LineMatch) check(c Candidate) string {
	if c.Kcal100g == nil {
		return ReasonNutrition
	}
	if statesConflict(lm.state, stateOf(c.Name+" "+c.SourceName)) {
		return ReasonState
	}
	if lm.entry != nil {
		if !plausibleKcal(lm.entry, c.Kcal100g) {
			return ReasonKcal
		}
	}
	if lm.Grams == nil && !lm.toTaste {
		return ReasonGrams
	}
	return ""
}

// plausibleKcal reports whether kcal per 100 g fits the entry's food group
// (true when the entry, its band or the value is unknown).
func plausibleKcal(e *Synonym, kcal *float64) bool {
	if e == nil || kcal == nil {
		return true
	}
	band, ok := kcalBands[e.Group]
	return !ok || (*kcal >= band[0] && *kcal <= band[1])
}

// closest applies the materiality rule to an unmatched seasoning line: under
// 5 g and under 2 % of the recipe's kcal it takes the first candidate of the
// same group with plausible nutrition.
func (lm *LineMatch) closest(recipeKcal float64) {
	lm.Status = MatchUnmatched
	if lm.entry == nil || !seasoningGroups[lm.entry.Group] {
		return
	}
	grams := 0.0
	if lm.Grams != nil {
		grams = *lm.Grams
	} else if !lm.toTaste {
		return
	}
	if grams >= immaterialGrams {
		return
	}
	band := kcalBands[lm.entry.Group]
	for i, c := range lm.Candidates {
		if c.Kcal100g == nil || *c.Kcal100g < band[0] || *c.Kcal100g > band[1] {
			continue
		}
		if recipeKcal > 0 && *c.Kcal100g*grams/100 >= immaterialShare*recipeKcal {
			continue
		}
		lm.Status, lm.Reason, lm.Pick = MatchClosest, "", i
		return
	}
}

// lineKeys lists the normalized names to look up, most specific first: the
// name with each note word before and after it ("rote Paprikaschote"),
// the name, its "/" parts, then the name without leading words.
func lineKeys(name, note string) []string {
	base := matchKey(name)
	if base == "" {
		return nil
	}
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, w := range strings.Fields(matchKey(note)) {
		if len(w) < 3 {
			continue
		}
		add(w + " " + base)
		add(base + " " + w)
	}
	add(base)
	for _, part := range strings.Split(name, "/") {
		add(matchKey(part))
	}
	words := strings.Fields(base)
	for i := 1; i < len(words); i++ {
		add(strings.Join(words[i:], " "))
	}
	for i := len(words) - 1; i > 0; i-- {
		add(strings.Join(words[:i], " "))
	}
	return keys
}

// lineState is the state the line asks for: a state word in the line, a
// can, else the entry's default.
func lineState(e *Synonym, name string, l MatchLine) string {
	if s := stateOf(name + " " + l.Note); s != "" {
		// "getrocknete Kichererbsen" are the dry ones, not a dried fresh food.
		if s == StateDried && e != nil && e.State == StateDry {
			return StateDry
		}
		return s
	}
	if u := units.Normalize(l.Unit); u == "can" {
		return StateCanned
	}
	if e != nil {
		return e.State
	}
	return ""
}

// lineGrams converts the line's amount to grams: mass directly, volume by
// the entry's density (metric volume of an unknown food as water), count by
// the entry's weight per piece or the importer's estimate.
func lineGrams(l MatchLine, e *Synonym) (grams, perUnit *float64) {
	if l.Amount <= 0 {
		return nil, nil
	}
	u := units.Normalize(l.Unit)
	if def, ok := units.LookupDefault(u); ok {
		switch def.Kind {
		case units.KindMass:
			g := l.Amount * def.Grams
			return &g, nil
		case units.KindVolume:
			d := 0.0
			switch {
			case e != nil && e.Density > 0:
				d = e.Density
			case e != nil:
				d = groupDensity[e.Group]
				if d == 0 {
					d = 1
				}
			case u == "ml" || u == "l" || u == "cl" || u == "dl":
				d = 1
			}
			if d == 0 {
				return nil, nil
			}
			g := l.Amount * def.Grams * d
			return &g, nil
		}
	}
	per := 0.0
	switch {
	case u == "piece" && e != nil && e.PieceG > 0 && !statedWeight(l, u):
		per = e.PieceG
	case l.PortionGrams != nil && *l.PortionGrams > 0:
		per = *l.PortionGrams
	case e != nil && e.PieceG > 0:
		per = e.PieceG
	}
	if per == 0 {
		return nil, nil
	}
	g := l.Amount * per
	return &g, &per
}

// statedWeight: the line itself says what a piece weighs ("2 Fleischtomaten
// (400 g)"), which beats the table; the importer's guess does not.
func statedWeight(l MatchLine, unit string) bool {
	return l.PortionGrams != nil && *l.PortionGrams > 0 && *l.PortionGrams != units.EstimateCountGrams(unit, l.Name)
}

// hasName: one of the catalogue leaf's names has this key.
func (c Candidate) hasName(key string) bool {
	return slices.ContainsFunc(c.leafNames, func(n leafName) bool { return matchKey(n.name) == key })
}

// catalogueIdentity: a leaf of these names is the line's food, by the
// entry's names or the exact key.
func catalogueIdentity(names []leafName, e *Synonym, keys []string) bool {
	return slices.ContainsFunc(names, func(n leafName) bool { return catalogueIdentityName(n, e, keys) })
}

func catalogueIdentityName(n leafName, e *Synonym, keys []string) bool {
	full, base := matchKey(n.name), baseKey(n.name)
	if e != nil && e.Kinds {
		return slices.Contains(keys, full) || slices.Contains(keys, base)
	}
	if e != nil {
		if e.calls(full, n.lang) || e.calls(base, n.lang) {
			return true
		}
		// A leaf another entry owns is a different food.
		if o := synonyms.byName[base]; o != nil && o != e {
			return false
		}
	}
	return len(keys) > 0 && (full == keys[0] || (e == nil && base == keys[0]))
}

func fdcQuery(e *Synonym, keys []string, lang string) string {
	switch {
	case e != nil:
		return e.FDC
	case lang == "en" && len(keys) > 0:
		return keys[0]
	}
	return ""
}

// ownWords are the line's distinguishing words (not state words) a strict
// entry's result must also name; nil for any other entry.
func ownWords(e *Synonym, keys []string) []string {
	if e == nil || !e.Strict || len(keys) == 0 {
		return nil
	}
	var out []string
	for _, w := range strings.Fields(keys[0]) {
		if _, isState := stateWords[w]; !isState {
			out = append(out, w)
		}
	}
	return out
}

func preferOf(e *Synonym) string {
	if e == nil {
		return ""
	}
	return e.FDCPrefer
}

type rankedCandidate struct {
	c        Candidate
	identity bool
	score    float64
}

// externalPenalty marks descriptions that are rarely the generic food.
var externalPenalty = []string{"industrial", "babyfood", "fast foods", "restaurant", "snack", "kit", "pudding", "sandwich"}

// rankExternal orders FDC or OFF results: those naming every query word (or
// the preferred fragment) and every own word first, then generic over branded, the line's
// state, fewer extra words.
func rankExternal(cs []Candidate, query, prefer, state string, own []string) []rankedCandidate {
	qWords := strings.Fields(matchKey(query))
	out := make([]rankedCandidate, 0, len(cs))
	for _, c := range cs {
		desc := c.SourceName
		if desc == "" {
			desc = c.Name
		}
		dk := " " + matchKey(desc) + " "
		rc := rankedCandidate{c: c, identity: true}
		for _, w := range qWords {
			if _, isState := stateWords[w]; isState {
				continue
			}
			if !strings.Contains(dk, " "+strings.TrimSuffix(w, "s")) {
				rc.identity = false
			}
		}
		for _, w := range own {
			if !strings.Contains(dk, " "+strings.TrimSuffix(w, "s")) {
				rc.identity = false
			}
		}
		if prefer != "" && strings.Contains(dk, matchKey(prefer)) {
			rc.identity = true
			rc.score += 10
		}
		if brandCaps(desc) {
			rc.score -= 5
		}
		for _, p := range externalPenalty {
			if strings.Contains(dk, " "+p) {
				rc.score -= 3
			}
		}
		if s := stateOf(desc); s != "" && s == state {
			rc.score += 2
		} else if statesConflict(s, state) {
			rc.score -= 4
		}
		extra := len(strings.Fields(dk)) - len(qWords)
		rc.score -= 0.5 * math.Max(0, float64(extra))
		if c.Source == SourceFDC && c.SourceName == "" {
			c.SourceName = c.Name
			rc.c = c
		}
		out = append(out, rc)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].identity != out[j].identity {
			return out[i].identity
		}
		return out[i].score > out[j].score
	})
	return out
}

// brandCaps reports a word of three or more capital letters ("ON THE
// BORDER", "McDONALD'S"), the mark of a branded FDC entry.
func brandCaps(s string) bool {
	for _, w := range strings.Fields(s) {
		n := 0
		for _, r := range w {
			if unicode.IsUpper(r) {
				n++
			}
		}
		if n >= 3 {
			return true
		}
	}
	return false
}
