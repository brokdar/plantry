package planview

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// checkInput is what the plan read model already loaded for its window.
type checkInput struct {
	w        window.Window
	today    time.Time
	env      env
	cells    []availability.Cell
	plates   []plate.Plate
	sessions []plate.SessionView
	// foods holds the sessions' foods by id.
	foods   map[int64]*food.Food
	profile *profile.Profile
	// resolved is the nutrition of the plates' foods, as days() resolved it.
	resolved map[int64]food.Detailed
}

// ledger is what one planning.Evaluate of the persisted window gives the
// board: the hard issues it shows (planning.BoardIssues), the soft hints (with
// planning.OpenDayIssues), the
// weekly ledger (nil under planning.MinWeekDays complete days) and the days'
// evaluations (light mark, adjusted target).
type ledger struct {
	issues []planning.Issue
	soft   []planning.Issue
	week   *planning.WeekEval
	days   map[string]planning.DayEval
	// light are the stored light requests of the window.
	light []planning.LightIntent
	// ev and pol are what the verdict is read from (planning.Verdicts).
	ev  planning.Evaluation
	pol planning.Policy
}

// evaluate checks the window as persisted with one planning.Evaluate over
// all its cells.
func (s *Service) evaluate(ctx context.Context, in checkInput) (ledger, error) {
	st, err := s.checkState(ctx, in)
	if err != nil {
		return ledger{}, err
	}
	ev := planning.Evaluate(st, planning.WindowTarget(st))
	l := ledger{
		issues: planning.FilterBoardIssues(st, ev.Issues),
		soft:   append(planning.BoardSoftIssues(st, ev.Issues), planning.OpenDayIssues(st, ev)...),
		days:   make(map[string]planning.DayEval, len(ev.Days)),
		light:  st.Light,
		ev:     ev,
		pol:    planning.PolicyOf(st.Profile),
	}
	if ev.Week != nil && ev.Week.Days >= planning.MinWeekDays {
		l.week = ev.Week
	}
	for _, d := range ev.Days {
		l.days[d.Date] = d
	}
	return l, nil
}

// checkState builds the planning state of the window from the loaded rows
// with the row mappers the context builder uses. The foods the rows name
// load in one lookup. While the window holds drafts H8 also needs the
// recipes it could have picked instead: only the uneaten ones load (one
// query), and their diet classes only when the diet type can rule one out.
func (s *Service) checkState(ctx context.Context, in checkInput) (planning.State, error) {
	set, err := planning.ReadSettings(ctx, s.d.Settings)
	if err != nil {
		return planning.State{}, err
	}
	st := planning.State{
		Window: in.w, Today: in.today, SlotOrder: in.env.order,
		Cells:    make([]planning.Cell, len(in.cells)),
		Plates:   make([]planning.Plate, len(in.plates)),
		Sessions: make([]planning.Session, len(in.sessions)),
		Settings: set,
		Profile:  planning.StateProfile(in.profile),
	}
	st.SlotNames = make(map[int64]string, len(in.env.active))
	st.SlotKind, st.NoBatch, st.SameDish = in.env.kinds, in.env.noBatch, in.env.sameDish
	var bands []slot.Band
	st.SlotBand = make(map[int64]slot.Band, len(in.env.active))
	for _, sl := range in.env.active {
		st.SlotNames[sl.ID] = sl.NameKey
		b := sl.Effective()
		bands = append(bands, b)
		st.SlotBand[sl.ID] = b
	}
	st.SlotShare = slot.Shares(bands)
	if st.Light, err = s.d.Light.List(ctx, in.w.Start, in.w.End); err != nil {
		return planning.State{}, fmt.Errorf("read light requests: %w", err)
	}
	for i, c := range in.cells {
		st.Cells[i] = planning.StateCell(c)
	}

	foods := make(map[int64]*food.Food, len(in.foods))
	for id, f := range in.foods {
		foods[id] = f
	}
	var missing []int64
	need := func(id int64) {
		if _, ok := foods[id]; !ok {
			foods[id] = nil
			missing = append(missing, id)
		}
	}
	drafts := false
	for i, p := range in.plates {
		drafts = drafts || p.State == plate.StateDraft
		for _, pc := range p.Components {
			need(pc.FoodID)
		}
		st.Plates[i] = planning.StatePlate(p)
	}
	if len(st.SameDish) > 0 {
		// A run may reach over the window's ends (S8, planning.State.Around).
		around, err := s.d.Plates.ListByDateRange(ctx, in.w.Start.AddDate(0, 0, -slot.MaxSameDishDays), in.w.End.AddDate(0, 0, slot.MaxSameDishDays))
		if err != nil {
			return planning.State{}, fmt.Errorf("list plates: %w", err)
		}
		for _, p := range around {
			if st.SameDish[p.SlotID] == 0 || in.w.Contains(p.Date) {
				continue
			}
			for _, pc := range p.Components {
				need(pc.FoodID)
			}
			st.Around = append(st.Around, planning.StatePlate(p))
		}
	}
	for i, v := range in.sessions {
		drafts = drafts || v.State == plate.StateDraft
		st.Sessions[i] = planning.StateSession(v.CookSession)
	}
	if len(missing) > 0 {
		found, err := s.d.Foods.LookupByIDs(ctx, missing)
		if err != nil {
			return planning.State{}, fmt.Errorf("lookup plan foods: %w", err)
		}
		for _, id := range missing {
			foods[id] = found[id]
		}
	}

	ids := make([]int64, 0, len(foods))
	loaded := make([]*food.Food, 0, len(foods))
	var composed []int64
	for id, f := range foods {
		if f == nil {
			continue
		}
		ids = append(ids, id)
		loaded = append(loaded, f)
		if f.Kind == food.KindComposed {
			composed = append(composed, id)
		}
	}
	var hist map[int64]food.History
	if len(composed) > 0 {
		if hist, err = s.d.Foods.History(ctx, composed, eatenUntil(in.w, in.today)); err != nil {
			return planning.State{}, fmt.Errorf("food history: %w", err)
		}
	}
	if err := s.d.Diets.DeriveDiet(ctx, loaded...); err != nil {
		return planning.State{}, fmt.Errorf("diet classes: %w", err)
	}
	var never map[int64]bool
	if s.d.Never != nil {
		if never, err = s.d.Never(ctx); err != nil {
			return planning.State{}, fmt.Errorf("never items: %w", err)
		}
	}
	st.Foods = make(map[int64]planning.FoodFacts, len(ids))
	for _, id := range ids {
		ff := planning.BaseFacts(foods[id])
		d, ok := in.resolved[id]
		if ok {
			ff = planning.WithNutrition(ff, d)
		}
		ff = planning.WithHousehold(ff, d, never, st.Profile)
		ff.LastEaten = hist[id].LastEaten
		st.Foods[id] = ff
	}
	var rules []foodrule.Rule
	if s.d.FoodRules != nil {
		if rules, err = s.d.FoodRules(ctx); err != nil {
			return planning.State{}, fmt.Errorf("food rules: %w", err)
		}
	}
	if drafts && set.VarietyWeeks > 0 {
		if err := s.addUneatenRecipes(ctx, &st, never, planning.VarietyNeedsFacts(rules)); err != nil {
			return planning.State{}, err
		}
	}
	return st.WithStandingRules(rules), nil
}

