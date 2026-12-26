package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
)

// DefaultRuns is how often each scenario runs (spec §8.4).
const DefaultRuns = 3

// Config is an eval run: which chooser plans the measured step, how often
// each scenario runs and the labels the report is keyed by.
type Config struct {
	Chooser airun.Chooser
	Runs    int
	// Model is the LLM's model; the label of scripted runs ("fake" when
	// empty).
	Model string
	// PromptVersion labels the report; empty takes the chooser's version.
	PromptVersion string
	GitSHA        string
	// Live plans with a real provider (PLANTRY_EVAL_LIVE=1); nil scripts the
	// fake client per choice.
	Live *Live
	// Now times the measured step; nil is time.Now.
	Now    func() time.Time
	Logger *slog.Logger
	// KeepDB is a directory the run databases (with the full run steps) are
	// written to and left in, as <scenario>-<run>.db; empty uses a scratch
	// directory that is removed.
	KeepDB string
	// Parallel is how many runs go at once (each has its own database); 0 or 1
	// runs them one after the other, as a live run must. The records keep the
	// scenario and run order. A live run is always one at a time. Now and
	// Logger are called from several goroutines.
	Parallel int
}

// Live is a real LLM provider's client.
type Live struct {
	Provider string
	Client   llm.Client
}

func (c Config) model() string {
	if c.Chooser == airun.ChooserHeuristic {
		return ""
	}
	if c.Model == "" && c.Live == nil {
		return fakeProvider
	}
	return c.Model
}

func (c Config) promptVersion() string {
	switch {
	case c.PromptVersion != "":
		return c.PromptVersion
	case c.Chooser == airun.ChooserLLM:
		return planning.PromptVersion
	}
	return planning.HeuristicVersion
}

// Expectation names.
const (
	ExpectNoViolations    = "no_hard_violations"
	ExpectPromptDates     = "prompt_dates"
	ExpectKeptConfirmed   = "kept_confirmed"
	ExpectNoPlate         = "no_plate"
	ExpectUnchangedBefore = "unchanged_before"
	ExpectLeftovers       = "leftovers"
	ExpectNoNewCook       = "no_new_cook"
	ExpectMinPlates       = "min_plates"
	ExpectMinRepeats      = "min_repeats"
	ExpectExplorePlaced   = "explore_placed"
	ExpectFrozenSpare     = "frozen_spare"
	ExpectBatchMeals      = "batch_meals"
	ExpectMaxDishMeals    = "max_dish_meals"
	// ExpectAlternatives: every draft lunch or dinner main from today on
	// gets at least one alternative with a different dish.
	ExpectAlternatives = "alternatives"
	// ExpectUnchangedOutside: no plate dated outside the regenerated day
	// changed; ExpectDayBatchKept: a later meal of a batch cooked on that
	// day still eats it.
	ExpectUnchangedOutside = "unchanged_outside"
	ExpectDayBatchKept     = "day_batch_kept"
)

// Run runs every scenario cfg.Runs times, each on a fresh database, and
// returns one record per run. An error means the eval itself broke (a
// scenario that does not seed); a failing generation is a record.
func Run(ctx context.Context, cfg Config, scenarios []Scenario) ([]Record, error) {
	switch cfg.Chooser {
	case airun.ChooserHeuristic, airun.ChooserLLM:
	default:
		return nil, fmt.Errorf("unknown chooser %q", cfg.Chooser)
	}
	if cfg.Runs <= 0 {
		cfg.Runs = DefaultRuns
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	lib, err := LoadLibrary()
	if err != nil {
		return nil, err
	}
	d, err := newDBs(cfg.KeepDB)
	if err != nil {
		return nil, err
	}
	defer func() { _ = d.close() }()
	type job struct {
		sc Scenario
		n  int
	}
	var jobs []job
	for _, sc := range scenarios {
		for n := 1; n <= cfg.Runs; n++ {
			jobs = append(jobs, job{sc, n})
		}
	}
	out := make([]Record, len(jobs))
	parallel := max(cfg.Parallel, 1)
	if cfg.Live != nil {
		parallel = 1 // a live run costs money and meets rate limits: one at a time
	}
	// The first failure cancels the jobs that have not started. Shared state is
	// read-only (the library) or locked (dbs); cfg.Now and cfg.Logger are
	// called from several goroutines and must be safe for that.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
	)
	sem := make(chan struct{}, parallel)
	for i, j := range jobs {
		sem <- struct{}{}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			rec, err := runOnce(ctx, cfg, d, lib, j.sc, j.n)
			if err != nil {
				errOnce.Do(func() {
					firstErr = fmt.Errorf("%s run %d: %w", j.sc.Name, j.n, err)
					cancel()
				})
				return
			}
			out[i] = rec
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err // cancelled before every job started: no partial records
	}
	return out, nil
}

