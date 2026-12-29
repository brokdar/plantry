package planview

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// Plan is the GET /api/plan read model: one window with everything the board
// renders.
type Plan struct {
	Window      window.Window
	Today       time.Time
	IsCurrent   bool
	ShoppingDay int
	// Slots are the active slots in sort order.
	Slots []slot.TimeSlot
	// Cells are every date × active slot, date-major in slot order.
	Cells []Cell
	// Sessions cook in the window or are linked to a plate in it, in cook
	// cell order.
	Sessions []plate.SessionView
	// Days are the window's 7 days, per eater.
	Days []Day
	// Targets is nil when the profile has no kcal target.
	Targets *Targets
	Stats   Stats
	// Issues are the checker's H1, H2, H5 and H8 findings over the window
	// (D21); H3/H4 show as session warnings instead.
	Issues []planning.Issue
	// Soft are the soft hints the board shows (S2 to S7, planning.BoardSoftIssues).
	Soft []planning.Issue
	// Accepted are the breaks the user accepted in the window: an issue of
	// Issues or Soft it Covers is shown as accepted and needs no attention.
	Accepted planning.Accepted
	// Week is the weekly ledger, nil without a kcal target or under
	// planning.MinWeekDays complete days.
	Week *planning.WeekEval
	// Verdict says whether the week fits the targets, read from the same
	// evaluation as Issues and Soft (planning.Verdicts); nil without a kcal
	// target. Each day's own verdict is Day.Verdict.
	Verdict *planning.WeekVerdict
	// Note is what the planner noted when it planned the week, nil for none.
	Note *planning.WeekNote
	// RunningRunID is the generation running for the window, nil when none.
	RunningRunID *int64
	// PrepAhead is the prep-ahead mark of a session's recipe by session id
	// (only the sessions whose recipe needs one).
	PrepAhead map[int64]*PrepAhead
}

// Cell is a cell's resolved availability and its plate, if any.
type Cell struct {
	availability.Cell
	Plate *plate.Plate
	// Macros are the plate's macros per eater (the board's tile line, plan
	// redesign D7); zero without a plate.
	Macros nutrition.Macros
}

// Day is one day's nutrition for one eater. Complete is false when a food
// eaten that day lacks core macros; Missing names those foods.
type Day struct {
	Date     time.Time
	Macros   nutrition.Macros
	Complete bool
	Missing  []string
	// TargetKcal is the day's kcal target per eater after a light request,
	// nil without a target or a planned meal; Light is "day" or "meal" for a
	// day asked for light, LightSlot the lunch or dinner of a light meal.
	TargetKcal *float64
	Light      string
	LightSlot  string
	LightLevel string
	// Verdict is whether the day fits its targets; nil for a day the checker
	// does not judge (a meal still open, nutrition data missing, no target).
	Verdict *planning.Verdict
}

// Targets are the profile's daily targets in kcal and grams.
type Targets struct {
	Kcal     float64
	ProteinG float64
	FatG     float64
	CarbsG   float64
}

// Stats summarise the window.
type Stats struct {
	Plates int
	// CookDays is the number of distinct cook dates of sessions cooking in
	// the window, as H2 counts cooking: no routine, no recipe made without
	// heat.
	CookDays int
	// Warnings is the number of session warnings plus the board's issues.
	Warnings int
}

// Plan returns the window starting at start, or the anchored window when
// start is nil. A start that is not a shopping day is ErrInvalidPlanStart.
func (s *Service) Plan(ctx context.Context, start *time.Time, today time.Time) (*Plan, error) {
	var p *Plan
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.plan(ctx, start, today)
		return err
	})
	return p, err
}

