package airun

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// RunRow is one ai_runs row as the insights read it. Empty strings stand for
// NULL columns.
type RunRow struct {
	ID            int64
	Kind          Kind
	StartedAt     time.Time
	FinishedAt    *time.Time
	Status        Status
	Provider      string
	Model         string
	PromptVersion string
	Chooser       Chooser
	Tokens        Tokens
	// DurationMs is the run's wall time; nil for runs made before it was
	// recorded and for runs still running.
	DurationMs     *int64
	ScoreJSON      string
	ViolationsJSON string
	Outcome        string
}

// RunDetailRow adds what only the run detail shows.
type RunDetailRow struct {
	RunRow
	ScopeJSON   string
	Instruction string
	Notes       string
	ErrorKey    string
	AppVersion  string
	// ContainerID is the code execution container the run used (the last one).
	ContainerID string
	PromptText  string
	// RepairAttempts is the number of repair rounds of a generation run.
	RepairAttempts int
}

// StepView is one step of a run's detail. For an llm_call Args and Result are cut to 8192
// characters (Truncated says so); for an llm_call they hold the stored
// request and response. Empty means none.
type StepView struct {
	Seq               int
	Type              StepType
	Name              string
	Args              string
	ArgsTruncated     bool
	Result            string
	ResultTruncated   bool
	IsError           bool
	DurationMs        int64
	InputTokens       int64
	OutputTokens      int64
	WebSearchRequests int64
	StartedAt         *time.Time
	TTFTMs            *int64
	CacheReadTokens   int64
	CacheWriteTokens  int64
	ReasoningTokens   int64
	ThinkingChars     int64
	ServedModel       string
	ProviderRequestID string
	// Caller says who called a tool_call step (direct or code_execution) and
	// CallerToolID the code's server tool use id; empty for other steps.
	Caller       string
	CallerToolID string
}

// Correction counts a run's generated plates and those the user changed
// before pinning them (D24); the assistant changes the run made with how
// many the user undid in full (Undone) or in full or in part (Touched); and
// the plates the run created or updated (Wrote) with how many the user
// changed after it (WroteCorrected).
type Correction struct {
	Generated      int
	Corrected      int
	Changes        int
	Undone         int
	Touched        int
	Wrote          int
	WroteCorrected int
}

// Outcome is a run's outcome derived from what the user kept or changed
// (D1 of the plan redesign: there is no accept or discard any more). A
// stored decided outcome (accepted, partially_accepted, discarded) was
// written by the accept, discard and confirm calls before they went and
// wins. Otherwise a run that generated plates is accepted when the user
// changed none of them, discarded when they changed every one and
// partially_accepted in between (the D24 correction counts: a user update
// or delete, or another agent or generator run's, before the plate was
// pinned). A run
// that generated none but made assistant changes is judged by their undos
// the same way, and a run with neither by the plates it wrote (a side swap
// updates plates only). A run that wrote nothing keeps its stored value.
func (c Correction) Outcome(stored string) string {
	switch {
	case stored != "" && stored != "open":
		return stored
	case c.Generated > 0:
		return judge(c.Corrected, c.Corrected, c.Generated)
	case c.Changes > 0:
		return judge(c.Touched, c.Undone, c.Changes)
	case c.Wrote > 0:
		return judge(c.WroteCorrected, c.WroteCorrected, c.Wrote)
	default:
		return stored
	}
}

// judge is the outcome of n results of which touched were changed at all
// and gone were changed in full.
func judge(touched, gone, n int) string {
	switch {
	case touched == 0:
		return "accepted"
	case gone >= n:
		return "discarded"
	default:
		return "partially_accepted"
	}
}

// Rate is Corrected / Generated, or nil when the run generated no plates.
func (c Correction) Rate() *float64 {
	if c.Generated == 0 {
		return nil
	}
	r := float64(c.Corrected) / float64(c.Generated)
	return &r
}

// RunQuery selects runs: Kind and the started_at range [From, To) are
// optional; BeforeID > 0 lists runs with smaller ids; Limit < 0 lists all.
type RunQuery struct {
	Kind     Kind
	From     *time.Time
	To       *time.Time
	BeforeID int64
	Limit    int
}

// InsightsStore reads the run log. Every method is one query.
type InsightsStore interface {
	ListRuns(ctx context.Context, q RunQuery) ([]RunRow, error)
	// GetRun returns domain.ErrNotFound for an unknown id.
	GetRun(ctx context.Context, id int64) (RunDetailRow, error)
	ListSteps(ctx context.Context, runID int64) ([]StepView, error)
	// Corrections returns D24 counts for the runs with ids in [minID, maxID]
	// that generated plates.
	Corrections(ctx context.Context, minID, maxID int64) (map[int64]Correction, error)
	// Edits returns how many rows each agent run edited, for the runs with
	// ids in [minID, maxID] that have agent events.
	Edits(ctx context.Context, minID, maxID int64) (map[int64]int, error)
	// DiscoverySuggestions returns the suggestions each run with an id in
	// [minID, maxID] stored and how many were accepted.
	DiscoverySuggestions(ctx context.Context, minID, maxID int64) (map[int64]SuggestionCount, error)
}