func runOnce(ctx context.Context, cfg Config, d *dbs, lib Library, sc Scenario, n int) (Record, error) {
	conn, err := d.open(fmt.Sprintf("%s-%d", sc.Name, n))
	if err != nil {
		return Record{}, err
	}
	defer func() {
		// Fold the WAL into the file so a kept database is self-contained.
		_, _ = conn.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		_ = conn.Close()
	}()
	e := newEnv(conn, cfg)
	if err := e.seed(ctx, sc, lib); err != nil {
		return Record{}, fmt.Errorf("seed: %w", err)
	}
	rec := Record{
		GitSHA: cfg.GitSHA, PromptVersion: cfg.promptVersion(), Model: cfg.model(), Chooser: string(cfg.Chooser),
		Scenario: sc.Name, Run: n, Violations: []planning.Issue{}, Expectations: []Expectation{},
	}
	measured := -1
	for i, st := range sc.Steps {
		if st.startsRun() {
			measured = i
		}
	}
	var before rows
	for i, st := range sc.Steps {
		if i != measured {
			// Setup steps plan with the heuristic: the scenario's state is
			// the same for every chooser.
			if _, err := e.step(ctx, sc, st, airun.ChooserHeuristic); err != nil {
				return Record{}, fmt.Errorf("step %d (%s): %w", i+1, st.Action, err)
			}
			continue
		}
		if before, err = e.rows(ctx); err != nil {
			return Record{}, err
		}
		e.takeRequests()
		t0 := cfg.Now()
		runID, err := e.step(ctx, sc, st, cfg.Chooser)
		rec.LatencyMS = cfg.Now().Sub(t0).Milliseconds()
		if err != nil {
			rec.Status = string(airun.StatusError)
			rec.ErrorKey, _ = domain.MessageKey(err, "plan")
			rec.Expectations = append(rec.Expectations, Expectation{Name: ExpectNoViolations, Detail: err.Error()})
			return rec, nil
		}
		allowed := slices.Clone(sc.Expect.AllowViolations)
		if sc.Expect.AllowMissingPlate {
			allowed = append(allowed, planning.CodeMissingPlate)
		}
		if err := e.measure(ctx, runID, &rec, allowed); err != nil {
			return Record{}, err
		}
		// A run with nothing to choose sends no request, and has no prompt
		// to check.
		if reqs := e.takeRequests(); len(reqs) > 0 && cfg.Chooser == airun.ChooserLLM {
			rec.Expectations = append(rec.Expectations, promptDates(reqs, stepToday(sc, st), e))
		}
	}
	after, err := e.rows(ctx)
	if err != nil {
		return Record{}, err
	}
	rec.Expectations = append(rec.Expectations, e.expect(sc, sc.Steps[measured], before, after, rec)...)
	if sc.Expect.Alternatives {
		ex, err := e.alternatives(ctx, stepToday(sc, sc.Steps[measured]))
		if err != nil {
			return Record{}, err
		}
		rec.Expectations = append(rec.Expectations, ex)
	}
	return rec, nil
}

func stepToday(sc Scenario, st Step) time.Time {
	if st.Today != nil {
		return st.Today.Time
	}
	return sc.Today.Time
}