func (s *Service) plan(ctx context.Context, start *time.Time, today time.Time) (*Plan, error) {
	e, err := s.loadEnv(ctx)
	if err != nil {
		return nil, err
	}
	today = dateOnly(today)
	var w window.Window
	if start != nil {
		if !window.IsStart(*start, e.shoppingDay) {
			return nil, fmt.Errorf("%w: %s", domain.ErrInvalidPlanStart, start.Format(time.DateOnly))
		}
		w = window.Containing(*start, e.shoppingDay)
	} else {
		anchor, err := s.d.Settings.Get(ctx, settings.KeyPlanAnchor)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", settings.KeyPlanAnchor, err)
		}
		w = window.Anchored(today, anchor.Raw, e.shoppingDay)
	}

	in, days, led, err := s.checked(ctx, e, w, today)
	if err != nil {
		return nil, err
	}
	plates, avail, sessions, resolved, prof := in.plates, in.cells, in.sessions, in.resolved, in.profile
	issues := led.issues
	markLight(days, led)

	byCell := platesByCell(plates)
	cells := make([]Cell, len(avail))
	for i, c := range avail {
		cells[i] = Cell{Cell: c, Plate: byCell[cellID(c.Date, c.SlotID)]}
		if p := cells[i].Plate; p != nil {
			for _, pc := range p.Components {
				cells[i].Macros = addScaled(cells[i].Macros, resolved[pc.FoodID].Macros, pc.Multiplier())
			}
		}
	}
	stats := Stats{Plates: len(plates)}
	cookDays := map[string]bool{}
	for _, v := range sessions {
		if w.Contains(v.CookDate) && !v.Routine && !v.NoHeat {
			cookDays[v.CookDate.Format(time.DateOnly)] = true
		}
		stats.Warnings += len(v.Warnings)
	}
	stats.CookDays = len(cookDays)
	stats.Warnings += len(issues) // the board's issues count as warnings too

	p := &Plan{
		Window: w, Today: today, IsCurrent: w.Contains(today), ShoppingDay: e.shoppingDay,
		Slots: e.active, Cells: cells, Sessions: sessions, Days: days, Targets: targets(prof), Stats: stats,
		Issues: issues, Soft: led.soft, Week: led.week,
	}
	if s.d.Accepted != nil {
		if p.Accepted, err = s.d.Accepted.List(ctx, w.Start); err != nil {
			return nil, err
		}
	}
	if p.Targets != nil {
		week, byDay := planning.Verdicts(led.ev, led.pol, p.Accepted)
		p.Verdict = &week
		for i := range p.Days {
			if v, ok := byDay[p.Days[i].Date.Format(time.DateOnly)]; ok {
				p.Days[i].Verdict = &v
			}
		}
	}
	if s.d.Notes != nil {
		if p.Note, err = s.d.Notes.WeekNote(ctx, w); err != nil {
			return nil, err
		}
	}
	if s.d.Progress != nil {
		if id, ok := s.d.Progress.Running(w.Start); ok {
			p.RunningRunID = &id
		}
	}
	if p.PrepAhead, err = s.prepAhead(ctx, sessions); err != nil {
		return nil, err
	}
	return p, nil
}

// checked loads the window's rows and evaluates them: what the board and the
// check of a hand edit (WindowIssues) both read.
func (s *Service) checked(ctx context.Context, e env, w window.Window, today time.Time) (checkInput, []Day, ledger, error) {
	plates, err := s.d.Plates.ListByDateRange(ctx, w.Start, w.End)
	if err != nil {
		return checkInput{}, nil, ledger{}, fmt.Errorf("list plates: %w", err)
	}
	avail, err := s.d.Availability.Resolve(ctx, w.Start, w.End)
	if err != nil {
		return checkInput{}, nil, ledger{}, fmt.Errorf("resolve availability: %w", err)
	}
	sessions, foods, err := s.sessionViews(ctx, w.Start, w.End, e)
	if err != nil {
		return checkInput{}, nil, ledger{}, err
	}
	markRoutine(sessions, avail)
	for i := range sessions {
		if f := foods[sessions[i].FoodID]; f != nil {
			sessions[i].NoHeat = planning.NoHeat(f)
		}
	}
	days, resolved, err := s.days(ctx, w.Days(), plates)
	if err != nil {
		return checkInput{}, nil, ledger{}, err
	}
	prof, err := s.d.Profile.Get(ctx)
	if err != nil {
		return checkInput{}, nil, ledger{}, fmt.Errorf("get profile: %w", err)
	}
	in := checkInput{w: w, today: today, env: e, cells: avail, plates: plates, sessions: sessions, foods: foods, profile: prof, resolved: resolved}
	led, err := s.evaluate(ctx, in)
	return in, days, led, err
}

// WindowIssues returns the issues the board shows, hard then soft, for each
// plan window that holds one of dates, by window start: the check a hand
// edit runs before and after its write. It reads in one transaction and
// joins the caller's unit of work, so a dry run sees its own changes.
func (s *Service) WindowIssues(ctx context.Context, dates []time.Time, today time.Time) (map[time.Time][]planning.Issue, error) {
	out := map[time.Time][]planning.Issue{}
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		e, err := s.loadEnv(ctx)
		if err != nil {
			return err
		}
		for _, d := range dates {
			w := window.Containing(dateOnly(d), e.shoppingDay)
			if _, done := out[w.Start]; done {
				continue
			}
			_, _, led, err := s.checked(ctx, e, w, dateOnly(today))
			if err != nil {
				return err
			}
			out[w.Start] = slices.Concat(led.issues, led.soft)
		}
		return nil
	})
	return out, err
}