// SuggestionCount is a discovery run's stored suggestions and the accepted
// ones.
type SuggestionCount struct {
	Suggestions int
	Accepted    int
}

// RunSummary is a run with its estimated cost (nil when unpriced) and
// correction rate (nil when it generated no plates). Edits is the number of
// plates and sessions an agent run changed, nil for a run without events.
type RunSummary struct {
	RunRow
	CostUSD        *float64
	CorrectionRate *float64
	Edits          *int
}

// RunDetail is a run's summary, detail fields and steps.
type RunDetail struct {
	RunSummary
	ScopeJSON   string
	Instruction string
	Notes       string
	ErrorKey    string
	AppVersion  string
	ContainerID string
	PromptText  string
	// RepairAttempts is the number of repair rounds of a generation run.
	RepairAttempts int
	Steps          []StepView
}

// RunsPage is one page of runs; NextCursor is nil on the last page.
type RunsPage struct {
	Items      []RunSummary
	NextCursor *int64
}

// WeekBucket aggregates the runs started in the week from Start (a Monday).
// Accepted counts accepted and partially accepted runs. CostUSD sums the
// priced runs; UnpricedRuns are left out of it.
type WeekBucket struct {
	Start           time.Time
	Runs            int
	Accepted        int
	Discarded       int
	CorrectionRate  *float64
	CostUSD         float64
	CostPerAccepted *float64
	UnpricedRuns    int
}

// VersionGroup aggregates runs by kind, prompt version and model. ScoreAvg
// averages every numeric leaf of score_json (nested keys joined with "."),
// over the runs that have it, except per-date entries (a key that is a
// YYYY-MM-DD date, such as cook_occasions.per_day): each run plans other
// dates, so their average means nothing. Violations counts violations by
// rule. Tokens sums the runs' tokens; Edits sums the edits of a chat group
// and is nil for the other kinds.
type VersionGroup struct {
	Kind          Kind
	PromptVersion string
	Model         string
	Runs          int
	Tokens        Tokens
	Edits         *int
	// Suggestions and Accepted count a discovery group's suggestions; nil for
	// the other kinds.
	Suggestions *int
	Accepted    *int
	ScoreAvg    map[string]float64
	Violations  map[string]int
}

// Discovery aggregates the discovery runs of the range. AcceptanceRate is nil
// without suggestions; CostPerAcceptedRecipe (all discovery cost, searches
// included, over the accepted suggestions) is nil without accepted ones.
type Discovery struct {
	Runs                  int
	Suggestions           int
	Accepted              int
	AcceptanceRate        *float64
	CostPerAcceptedRecipe *float64
}

// Report is the insights over a date range.
type Report struct {
	Weeks      []WeekBucket
	Discovery  Discovery
	ByVersion  []VersionGroup
	PricesAsOf string
}

// PriceInfo is a model's effective price.
type PriceInfo struct {
	Model  string
	Price  *Price
	Source PriceSource
	AsOf   string
}

// Insights is the read side of the run log: runs, run detail, weekly trends
// and prices. Costs are computed on read, so a changed price re-prices
// history.
type Insights struct {
	store  InsightsStore
	prices func(ctx context.Context) (map[string]Price, error)
}

// NewInsights builds the read service. prices returns the current
// ai.price_overrides.
func NewInsights(store InsightsStore, prices func(ctx context.Context) (map[string]Price, error)) *Insights {
	return &Insights{store: store, prices: prices}
}

// Runs lists one page of runs, newest first. q.Limit must be positive.
func (s *Insights) Runs(ctx context.Context, q RunQuery) (RunsPage, error) {
	limit := q.Limit
	q.Limit = limit + 1
	rows, err := s.store.ListRuns(ctx, q)
	if err != nil {
		return RunsPage{}, fmt.Errorf("list runs: %w", err)
	}
	var page RunsPage
	if len(rows) > limit {
		rows = rows[:limit]
		next := rows[limit-1].ID
		page.NextCursor = &next
	}
	page.Items, _, err = s.summarize(ctx, rows)
	return page, err
}