// step runs one scenario step and returns the run it started (0 for none).
func (e *env) step(ctx context.Context, sc Scenario, st Step, chooser airun.Chooser) (int64, error) {
	today := stepToday(sc, st)
	e.today = today
	req := planning.Request{Start: e.window.Start, Today: today, Chooser: chooser, Instruction: st.Instruction, Light: st.Light}
	switch st.Action {
	case ActionGenerate:
		return e.svc.Generate(ctx, req)
	case ActionRegenerate:
		if st.Date == nil {
			return 0, errors.New("regenerate_day needs a date")
		}
		req.Scope = planning.Scope{Kind: planning.ScopeDay, Date: st.Date.Time}
		return e.svc.Regenerate(ctx, req)
	case ActionAccept:
		// The user pins every meal of the window (there is no accept any
		// more, plan redesign D1): the pin is the confirmed state.
		rows, _, err := e.plates.DraftClosure(ctx, e.window.Start, e.window.End)
		if err != nil || rows.Empty() {
			return 0, err
		}
		_, err = e.plates.Confirm(ctx, rows)
		return 0, err
	case ActionReplan:
		if st.From == nil || st.To == nil {
			return 0, errors.New("replan needs from and to")
		}
		q := planning.ReplanQuery{From: st.From.Time, To: st.To.Time, Today: today}
		for _, c := range st.None {
			k, err := e.cell(c)
			if err != nil {
				return 0, err
			}
			q.NoneCells = append(q.NoneCells, k)
		}
		res, err := e.svc.Replan(ctx, planning.ReplanRequest{
			ReplanQuery: q, UnlockConfirmed: st.UnlockConfirmed, Spare: planning.SpareMode(st.Spare),
			Regenerate: st.Regenerate, Chooser: chooser, Instruction: st.Instruction,
		})
		if err != nil {
			return 0, err
		}
		if st.Regenerate && res.RunID == nil {
			return 0, errors.New("replan started no run")
		}
		if res.RunID == nil {
			return 0, nil
		}
		return *res.RunID, nil
	}
	return 0, fmt.Errorf("unknown action %q", st.Action)
}

// measure fills a record from the measured run: how it ended, its score,
// violations, plates, tokens and cost.
func (e *env) measure(ctx context.Context, runID int64, rec *Record, allowed []string) error {
	end, ok := e.runs.ends[runID]
	if !ok {
		return fmt.Errorf("run %d did not finish", runID)
	}
	rec.Status, rec.ErrorKey, rec.RepairAttempts = string(end.Status), end.ErrorKey, end.RepairAttempts
	if end.ScoreJSON != "" {
		rec.Score = &planning.Score{}
		if err := json.Unmarshal([]byte(end.ScoreJSON), rec.Score); err != nil {
			return fmt.Errorf("run %d score: %w", runID, err)
		}
	}
	if end.ViolationsJSON != "" {
		if err := json.Unmarshal([]byte(end.ViolationsJSON), &rec.Violations); err != nil {
			return fmt.Errorf("run %d violations: %w", runID, err)
		}
	}
	counts, err := e.runRepo.PlanRunCounts(ctx, runID)
	if err != nil {
		return err
	}
	rec.Plates = counts.Plates
	row, err := e.runRepo.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	rec.Tokens = Tokens{Input: row.Tokens.Input, Output: row.Tokens.Output, CacheRead: row.Tokens.CacheRead, CacheWrite: row.Tokens.CacheWrite, WebSearchRequests: row.Tokens.WebSearchRequests}
	// A run without LLM calls has no model to price: its cost stays
	// unknown, as for an unpriced model, not 0.
	if row.Tokens != (airun.Tokens{}) {
		rec.CostUSD = airun.Cost(row.Model, row.Provider, row.Tokens, nil)
	}
	ok = end.Status == airun.StatusOK && len(rec.Violations) == 0
	if len(allowed) > 0 && !ok && end.Status == airun.StatusPartial {
		ok = !slices.ContainsFunc(rec.Violations, func(is planning.Issue) bool { return !slices.Contains(allowed, is.Code) })
	}
	e.notes = end.Notes
	if e.after, err = e.afterEvaluation(ctx, runID); err != nil {
		return err
	}
	detail := ""
	if !ok {
		detail = fmt.Sprintf("status %s %s, %d violations", end.Status, end.ErrorKey, len(rec.Violations))
	}
	rec.Expectations = append(rec.Expectations, Expectation{Name: ExpectNoViolations, OK: ok, Detail: strings.TrimSpace(detail)})
	return nil
}

