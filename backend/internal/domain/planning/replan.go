package planning

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/setup"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// Mid-week re-plan (spec §3.5, UX §5.10): the plates in No-plate cells from
// From on go, the batches they ate from shrink or freeze their spare, and an
// optional empty_cells run fills the rest of the window.

// SpareMode is what a re-plan does with an uncooked batch's spare portions.
type SpareMode string

// Spare modes: freeze them (when freezing is on and the recipe marked freezable),
// or keep the batch to what is still eaten.
const (
	SpareFreeze SpareMode = "freeze"
	SpareKeep   SpareMode = "keep"
)

// ReplanQuery names a re-plan's range [From, To] (inside one window, From ≥
// Today) and the cells it marks No plate on top of those that already are.
type ReplanQuery struct {
	From, To  time.Time
	Today     time.Time
	NoneCells []plate.CellKey
}

// ReplanRequest is a re-plan: confirmed plates go only with
// UnlockConfirmed; Regenerate starts an empty_cells run over [From, To]
// with Chooser (empty: the LLM when a provider resolves, else the
// heuristic, as for Regenerate; D11).
type ReplanRequest struct {
	ReplanQuery
	UnlockConfirmed bool
	Spare           SpareMode
	Regenerate      bool
	Chooser         airun.Chooser
	Instruction     string
}

// AffectedPlate is a confirmed plate a re-plan removes. FoodName is its
// first component's.
type AffectedPlate struct {
	PlateID  int64
	Date     time.Time
	SlotID   int64
	FoodName string
}

// Spare is a batch that would cook more than is still eaten: Portions spare.
// Mutable: the batch is not cooked and cooks on or after From, so the
// re-plan may shrink it. Freezable: freezing is on and the recipe marked
// freezable (unknown is not offered); a cooked or earlier batch may gain
// frozen portions too, but never loses portions. Unassigned: the portions a
// freezing re-plan leaves cooked but eaten by no plate (not freezable and
// not shrinkable); a keeping re-plan leaves every portion of an immutable
// batch unassigned.
type Spare struct {
	SessionID  int64
	FoodName   string
	Portions   float64
	Freezable  bool
	Mutable    bool
	Unassigned float64
}

// DroppedPlate is a plate outside the No-plate cells that loses a component
// because the re-plan drops the batch it eats from (FoodName is the batch's).
type DroppedPlate struct {
	SessionID int64
	FoodName  string
	PlateID   int64
	Date      time.Time
	SlotID    int64
	Confirmed bool
}

// MovedBatch is an uncooked batch whose cook plate goes: it cooks at its
// earliest remaining plate instead.
type MovedBatch struct {
	SessionID int64
	FoodName  string
	Cook      plate.CellKey
}

// ReplanPreview is what a re-plan would change: the No-plate cells that hold
// plates, every confirmed plate that goes or loses a component, the batches
// left with spare, the plates that lose a dropped batch and the batches
// whose cook moves.
type ReplanPreview struct {
	NoneCells         []plate.CellKey
	ConfirmedAffected []AffectedPlate
	Spare             []Spare
	Dropped           []DroppedPlate
	Moved             []MovedBatch
}

// ReplanResult is a re-plan's outcome: the snapshot that restores the
// removed plates and the run it started (nil without Regenerate).
// RegenerateError is the message key of why a requested run did not start
// after the removal committed; empty otherwise.
type ReplanResult struct {
	Removed plate.PlanSnapshot
	// Undo takes the re-plan back (POST /api/plan/revert): the removed
	// plates, the settled batches and the No-plate cells. A run it started
	// has its own Undo, to revert first.
	Undo            plate.Undo
	Unassigned      float64
	RunID           *int64
	RegenerateError string
}

// ConfirmedAffectedError is ErrConfirmedAffected with the confirmed plates
// the re-plan would remove.
type ConfirmedAffectedError struct {
	Plates []AffectedPlate
}