// eatenUntil is the last day whose meals count as eaten for the variety rule: a
// dish planned for a week before the window counts, as it does for the run that
// plans the window.
func eatenUntil(w window.Window, today time.Time) time.Time {
	if last := w.Start.AddDate(0, 0, -1); last.After(today) {
		return last
	}
	return today
}

// addUneatenRecipes adds the recipes H8 counts as unrepeated that the rows
// do not name. Only that count reads them: they carry kind, role, whether
// they are made without heat and, when the count reads it
// (planning.VarietyNeedsDiet), the diet class; no history (none was
// eaten since the variety bound, up to eatenUntil). With all they carry the facts
// the plan's own foods have, for the food rules (planning.VarietyNeedsFacts).
func (s *Service) addUneatenRecipes(ctx context.Context, st *planning.State, never map[int64]bool, all bool) error {
	since := planning.VarietySince(st.Window.Start, st.Settings.VarietyWeeks)
	rows, err := s.d.Recipes.UneatenRecipes(ctx, since, eatenUntil(st.Window, st.Today))
	if err != nil {
		return fmt.Errorf("list uneaten recipes: %w", err)
	}
	var ids []int64
	for _, r := range rows {
		if _, known := st.Foods[r.ID]; known {
			continue
		}
		ff := planning.FoodFacts{ID: r.ID, Kind: food.KindComposed, NoHeat: r.NoHeat, ReferencePortions: 1}
		if r.Role != nil {
			ff.Role = *r.Role
		}
		st.Foods[r.ID] = ff
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 || (!all && !planning.VarietyNeedsDiet(st.Profile)) {
		return nil
	}
	found, err := s.d.Foods.LookupByIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("lookup uneaten recipes: %w", err)
	}
	loaded := slices.Collect(maps.Values(found))
	if err := s.d.Diets.DeriveDiet(ctx, loaded...); err != nil {
		return fmt.Errorf("diet classes: %w", err)
	}
	var resolved map[int64]food.Detailed
	if all {
		if resolved, err = s.d.Nutrition.PerPortionDetailedMany(ctx, ids); err != nil {
			return fmt.Errorf("nutrition of uneaten recipes: %w", err)
		}
	}
	for _, f := range loaded {
		ff := st.Foods[f.ID]
		ff.DietClass, ff.DietAtLeast = f.DietClass, f.DietAtLeast
		if d, ok := resolved[f.ID]; ok {
			ff = planning.WithHousehold(planning.WithNutrition(planning.BaseFacts(f), d), d, never, st.Profile)
		}
		st.Foods[f.ID] = ff
	}
	return nil
}