// takeRequests returns the scripted client's requests since the last call;
// none in live mode.
func (e *env) takeRequests() []llm.Request {
	if e.scripted == nil {
		return nil
	}
	return e.scripted.takeRequests()
}

// promptDates checks the "nil dates" regression on the recorded requests:
// every system prompt names today and each date of the window with its
// weekday.
func promptDates(reqs []llm.Request, today time.Time, e *env) Expectation {
	x := Expectation{Name: ExpectPromptDates}
	if len(reqs) == 0 {
		x.Detail = "no LLM request recorded"
		return x
	}
	want := []string{weekdayDate(today)}
	for _, d := range e.window.Days() {
		want = append(want, weekdayDate(d))
	}
	for i, r := range reqs {
		for _, w := range want {
			if !strings.Contains(r.System, w) {
				x.Detail = fmt.Sprintf("request %d: the prompt lacks %q", i+1, w)
				return x
			}
		}
	}
	x.OK = true
	return x
}

func weekdayDate(d time.Time) string { return d.Weekday().String() + " " + d.Format(time.DateOnly) }

// rows is the persisted plan around the window, for the expectations.
type rows struct {
	plates   map[int64]plateRow
	sessions map[int64]sessionRow
}

type plateRow struct {
	Date       string
	SlotID     int64
	Eaters     float64
	State      plate.State
	Components []componentRow
}

type componentRow struct {
	FoodID    int64
	Portions  *float64
	SessionID *int64
	Position  plate.Position
}

type sessionRow struct {
	FoodID         int64
	CookDate       string
	CookSlotID     int64
	Portions       float64
	FrozenPortions float64
	State          plate.State
}

// rowsLookback reaches the scenario's history before the window.
const rowsLookback = 42

func (e *env) rows(ctx context.Context) (rows, error) {
	from, to := e.window.Start.AddDate(0, 0, -rowsLookback), e.window.End.AddDate(0, 0, 7)
	ps, err := e.plateRow.ListByDateRange(ctx, from, to)
	if err != nil {
		return rows{}, err
	}
	ss, _, err := e.sessions.ListInRange(ctx, from, to)
	if err != nil {
		return rows{}, err
	}
	r := rows{plates: map[int64]plateRow{}, sessions: map[int64]sessionRow{}}
	for _, p := range ps {
		pr := plateRow{Date: p.DateString(), SlotID: p.SlotID, Eaters: p.Eaters, State: p.State}
		for _, c := range p.Components {
			pr.Components = append(pr.Components, componentRow{FoodID: c.FoodID, Portions: c.Portions, SessionID: c.CookSessionID, Position: c.Position})
		}
		r.plates[p.ID] = pr
	}
	for _, s := range ss {
		r.sessions[s.ID] = sessionRow{
			FoodID: s.FoodID, CookDate: s.CookDate.Format(time.DateOnly), CookSlotID: s.CookSlotID,
			Portions: s.Portions, FrozenPortions: s.FrozenPortions, State: s.State,
		}
	}
	return r, nil
}