// PlateDays counts the plates on each of dates (by date, DateOnly): what a
// hand edit's check compares to tell a day that lost a meal from one being
// filled. It joins the caller's unit of work like WindowIssues.
func (s *Service) PlateDays(ctx context.Context, dates []time.Time) (map[string]int, error) {
	out := map[string]int{}
	if len(dates) == 0 {
		return out, nil
	}
	from, to := slices.MinFunc(dates, time.Time.Compare), slices.MaxFunc(dates, time.Time.Compare)
	counts, err := s.d.Plates.CountByDate(ctx, dateOnly(from), dateOnly(to))
	if err != nil {
		return nil, fmt.Errorf("count plates: %w", err)
	}
	for _, d := range dates {
		key := dateOnly(d).Format(time.DateOnly)
		out[key] = counts[key]
	}
	return out, nil
}

// prepAhead marks the sessions whose recipe needs a step before the cook day
// (PrepAheadFood), by session id; nil without any.
func (s *Service) prepAhead(ctx context.Context, sessions []plate.SessionView) (map[int64]*PrepAhead, error) {
	if s.d.Steps == nil || len(sessions) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(sessions))
	for _, v := range sessions {
		ids = append(ids, v.FoodID)
	}
	recipes, err := s.d.Steps(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("prep-ahead recipes: %w", err)
	}
	var out map[int64]*PrepAhead
	for _, v := range sessions {
		f, ok := recipes[v.FoodID]
		if !ok {
			continue
		}
		if pa := PrepAheadFood(f); pa != nil {
			if out == nil {
				out = map[int64]*PrepAhead{}
			}
			out[v.ID] = pa
		}
	}
	return out, nil
}

// markRoutine sets Routine on every session whose cook cell is a routine cell
// of cells.
func markRoutine(sessions []plate.SessionView, cells []availability.Cell) {
	routine := map[cellKey]bool{}
	for _, c := range cells {
		if c.Mode == availability.ModeRoutine {
			routine[cellID(c.Date, c.SlotID)] = true
		}
	}
	for i := range sessions {
		sessions[i].Routine = routine[cellID(sessions[i].CookDate, sessions[i].CookSlotID)]
	}
}

// env is what both read models need from settings and slots.
type env struct {
	shoppingDay int
	batch       plate.BatchSettings
	order       plate.SlotOrder
	kinds       map[int64]slot.Kind // every slot, inactive ones too
	noBatch     map[int64]bool      // planning.State.NoBatch
	sameDish    map[int64]int       // planning.State.SameDish
	active      []slot.TimeSlot
}

func (s *Service) loadEnv(ctx context.Context) (env, error) {
	var e env
	var err error
	if e.shoppingDay, err = plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanShoppingDay); err != nil {
		return e, err
	}
	if e.batch, err = plate.ReadBatchSettings(ctx, s.d.Settings); err != nil {
		return e, err
	}
	all, err := s.d.Slots.List(ctx, false)
	if err != nil {
		return e, fmt.Errorf("list slots: %w", err)
	}
	e.order = make(plate.SlotOrder, len(all))
	e.kinds = make(map[int64]slot.Kind, len(all))
	e.noBatch, e.sameDish = planning.NoBatchSlots(all), planning.SameDishSlots(all)
	e.active = []slot.TimeSlot{}
	for _, sl := range all {
		e.order[sl.ID] = sl.SortOrder
		e.kinds[sl.ID] = sl.Kind
		if sl.Active {
			e.active = append(e.active, sl)
		}
	}
	return e, nil
}