// Run returns one run with its steps in seq order.
func (s *Insights) Run(ctx context.Context, id int64) (RunDetail, error) {
	row, err := s.store.GetRun(ctx, id)
	if err != nil {
		return RunDetail{}, fmt.Errorf("get run %d: %w", id, err)
	}
	sums, _, err := s.summarize(ctx, []RunRow{row.RunRow})
	if err != nil {
		return RunDetail{}, err
	}
	steps, err := s.store.ListSteps(ctx, id)
	if err != nil {
		return RunDetail{}, fmt.Errorf("list steps of run %d: %w", id, err)
	}
	return RunDetail{
		RunSummary:     sums[0],
		ScopeJSON:      row.ScopeJSON,
		Instruction:    row.Instruction,
		Notes:          row.Notes,
		ErrorKey:       row.ErrorKey,
		AppVersion:     row.AppVersion,
		ContainerID:    row.ContainerID,
		PromptText:     row.PromptText,
		RepairAttempts: row.RepairAttempts,
		Steps:          steps,
	}, nil
}

// summarize adds costs and correction rates to rows with one corrections
// query over the rows' id range, and returns the corrections too.
func (s *Insights) summarize(ctx context.Context, rows []RunRow) ([]RunSummary, map[int64]Correction, error) {
	out := make([]RunSummary, len(rows))
	if len(rows) == 0 {
		return out, nil, nil
	}
	overrides, err := s.prices(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("price overrides: %w", err)
	}
	minID, maxID := idRange(rows)
	corr, err := s.store.Corrections(ctx, minID, maxID)
	if err != nil {
		return nil, nil, fmt.Errorf("corrections: %w", err)
	}
	edits, err := s.store.Edits(ctx, minID, maxID)
	if err != nil {
		return nil, nil, fmt.Errorf("edits: %w", err)
	}
	for i, r := range rows {
		r.Outcome = corr[r.ID].Outcome(r.Outcome)
		out[i] = RunSummary{
			RunRow:         r,
			CostUSD:        Cost(r.Model, r.Provider, r.Tokens, overrides),
			CorrectionRate: corr[r.ID].Rate(),
		}
		if n, ok := edits[r.ID]; ok {
			out[i].Edits = &n
		}
	}
	return out, corr, nil
}

func idRange(rows []RunRow) (minID, maxID int64) {
	minID, maxID = rows[0].ID, rows[0].ID
	for _, r := range rows[1:] {
		minID, maxID = min(minID, r.ID), max(maxID, r.ID)
	}
	return minID, maxID
}

// Weekly reports the runs started in the Monday-based weeks covering the
// dates [from, to] (every week, empty ones included) and grouped by kind,
// prompt version and model.
func (s *Insights) Weekly(ctx context.Context, from, to time.Time) (Report, error) {
	// The first bucket covers its whole week, not just the days from on.
	from = monday(from)
	end := to.AddDate(0, 0, 1)
	rows, err := s.store.ListRuns(ctx, RunQuery{From: &from, To: &end, Limit: -1})
	if err != nil {
		return Report{}, fmt.Errorf("list runs: %w", err)
	}
	sums, corr, err := s.summarize(ctx, rows)
	if err != nil {
		return Report{}, err
	}
	var disc []RunSummary
	var discRows []RunRow
	for _, r := range sums {
		if r.Kind == KindDiscovery {
			disc = append(disc, r)
			discRows = append(discRows, r.RunRow)
		}
	}
	var counts map[int64]SuggestionCount
	if len(disc) > 0 {
		minID, maxID := idRange(discRows)
		if counts, err = s.store.DiscoverySuggestions(ctx, minID, maxID); err != nil {
			return Report{}, fmt.Errorf("discovery suggestions: %w", err)
		}
	}
	return Report{
		Weeks:      weekBuckets(from, to, sums, corr),
		Discovery:  discoveryTotals(disc, counts),
		ByVersion:  versionGroups(sums, counts),
		PricesAsOf: PricesAsOf,
	}, nil
}