// expect checks a scenario's own expectations.
func (e *env) expect(sc Scenario, st Step, before, after rows, rec Record) []Expectation {
	var out []Expectation
	x := sc.Expect
	if x.KeptConfirmed {
		var removable []string
		for _, c := range st.None {
			id, _ := e.slot(c.Slot)
			removable = append(removable, cellKey(c.Date.Format(time.DateOnly), id))
		}
		out = append(out, compare(ExpectKeptConfirmed, before, after, func(p plateRow) bool {
			return p.State == plate.StateConfirmed && !slices.Contains(removable, cellKey(p.Date, p.SlotID))
		}, nil))
	}
	if x.UnchangedBefore != nil {
		d := x.UnchangedBefore.Format(time.DateOnly)
		out = append(out, compare(ExpectUnchangedBefore, before, after,
			func(p plateRow) bool { return p.Date < d },
			func(s sessionRow) bool { return s.CookDate < d }))
	}
	if x.UnchangedOutside != nil {
		d := x.UnchangedOutside.Format(time.DateOnly)
		out = append(out, compare(ExpectUnchangedOutside, before, after, func(p plateRow) bool { return p.Date != d }, nil),
			dayBatchKept(d, before, after))
	}
	if len(x.NoPlate) > 0 {
		ex := Expectation{Name: ExpectNoPlate, OK: true}
		for _, c := range x.NoPlate {
			id, _ := e.slot(c.Slot)
			for _, p := range after.plates {
				if p.Date == c.Date.Format(time.DateOnly) && p.SlotID == id {
					ex.OK, ex.Detail = false, fmt.Sprintf("%s %s holds a plate", p.Date, c.Slot)
				}
			}
		}
		out = append(out, ex)
	}
	if len(x.Leftovers) > 0 {
		ex := Expectation{Name: ExpectLeftovers, OK: true}
		for _, c := range x.Leftovers {
			id, _ := e.slot(c.Slot)
			date := c.Date.Format(time.DateOnly)
			found := false
			for _, p := range after.plates {
				if p.Date != date || p.SlotID != id {
					continue
				}
				for _, comp := range p.Components {
					if comp.SessionID == nil {
						continue
					}
					_, old := before.sessions[*comp.SessionID]
					found = found || old
				}
			}
			if !found {
				ex.OK, ex.Detail = false, fmt.Sprintf("%s %s eats no earlier batch", date, c.Slot)
			}
		}
		out = append(out, ex)
	}
	if len(x.NoNewCook) > 0 {
		ex := Expectation{Name: ExpectNoNewCook, OK: true}
		for _, d := range x.NoNewCook {
			for id, s := range after.sessions {
				if _, old := before.sessions[id]; !old && s.CookDate == d.Format(time.DateOnly) {
					ex.OK, ex.Detail = false, fmt.Sprintf("a batch is cooked on %s", s.CookDate)
				}
			}
		}
		out = append(out, ex)
	}
	if x.MinRepeats > 0 {
		repeats := 0
		if rec.Score != nil {
			repeats = rec.Score.Variety.Repeats
		}
		ex := Expectation{Name: ExpectMinRepeats, OK: repeats >= x.MinRepeats}
		if !ex.OK {
			ex.Detail = fmt.Sprintf("%d repeats, want ≥ %d", repeats, x.MinRepeats)
		}
		out = append(out, ex)
	}
	if x.ExplorePlaced > 0 {
		placed := 0
		if rec.Score != nil {
			placed = rec.Score.Variety.Explore.Placed
		}
		ex := Expectation{Name: ExpectExplorePlaced, OK: placed == x.ExplorePlaced}
		if !ex.OK {
			ex.Detail = fmt.Sprintf("%d explore recipes placed, want %d", placed, x.ExplorePlaced)
		}
		out = append(out, ex)
	}
	if x.FrozenSpare {
		out = append(out, frozenSpare(st, before, after))
	}
	if x.BatchMeals > 0 {
		out = append(out, e.batchMeals(x.BatchMeals, before, after))
	}
	if x.Evaluation != nil {
		out = append(out, e.evaluationExpect(*x.Evaluation))
	}
	if x.MinPlates > 0 {
		ex := Expectation{Name: ExpectMinPlates, OK: rec.Plates >= x.MinPlates}
		if !ex.OK {
			ex.Detail = fmt.Sprintf("%d plates, want ≥ %d", rec.Plates, x.MinPlates)
		}
		out = append(out, ex)
	}
	// Every scenario: S8, no dish is the main of more lunches and dinners
	// in the window than the setting allows (3 by default).
	return append(out, e.maxDishMeals(sc, after))
}