// sessionViews loads the sessions touching [from, to] as views in cook cell
// order, plus their foods by id.
func (s *Service) sessionViews(ctx context.Context, from, to time.Time, e env) ([]plate.SessionView, map[int64]*food.Food, error) {
	sessions, links, err := s.d.Sessions.ListInRange(ctx, from, to)
	if err != nil {
		return nil, nil, fmt.Errorf("list sessions: %w", err)
	}
	ids := make([]int64, 0, len(sessions))
	for _, cs := range sessions {
		ids = append(ids, cs.FoodID)
	}
	foods := map[int64]*food.Food{}
	if len(ids) > 0 {
		if foods, err = s.d.Foods.LookupByIDs(ctx, ids); err != nil {
			return nil, nil, fmt.Errorf("lookup session foods: %w", err)
		}
	}
	out := make([]plate.SessionView, 0, len(sessions))
	for _, cs := range sessions {
		f, ok := foods[cs.FoodID]
		if !ok {
			return nil, nil, fmt.Errorf("%w: food %d of session %d", domain.ErrNotFound, cs.FoodID, cs.ID)
		}
		v := plate.BuildView(cs, f.Name, f.Freezable, e.batch.KeepDays(f.KeepDays), links[cs.ID], e.batch, e.order)
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b plate.SessionView) int {
		if c := plate.Compare(a.CookCell(), b.CookCell(), e.order); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, foods, nil
}

// days sums per-eater macros for each date: per-portion macros × portions for
// composed components, per-100 g macros × grams / 100 for leaves. The foods
// resolve in one batch.
func (s *Service) days(ctx context.Context, dates []time.Time, plates []plate.Plate) ([]Day, map[int64]food.Detailed, error) {
	var ids []int64
	for _, p := range plates {
		for _, pc := range p.Components {
			if !slices.Contains(ids, pc.FoodID) {
				ids = append(ids, pc.FoodID)
			}
		}
	}
	resolved := map[int64]food.Detailed{}
	if len(ids) > 0 {
		var err error
		if resolved, err = s.d.Nutrition.PerPortionDetailedMany(ctx, ids); err != nil {
			return nil, nil, fmt.Errorf("resolve plate foods: %w", err)
		}
	}
	byDate := map[string]*Day{}
	missing := map[string]map[string]bool{}
	out := make([]Day, len(dates))
	for i, d := range dates {
		out[i] = Day{Date: d, Complete: true, Missing: []string{}}
		key := d.Format(time.DateOnly)
		byDate[key] = &out[i]
		missing[key] = map[string]bool{}
	}
	for _, p := range plates {
		day, ok := byDate[p.DateString()]
		if !ok {
			continue
		}
		for _, pc := range p.Components {
			det := resolved[pc.FoodID]
			day.Macros = addScaled(day.Macros, det.Macros, pc.Multiplier())
			for _, m := range det.Missing {
				missing[p.DateString()][m.Name] = true
			}
		}
	}
	for i := range out {
		names := missing[out[i].Date.Format(time.DateOnly)]
		for n := range names {
			out[i].Missing = append(out[i].Missing, n)
		}
		slices.SortFunc(out[i].Missing, func(a, b string) int {
			if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		out[i].Complete = len(names) == 0
	}
	return out, resolved, nil
}

// markLight sets each day's adjusted target and light mark from the
// evaluation, and the slot (lunch, dinner) of a light meal from the stored
// intents.
func markLight(days []Day, led ledger) {
	for i := range days {
		date := days[i].Date.Format(time.DateOnly)
		de, ok := led.days[date]
		if !ok {
			continue
		}
		days[i].TargetKcal, days[i].Light, days[i].LightLevel = de.TargetKcal, de.Light, de.LightLevel
		if de.Light != planning.LightScopeMeal {
			continue
		}
		for _, l := range led.light {
			if l.Date == date && l.Scope == planning.LightScopeMeal {
				days[i].LightSlot = l.Slot
			}
		}
	}
}

func addScaled(a, m nutrition.Macros, k float64) nutrition.Macros {
	return nutrition.Macros{
		Kcal:    a.Kcal + m.Kcal*k,
		Protein: a.Protein + m.Protein*k,
		Fat:     a.Fat + m.Fat*k,
		Carbs:   a.Carbs + m.Carbs*k,
		Fiber:   a.Fiber + m.Fiber*k,
		Sodium:  a.Sodium + m.Sodium*k,
	}
}

// Energy per gram of each macro, for turning target percentages into grams.
const (
	kcalPerGramProtein = 4
	kcalPerGramFat     = 9
	kcalPerGramCarbs   = 4
)

// targets returns the profile's targets, nil without a kcal target. A missing
// percentage gives 0 g; protein follows the policy when a weight is known.
func targets(p *profile.Profile) *Targets {
	if p.KcalTarget == nil {
		return nil
	}
	kcal := *p.KcalTarget
	grams := func(pct *float64, perGram float64) float64 {
		if pct == nil {
			return 0
		}
		return kcal * *pct / 100 / perGram
	}
	// The protein target is the nutrition policy's (g per kg of body weight) when a
	// weight is known, so the board, the planner and the chat show one number.
	protein := grams(p.ProteinPct, kcalPerGramProtein)
	if g := planning.PolicyOf(planning.StateProfile(p)).ProteinTargetG(1); g > 0 {
		protein = g
	}
	return &Targets{
		Kcal:     kcal,
		ProteinG: protein,
		FatG:     grams(p.FatPct, kcalPerGramFat),
		CarbsG:   grams(p.CarbsPct, kcalPerGramCarbs),
	}
}

type cellKey struct {
	date   string
	slotID int64
}

func cellID(d time.Time, slotID int64) cellKey {
	return cellKey{d.Format(time.DateOnly), slotID}
}

func platesByCell(plates []plate.Plate) map[cellKey]*plate.Plate {
	out := make(map[cellKey]*plate.Plate, len(plates))
	for i := range plates {
		out[cellID(plates[i].Date, plates[i].SlotID)] = &plates[i]
	}
	return out
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