func (e *ConfirmedAffectedError) Error() string {
	return fmt.Sprintf("%s: %d plates", domain.ErrConfirmedAffected, len(e.Plates))
}

func (e *ConfirmedAffectedError) Unwrap() error { return domain.ErrConfirmedAffected }

// replanScan is a re-plan worked out against the current plan. The preview
// and the re-plan both read it, so they always agree.
type replanScan struct {
	preview ReplanPreview
	plates  []int64
	// spare holds every batch with spare (and every cooked or earlier batch
	// that loses all its links), keyed by session.
	spare map[int64]spareBatch
	// drop are the batches removed with every plate component eating them;
	// move the batches cooking at another cell.
	drop []int64
	move map[int64]plate.CellKey
	// write are the requested cells not already No plate.
	write []plate.CellKey
}

// removal is what RemovePlates does for the scan.
func (sc *replanScan) removal(mode SpareMode) plate.Removal {
	return plate.Removal{PlateIDs: sc.plates, Drop: sc.drop, Keep: sc.keep(mode), Move: sc.move}
}

// spareBatch is a batch losing links: its row, what stays eaten and whether
// the re-plan may change it (not cooked, cooking on or after From).
type spareBatch struct {
	sess      plate.CookSession
	after     float64
	freezable bool
	mutable   bool
}

// PreviewReplan lists what Replan would change.
func (s *Service) PreviewReplan(ctx context.Context, q ReplanQuery) (*ReplanPreview, error) {
	ctx = plate.WithToday(ctx, q.Today) // the removal's re-anchor uses the same today
	var sc *replanScan
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		sc, err = s.scanReplan(ctx, q)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &sc.preview, nil
}