// maxDishMeals checks that no food is the main of more lunch or dinner
// plates in the window than plan.max_dish_meals_per_week.
func (e *env) maxDishMeals(sc Scenario, after rows) Expectation {
	limit := planning.DefaultMaxDishMeals
	if v, err := strconv.Atoi(sc.Settings[settings.KeyPlanMaxDishMealsPerWeek]); err == nil {
		limit = v
	}
	meals := map[int64]int{}
	for _, p := range after.plates {
		d, _ := time.Parse(time.DateOnly, p.Date)
		if !e.window.Contains(d) || !e.mealSlot(p.SlotID) {
			continue
		}
		for _, c := range p.Components {
			if c.Position == plate.PositionMain {
				meals[c.FoodID]++
			}
		}
	}
	ex := Expectation{Name: ExpectMaxDishMeals, OK: true}
	for id, n := range meals {
		if n > limit {
			ex.OK, ex.Detail = false, fmt.Sprintf("food %d is the main of %d meals, want ≤ %d", id, n, limit)
		}
	}
	return ex
}

// dayBatchKept checks that every plate after day d that ate a batch cooking
// on d before the step eats the same batch after it. It applies only when
// such a batch existed before the step (the chooser made it); otherwise it
// passes with Detail "not applicable" so the report shows it did not run.
func dayBatchKept(d string, before, after rows) Expectation {
	ex := Expectation{Name: ExpectDayBatchKept, OK: true}
	found := false
	for _, id := range slices.Sorted(maps.Keys(before.plates)) {
		p := before.plates[id]
		if p.Date <= d {
			continue
		}
		for _, c := range p.Components {
			if c.SessionID == nil || before.sessions[*c.SessionID].CookDate != d {
				continue
			}
			found = true
			q, ok := after.plates[id]
			if !ok || !slices.ContainsFunc(q.Components, func(qc componentRow) bool {
				return qc.FoodID == c.FoodID && qc.SessionID != nil && *qc.SessionID == *c.SessionID
			}) {
				ex.OK, ex.Detail = false, fmt.Sprintf("plate %d (%s) lost the batch cooked on %s", id, p.Date, d)
				return ex
			}
		}
	}
	if !found {
		// Not a failure: what the chooser planned before the step decides
		// whether the day cooked for a later meal. The report says so.
		ex.Detail = fmt.Sprintf("not applicable: no later meal ate a batch cooked on %s before the step", d)
	}
	return ex
}

// mealSlot reports whether id is the lunch or dinner slot.
func (e *env) mealSlot(id int64) bool {
	for _, name := range []string{"lunch", "dinner"} {
		if s, err := e.slot(name); err == nil && s == id {
			return true
		}
	}
	return false
}

// batchMeals checks that one cook session the step created feeds at least
// want plates.
func (e *env) batchMeals(want int, before, after rows) Expectation {
	fed := map[int64]int{}
	for _, p := range after.plates {
		for _, c := range p.Components {
			if c.SessionID == nil {
				continue
			}
			if _, old := before.sessions[*c.SessionID]; !old {
				fed[*c.SessionID]++
			}
		}
	}
	most := 0
	for _, n := range fed {
		most = max(most, n)
	}
	ex := Expectation{Name: ExpectBatchMeals, OK: most >= want}
	if !ex.OK {
		ex.Detail = fmt.Sprintf("the widest new batch feeds %d meals, want ≥ %d", most, want)
	}
	return ex
}

// frozenSpare checks that a batch cooking on or after the
// re-plan's From froze more portions than it had before.
func frozenSpare(st Step, before, after rows) Expectation {
	x := Expectation{Name: ExpectFrozenSpare}
	if st.From == nil {
		x.Detail = "the step has no from"
		return x
	}
	from := st.From.Format(time.DateOnly)
	for id, s := range before.sessions {
		a, ok := after.sessions[id]
		if ok && a.CookDate >= from && a.FrozenPortions > s.FrozenPortions {
			x.OK = true
			return x
		}
	}
	x.Detail = "no batch from " + from + " on froze spare portions"
	return x
}