func monday(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

func weekBuckets(from, to time.Time, sums []RunSummary, corr map[int64]Correction) []WeekBucket {
	var weeks []WeekBucket
	index := map[time.Time]int{}
	for w := monday(from); !w.After(to); w = w.AddDate(0, 0, 7) {
		index[w] = len(weeks)
		weeks = append(weeks, WeekBucket{Start: w})
	}
	generated := make([]Correction, len(weeks))
	for _, r := range sums {
		i, ok := index[monday(r.StartedAt)]
		if !ok || r.Kind == KindDiscovery {
			continue // discovery has its own block (B7)
		}
		b := &weeks[i]
		b.Runs++
		switch r.Outcome {
		case "accepted", "partially_accepted":
			b.Accepted++
		case "discarded":
			b.Discarded++
		}
		if r.CostUSD == nil {
			b.UnpricedRuns++
		} else {
			b.CostUSD += *r.CostUSD
		}
		c := corr[r.ID]
		generated[i].Generated += c.Generated
		generated[i].Corrected += c.Corrected
	}
	for i := range weeks {
		weeks[i].CorrectionRate = generated[i].Rate()
		if weeks[i].Accepted > 0 {
			v := weeks[i].CostUSD / float64(weeks[i].Accepted)
			weeks[i].CostPerAccepted = &v
		}
	}
	return weeks
}

// discoveryTotals sums the discovery runs' suggestions and cost.
func discoveryTotals(runs []RunSummary, counts map[int64]SuggestionCount) Discovery {
	d := Discovery{Runs: len(runs)}
	var cost float64
	for _, r := range runs {
		d.Suggestions += counts[r.ID].Suggestions
		d.Accepted += counts[r.ID].Accepted
		if r.CostUSD != nil {
			cost += *r.CostUSD
		}
	}
	if d.Suggestions > 0 {
		v := float64(d.Accepted) / float64(d.Suggestions)
		d.AcceptanceRate = &v
	}
	if d.Accepted > 0 {
		v := cost / float64(d.Accepted)
		d.CostPerAcceptedRecipe = &v
	}
	return d
}

func versionGroups(runs []RunSummary, counts map[int64]SuggestionCount) []VersionGroup {
	type key struct {
		kind           Kind
		version, model string
	}
	type acc struct {
		g      VersionGroup
		sums   map[string]float64
		counts map[string]int
	}
	groups := map[key]*acc{}
	var order []key
	for _, r := range runs {
		k := key{r.Kind, r.PromptVersion, r.Model}
		a, ok := groups[k]
		if !ok {
			a = &acc{
				g:    VersionGroup{Kind: r.Kind, PromptVersion: r.PromptVersion, Model: r.Model, ScoreAvg: map[string]float64{}, Violations: map[string]int{}},
				sums: map[string]float64{}, counts: map[string]int{},
			}
			groups[k] = a
			order = append(order, k)
		}
		a.g.Runs++
		a.g.Tokens.Input += r.Tokens.Input
		a.g.Tokens.Output += r.Tokens.Output
		a.g.Tokens.Reasoning += r.Tokens.Reasoning
		a.g.Tokens.CacheRead += r.Tokens.CacheRead
		a.g.Tokens.CacheWrite += r.Tokens.CacheWrite
		a.g.Tokens.WebSearchRequests += r.Tokens.WebSearchRequests
		if r.Kind == KindDiscovery {
			if a.g.Suggestions == nil {
				a.g.Suggestions, a.g.Accepted = new(int), new(int)
			}
			*a.g.Suggestions += counts[r.ID].Suggestions
			*a.g.Accepted += counts[r.ID].Accepted
		}
		if r.Kind == KindChat {
			if a.g.Edits == nil {
				a.g.Edits = new(int)
			}
			if r.Edits != nil {
				*a.g.Edits += *r.Edits
			}
		}
		if r.ScoreJSON != "" {
			var score any
			if json.Unmarshal([]byte(r.ScoreJSON), &score) == nil {
				numericLeaves("", score, func(path string, v float64) {
					a.sums[path] += v
					a.counts[path]++
				})
			}
		}
		if r.ViolationsJSON != "" {
			var vs []struct {
				Rule string `json:"rule"`
			}
			if json.Unmarshal([]byte(r.ViolationsJSON), &vs) == nil {
				for _, v := range vs {
					if v.Rule != "" {
						a.g.Violations[v.Rule]++
					}
				}
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		if a.version != b.version {
			return a.version < b.version
		}
		return a.model < b.model
	})
	out := make([]VersionGroup, len(order))
	for i, k := range order {
		a := groups[k]
		for path, sum := range a.sums {
			a.g.ScoreAvg[path] = sum / float64(a.counts[path])
		}
		out[i] = a.g
	}
	return out
}

// numericLeaves calls fn for every number in v, keyed by its dotted path.
// Arrays and date-keyed entries are skipped.
func numericLeaves(path string, v any, fn func(string, float64)) {
	switch x := v.(type) {
	case float64:
		if path != "" {
			fn(path, x)
		}
	case map[string]any:
		for k, child := range x {
			if _, err := time.Parse(time.DateOnly, k); err == nil {
				continue
			}
			p := k
			if path != "" {
				p = path + "." + k
			}
			numericLeaves(p, child, fn)
		}
	}
}

// Price returns model's effective price: an override, a built-in entry or
// none.
func (s *Insights) Price(ctx context.Context, model string) (PriceInfo, error) {
	overrides, err := s.prices(ctx)
	if err != nil {
		return PriceInfo{}, fmt.Errorf("price overrides: %w", err)
	}
	info := PriceInfo{Model: model, AsOf: PricesAsOf}
	p, src := LookupPrice(model, overrides)
	info.Source = src
	if src != PriceNone {
		info.Price = &p
	}
	return info, nil
}