// Replan removes the plates in the No-plate cells of [From, To] and settles
// their batches in one unit of work, then, with Regenerate, starts an
// empty_cells run over [From, To]. Confirmed plates need UnlockConfirmed,
// else it fails with a *ConfirmedAffectedError. Days before From are never
// touched, nor are cooked batches' portions.
func (s *Service) Replan(ctx context.Context, req ReplanRequest) (*ReplanResult, error) {
	ctx = plate.WithToday(ctx, req.Today) // the removal's re-anchor uses the same today
	switch req.Spare {
	case SpareFreeze, SpareKeep:
	default:
		return nil, fmt.Errorf("%w: spare %q", domain.ErrInvalidInput, req.Spare)
	}
	if req.Regenerate {
		if err := checkInstruction(req.Instruction); err != nil {
			return nil, err
		}
		if err := s.startable(ctx, req.Chooser); err != nil {
			return nil, err
		}
	}
	sd, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanShoppingDay)
	if err != nil {
		return nil, err
	}
	// No generation may write the window while its plates go.
	w := window.Containing(dateOnly(req.From), sd)
	if err := s.d.Progress.reserve(w.Start); err != nil {
		return nil, err
	}
	// The reservation is released here unless the run takes it over, also
	// when something below panics.
	handedOver := false
	defer func() {
		if !handedOver {
			s.d.Progress.release(w.Start)
		}
	}()
	res := &ReplanResult{}
	cells := []plate.CellUndo{}
	res.Undo, err = s.d.Plates.Recorded(ctx, func(ctx context.Context) error {
		sc, err := s.scanReplan(ctx, req.ReplanQuery)
		if err != nil {
			return err
		}
		if len(sc.preview.ConfirmedAffected) > 0 && !req.UnlockConfirmed {
			return &ConfirmedAffectedError{Plates: sc.preview.ConfirmedAffected}
		}
		res.Removed, err = s.d.Plates.RemovePlates(plate.WithoutTaste(ctx), sc.removal(req.Spare)) // a re-plan is no taste
		if err != nil {
			return err
		}
		res.Unassigned = sc.unassigned(req.Spare)
		for _, c := range sc.write {
			before, err := s.d.Overrides.Override(ctx, c.Date, c.SlotID)
			if err != nil {
				return err
			}
			if _, _, err := s.d.Overrides.SetOverride(ctx, availability.OverrideInput{Date: c.Date, SlotID: c.SlotID, Mode: availability.ModeNone}); err != nil {
				return err
			}
			after, err := s.d.Overrides.Override(ctx, c.Date, c.SlotID)
			if err != nil {
				return err
			}
			cells = append(cells, plate.CellUndo{
				Date: c.Date.Format(time.DateOnly), SlotID: c.SlotID,
				Before: cellOverride(before), After: cellOverride(after),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	res.Undo.Cells = cells
	if !req.Regenerate {
		return res, nil
	}
	// The run starts on the reservation the re-plan holds (regenerate frees
	// it when no run starts), so no other generation slips in between. The
	// removal is committed either way, so a run that fails to start leaves
	// run_id nil and says why in RegenerateError.
	handedOver = true
	id, err := s.regenerate(ctx, Request{
		Start: w.Start, Today: req.Today, Chooser: req.Chooser, Instruction: req.Instruction,
		Scope: Scope{Kind: ScopeEmptyCells, From: req.From, To: req.To},
	}, true)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "plan.replan regenerate did not start", "window", w.Start.Format(time.DateOnly), "error", err)
		res.RegenerateError, _ = domain.MessageKey(err, "plan")
		return res, nil
	}
	res.RunID = &id
	return res, nil
}

// startable checks up front what would stop Regenerate from starting, so a
// re-plan does not commit and then fail to fill the week.
func (s *Service) startable(ctx context.Context, chooser airun.Chooser) error {
	n, err := s.d.FoodRows.CountComposedFoods(ctx)
	if err != nil {
		return fmt.Errorf("count recipes: %w", err)
	}
	if n < setup.RecipeTarget {
		return fmt.Errorf("%w: %d recipes", domain.ErrNotEnoughRecipes, n)
	}
	_, _, err = s.chooser(ctx, chooser)
	return err
}

// keep is what RemovePlates sets each spare batch to. In freeze mode a
// freezable batch freezes its spare, up to its size. Otherwise an uncooked
// batch cooking from From on shrinks to what is still eaten, and a cooked or
// earlier one keeps its portions. A batch that loses all its links is not
// here, so D11 removes it.
func (sc *replanScan) keep(mode SpareMode) map[int64]plate.SessionPortions {
	out := make(map[int64]plate.SessionPortions, len(sc.spare))
	for id, b := range sc.spare {
		p := plate.SessionPortions{Portions: b.sess.Portions, FrozenPortions: b.sess.FrozenPortions}
		if mode == SpareFreeze && b.freezable {
			p.FrozenPortions = min(p.Portions, p.FrozenPortions+b.sess.Portions-b.after)
		} else if b.mutable {
			p.Portions = b.after
			p.FrozenPortions = min(p.FrozenPortions, b.after)
		}
		out[id] = p
	}
	return out
}

// unassigned totals the portions the re-plan leaves cooked but eaten by no
// plate: the spare of a batch that cannot shrink or freeze, plus what a
// freeze cannot take because it would exceed the batch size.
func (sc *replanScan) unassigned(mode SpareMode) float64 {
	var n float64
	for _, b := range sc.spare {
		n += unassignedOf(b, mode)
	}
	return n
}

func unassignedOf(b spareBatch, mode SpareMode) float64 {
	spare := b.sess.Portions - b.after
	if mode == SpareFreeze && b.freezable {
		return max(0, b.sess.FrozenPortions+spare-b.sess.Portions)
	}
	if b.mutable {
		return 0 // it shrinks to what is eaten
	}
	return spare
}

func (s *Service) scanReplan(ctx context.Context, q ReplanQuery) (*replanScan, error) {
	from, to, today := dateOnly(q.From), dateOnly(q.To), dateOnly(q.Today)
	if from.Before(today) {
		return nil, fmt.Errorf("%w: from %s", domain.ErrReplanPast, from.Format(time.DateOnly))
	}
	sd, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanShoppingDay)
	if err != nil {
		return nil, err
	}
	sc := &replanScan{spare: map[int64]spareBatch{}, move: map[int64]plate.CellKey{}}
	if to.Before(from) || !window.Containing(from, sd).Contains(to) {
		return nil, fmt.Errorf("%w: from and to must lie in one window, from first", domain.ErrInvalidInput)
	}
	cells, err := s.d.Cells.Resolve(ctx, from, to)
	if err != nil {
		return nil, err
	}
	asked := map[cellID]bool{}
	for _, c := range q.NoneCells {
		asked[idOf(plate.CellKey{Date: dateOnly(c.Date), SlotID: c.SlotID})] = true
	}
	plates, err := s.d.PlateRows.ListByDateRange(ctx, from, to)
	if err != nil {
		return nil, err
	}
	occupied := map[cellID]plate.Plate{}
	for _, p := range plates {
		occupied[idOf(p.Cell())] = p
	}
	sc.preview = ReplanPreview{
		NoneCells: []plate.CellKey{}, ConfirmedAffected: []AffectedPlate{}, Spare: []Spare{},
		Dropped: []DroppedPlate{}, Moved: []MovedBatch{},
	}
	var removed []plate.Plate
	for _, c := range cells {
		k := plate.CellKey{Date: c.Date, SlotID: c.SlotID}
		if asked[idOf(k)] {
			delete(asked, idOf(k))
			if c.Mode != availability.ModeNone {
				sc.write = append(sc.write, k)
			}
		} else if c.Mode != availability.ModeNone {
			continue
		}
		p, ok := occupied[idOf(k)]
		if !ok {
			continue
		}
		sc.preview.NoneCells = append(sc.preview.NoneCells, k)
		sc.plates = append(sc.plates, p.ID)
		removed = append(removed, p)
		if p.State == plate.StateConfirmed {
			a := AffectedPlate{PlateID: p.ID, Date: p.Date, SlotID: p.SlotID}
			if len(p.Components) > 0 {
				a.FoodName = p.Components[0].FoodName
			}
			sc.preview.ConfirmedAffected = append(sc.preview.ConfirmedAffected, a)
		}
	}
	if len(asked) > 0 {
		return nil, fmt.Errorf("%w: a No-plate cell is outside [from, to] or its slot inactive", domain.ErrInvalidInput)
	}
	return sc, s.scanBatches(ctx, sc, removed, from, to, window.Containing(from, sd))
}

// scanBatches settles the batches the removed plates ate from. An uncooked
// batch that loses its cook plate but keeps plates moves its cook to the
// earliest of them only when they all lie in [from, to], none eats from the
// freezer and that day has a free cooking occasion
// (plan.max_cook_occasions_per_day, D21 H2) and is no further cooking day of a
// week that has all it may (plan.max_cook_days_per_week); otherwise the batch is dropped
// with every component eating it, in or outside the range. The batches that
// keep links and would cook more than those links eat have spare.
func (s *Service) scanBatches(ctx context.Context, sc *replanScan, removed []plate.Plate, from, to time.Time, week window.Window) error {
	gone := map[int64]float64{}
	links := map[int64]int{}
	var order []int64
	for _, p := range removed {
		for _, c := range p.Components {
			if c.CookSessionID == nil || c.Portions == nil {
				continue
			}
			id := *c.CookSessionID
			if _, seen := links[id]; !seen {
				order = append(order, id)
			}
			gone[id] += *c.Portions * p.Eaters
			links[id]++
		}
	}
	if len(order) == 0 {
		return nil
	}
	set, err := plate.ReadBatchSettings(ctx, s.d.Settings)
	if err != nil {
		return err
	}
	gonePlate := make(map[int64]bool, len(removed))
	goneCell := make(map[cellID]bool, len(removed))
	for _, p := range removed {
		gonePlate[p.ID] = true
		goneCell[idOf(p.Cell())] = true
	}
	var views, orphans []*plate.SessionView
	leaving := map[int64]bool{} // batches that stop cooking where they cook
	for _, id := range order {
		v, err := s.d.Plates.Session(ctx, id)
		if err != nil {
			return err
		}
		if len(v.Links) == links[id] && mutable(v, from) {
			leaving[id] = true
			continue // nothing left to eat it: D11 removes it
		}
		if goneCell[idOf(v.CookCell())] && !slices.ContainsFunc(v.Links, func(l plate.Link) bool {
			return !gonePlate[l.PlateID] && l.Cell.Equal(v.CookCell())
		}) {
			leaving[id] = true
			orphans = append(orphans, v)
			continue
		}
		views = append(views, v)
	}
	if len(orphans) > 0 {
		occ, cold, err := s.cookOccasions(ctx, week, leaving, orphans)
		if err != nil {
			return err
		}
		for _, v := range orphans {
			if err := s.settleOrphan(ctx, sc, v, gonePlate, from, to, occ, cold[v.FoodID]); err != nil {
				return err
			}
			if _, moved := sc.move[v.ID]; moved {
				views = append(views, v)
			}
		}
	}
	foodIDs := make([]int64, 0, len(views))
	for _, v := range views {
		foodIDs = append(foodIDs, v.FoodID)
	}
	foods, err := s.d.FoodRows.LookupByIDs(ctx, foodIDs)
	if err != nil {
		return err
	}
	for _, v := range views {
		after := v.Consumed - gone[v.ID]
		spare := v.Portions - after
		if spare < 1e-6 {
			continue
		}
		f := foods[v.FoodID]
		// A cooked or earlier batch may still gain frozen portions, while the
		// freezer keep days from its cook date have not run out.
		mut := mutable(v, from)
		freezable := set.FreezingEnabled && (f != nil && f.Freezable != nil && *f.Freezable) &&
			!from.After(v.CookDate.AddDate(0, 0, set.FreezerKeepDays))
		sc.spare[v.ID] = spareBatch{
			sess: v.CookSession, after: after, freezable: freezable,
			mutable: mut,
		}
		sb := sc.spare[v.ID]
		sc.preview.Spare = append(sc.preview.Spare, Spare{
			SessionID: v.ID, FoodName: v.FoodName, Portions: spare, Freezable: freezable, Mutable: mut,
			Unassigned: unassignedOf(sb, SpareFreeze),
		})
	}
	return nil
}

// occasions are the cooking occasions per date: the distinct non-routine
// cook cells (H2).
type occasions map[string]map[cellID]bool

func (o occasions) add(c plate.CellKey) {
	d := c.Date.Format(time.DateOnly)
	if o[d] == nil {
		o[d] = map[cellID]bool{}
	}
	o[d][idOf(c)] = true
}

// free reports whether a batch can cook at c without exceeding max
// occasions that day (c already is one, or the day has room) and maxDays
// cooking days (the day cooks already, or the week has room for one more).
func (o occasions) free(c plate.CellKey, max, maxDays int) bool {
	day := o[c.Date.Format(time.DateOnly)]
	if len(day) == 0 && len(o) >= maxDays {
		return false
	}
	return day[idOf(c)] || max <= 0 || len(day) < max
}

// cookOccasions counts the occasions of the week the batches keep: every
// session cooking there except those that stop cooking where they cook and
// those of a recipe made without heat (NoHeat). cold holds the food ids of
// such recipes among the sessions and the orphans.
func (s *Service) cookOccasions(ctx context.Context, w window.Window, leaving map[int64]bool, orphans []*plate.SessionView) (occ occasions, cold map[int64]bool, err error) {
	cells, err := s.d.Cells.Resolve(ctx, w.Start, w.End)
	if err != nil {
		return nil, nil, err
	}
	sessions, _, err := s.d.Sessions.ListInRange(ctx, w.Start, w.End)
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	for _, cs := range sessions {
		ids = append(ids, cs.FoodID)
	}
	for _, v := range orphans {
		ids = append(ids, v.FoodID)
	}
	slices.Sort(ids)
	foods, err := s.d.FoodRows.LookupByIDs(ctx, slices.Compact(ids))
	if err != nil {
		return nil, nil, err
	}
	cold = map[int64]bool{}
	for id, f := range foods {
		cold[id] = NoHeat(f)
	}
	routine := map[cellID]bool{}
	for _, c := range cells {
		if c.Mode == availability.ModeRoutine {
			routine[idOf(plate.CellKey{Date: c.Date, SlotID: c.SlotID})] = true
		}
	}
	occ = occasions{}
	for _, cs := range sessions {
		c := cs.CookCell()
		if leaving[cs.ID] || !w.Contains(c.Date) || routine[idOf(c)] || cold[cs.FoodID] {
			continue
		}
		occ.add(c)
	}
	return occ, cold, nil
}

// settleOrphan moves or drops an uncooked batch that loses its cook plate
// (see scanBatches) and records it in the preview. It moves only to a day the
// household cooks on (H2 no_cooking_day) with a free cooking occasion, in a
// week with a cooking day left (too_many_cook_days). cold:
// the batch is made without heat, so it needs neither where it moves.
func (s *Service) settleOrphan(ctx context.Context, sc *replanScan, v *plate.SessionView, gonePlate map[int64]bool, from, to time.Time, occ occasions, cold bool) error {
	var rest []plate.Link
	for _, l := range v.Links {
		if !gonePlate[l.PlateID] {
			rest = append(rest, l)
		}
	}
	first := rest[0].Cell // links are in cell order (D12)
	movable := !slices.ContainsFunc(rest, func(l plate.Link) bool {
		return l.Kind == plate.KindFrozen || l.Cell.Date.Before(from) || l.Cell.Date.After(to)
	})
	maxCook, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanMaxCookOccasionsPerDay)
	if err != nil {
		return err
	}
	maxCookDays, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanMaxCookDaysPerWeek)
	if err != nil {
		return err
	}
	prof, err := s.d.Builder.d.Profile.Get(ctx)
	if err != nil {
		return fmt.Errorf("read profile: %w", err)
	}
	cooks := profile.CookDaysOf(prof.Kitchen.CookDays).Cooks(first.Date.Weekday())
	if movable && (cold || (cooks && occ.free(first, maxCook, maxCookDays))) {
		if !cold {
			occ.add(first)
		}
		sc.move[v.ID] = first
		sc.preview.Moved = append(sc.preview.Moved, MovedBatch{SessionID: v.ID, FoodName: v.FoodName, Cook: first})
		return nil
	}
	sc.drop = append(sc.drop, v.ID)
	for _, l := range rest {
		p, err := s.d.Plates.Get(ctx, l.PlateID)
		if err != nil {
			return err
		}
		confirmed := p.State == plate.StateConfirmed
		sc.preview.Dropped = append(sc.preview.Dropped, DroppedPlate{
			SessionID: v.ID, FoodName: v.FoodName, PlateID: p.ID, Date: p.Date, SlotID: p.SlotID, Confirmed: confirmed,
		})
		if confirmed && !slices.ContainsFunc(sc.preview.ConfirmedAffected, func(a AffectedPlate) bool { return a.PlateID == p.ID }) {
			sc.preview.ConfirmedAffected = append(sc.preview.ConfirmedAffected, AffectedPlate{PlateID: p.ID, Date: p.Date, SlotID: p.SlotID, FoodName: v.FoodName})
		}
	}
	return nil
}

// mutable reports whether a re-plan from from may change a batch: cooking on
// or after from.
func mutable(v *plate.SessionView, from time.Time) bool {
	return !v.CookDate.Before(from)
}

// cellOverride is a stored override as an undo token carries it.
func cellOverride(o *availability.Override) *plate.CellOverride {
	if o == nil {
		return nil
	}
	return &plate.CellOverride{Mode: string(o.Mode), PresetID: o.PresetID, Note: o.Note}
}