func cellKey(date string, slotID int64) string { return fmt.Sprintf("%s/%d", date, slotID) }

// compare checks that the plates (and sessions) keep selects in before are
// unchanged in after; a nil selector compares none.
func compare(name string, before, after rows, plates func(plateRow) bool, sessions func(sessionRow) bool) Expectation {
	x := Expectation{Name: name, OK: true}
	ids := make([]int64, 0, len(before.plates))
	for id := range before.plates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		p := before.plates[id]
		if plates == nil || !plates(p) {
			continue
		}
		if q, ok := after.plates[id]; !ok || !reflect.DeepEqual(p, q) {
			x.OK, x.Detail = false, fmt.Sprintf("plate %d (%s) changed", id, p.Date)
			return x
		}
	}
	if sessions == nil {
		return x
	}
	ids = ids[:0]
	for id := range before.sessions {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		s := before.sessions[id]
		if !sessions(s) {
			continue
		}
		if q, ok := after.sessions[id]; !ok || q != s {
			x.OK, x.Detail = false, fmt.Sprintf("session %d (%s) changed", id, s.CookDate)
			return x
		}
	}
	return x
}

// alternatives asks planning.Alternatives for the main of every draft lunch
// or dinner plate from today on; each must offer a different dish that breaks
// no rule. Only the cooking meal of a batch another plate eats from may have
// none, when it lists dishes with the rule they would break (the user may
// take one); the detail counts those plates.
func (e *env) alternatives(ctx context.Context, today time.Time) (Expectation, error) {
	ex := Expectation{Name: ExpectAlternatives, OK: true}
	st, err := e.builder.Build(ctx, e.window, today, e.window.Start, e.window.End)
	if err != nil {
		return ex, err
	}
	asked, blockedOnly := 0, 0
	for _, p := range st.Plates {
		if p.Confirmed || p.Date.Before(today) || !e.mealSlot(p.SlotID) ||
			!slices.ContainsFunc(p.Components, func(c planning.Component) bool { return c.Position == plate.PositionMain }) {
			continue
		}
		asked++
		res, err := e.svc.Alternatives(ctx, e.window.Start, today, planning.AltRequest{PlateID: p.ID, What: planning.AltMain, Blocked: true})
		if err != nil {
			return ex, err
		}
		if len(res.Alternatives) > 0 {
			continue
		}
		if len(res.Blocked) == 0 || !cooksForOthers(st, p) {
			ex.OK = false
			ex.Detail = fmt.Sprintf("%s slot %d: nothing fits %+v", p.Date.Format(time.DateOnly), p.SlotID, *res.EmptyReason)
			return ex, nil
		}
		blockedOnly++
	}
	ex.Detail = fmt.Sprintf("%d plates, %d cook a shared batch and have only dishes that break a rule", asked, blockedOnly)
	return ex, nil
}

// cooksForOthers reports whether p's main is the cooking meal of a batch
// another plate eats from: replacing it moves that cook to the other meal's
// day (R1), which may leave no dish without a broken rule.
func cooksForOthers(st planning.State, p planning.Plate) bool {
	for _, c := range p.Components {
		if c.Position != plate.PositionMain || c.SessionID <= 0 {
			continue
		}
		cooks := slices.ContainsFunc(st.Sessions, func(s planning.Session) bool {
			return s.ID == c.SessionID && s.CookDate.Equal(p.Date) && s.CookSlotID == p.SlotID
		})
		return cooks && slices.ContainsFunc(st.Plates, func(o planning.Plate) bool {
			return o.ID != p.ID && slices.ContainsFunc(o.Components, func(oc planning.Component) bool { return oc.SessionID == c.SessionID })
		})
	}
	return false
}
