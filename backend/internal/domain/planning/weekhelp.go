package planning

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

const (
	// maxWeekWays is the most ways HelpWeek returns, one per day.
	maxWeekWays = 3
	// maxWeekTries is the most candidates of one kind tried for a day, the best
	// ranked first: each costs an evaluation or two of the whole week.
	maxWeekTries = 25
)

// Kinds of a WeekWay, in the order they are preferred, and codes of a
// WeekCause.
const (
	WeekWayPortion = "portion"
	WeekWayAdd     = "add"
	WeekWayMain    = "swap_main"
	WeekWaySide    = "swap_side"

	CauseLibraryProtein = "library_protein"
	CauseMealsEmpty     = "meals_empty"
)

// WeekHelp is what helps a week that does not fit: changes that were tried on
// a copy of the plan, and facts about its causes. Codes, ids and numbers; the
// sentences are the screen's.
type WeekHelp struct {
	Ways   []WeekWay   `json:"ways"`
	Causes []WeekCause `json:"causes"`
}

// WeekWay is one change that brings its day into range and opens nothing.
type WeekWay struct {
	PlateID int64  `json:"plate_id"`
	Date    string `json:"date"`
	SlotID  int64  `json:"slot_id"`
	Kind    string `json:"kind"`
	// FoodID is the food whose portion changes, or the one put on the plate;
	// Replaces the one it takes the place of.
	FoodID   int64  `json:"food_id"`
	Food     string `json:"food"`
	Replaces int64  `json:"replaces,omitempty"`
	// From (0: the food is new on the plate) and To are its amount per eater,
	// in Unit: "portion" or "g".
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to"`
	Unit string  `json:"unit"`
	// DayBefore and DayAfter are the day's figures per eater, WeekStateAfter
	// the state of the week's verdict (WeekVerdict.State) after the change.
	DayBefore      DayFigures `json:"day_before"`
	DayAfter       DayFigures `json:"day_after"`
	WeekStateAfter string     `json:"week_state_after"`
	// CheckLabel are the ingredients of a food new on the plate that may hold
	// an allergen the household lists: only the label tells.
	CheckLabel []LabelCheck `json:"check_label,omitempty"`
	Ops        []OptionOp   `json:"ops"`
}

// DayFigures are a day's energy and protein per eater.
type DayFigures struct {
	Kcal     float64 `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
}

// LabelCheck is an ingredient whose label tells whether it holds Allergens.
type LabelCheck struct {
	Name      string   `json:"name"`
	Allergens []string `json:"allergens"`
}

// WeekCause is a fact that goes with a week that does not fit, never the proof
// of why it does not.
type WeekCause struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

// weekHelper searches the ways of one week.
type weekHelper struct {
	s    State
	t    Target
	acc  Accepted
	pol  Policy
	base Evaluation
	x    *index
}

// weekCand is a change to try: the plate it is on and the plan it leaves.
type weekCand struct {
	way  WeekWay
	pi   int
	next State
	// kcal is the size of a portion step, alt the rank of another food.
	kcal float64
	alt  Alternative
}

// dayRoom is what a change must add to its day at least and may at most, so
// that the day fits.
type dayRoom struct {
	minKcal, maxKcal, minProtein float64
}

// HelpWeek returns what helps the week of s: for up to maxWeekWays days that
// are off, from today on and the worst first, one change of a meal that is not
// pinned, and the causes known. Pure: nothing writes.
func HelpWeek(s State, t Target, acc Accepted) WeekHelp {
	s.PairAddOns = true
	h := weekHelper{s: s, t: t, acc: acc, pol: PolicyOf(s.Profile), base: evaluateWith(s, t, false, true), x: newIndex(s, t)}
	week, days := Verdicts(h.base, h.pol, acc)
	proteinOpen := slices.ContainsFunc(week.Figures, openProtein)
	miss := map[string]float64{} // how far a day is off, in shares of its targets
	var off []DayEval
	for _, d := range h.base.Days {
		if d.Date < s.Today.Format(time.DateOnly) || days[d.Date].State != VerdictOff {
			continue
		}
		off = append(off, d)
		for _, f := range days[d.Date].Figures {
			if f.Open() {
				miss[d.Date] += max(f.Low-f.Value, b2f(f.State == FigureHigh)*(f.Value-f.High)) / f.Target
			}
			proteinOpen = proteinOpen || openProtein(f)
		}
	}
	slices.SortStableFunc(off, func(a, b DayEval) int { return cmp.Compare(miss[b.Date], miss[a.Date]) })
	out := WeekHelp{Ways: []WeekWay{}, Causes: h.causes(proteinOpen)}
	for _, d := range off {
		if len(out.Ways) == maxWeekWays {
			break
		}
		if w, ok := h.way(d); ok {
			out.Ways = append(out.Ways, w)
		}
	}
	return out
}

func openProtein(f Figure) bool { return f.Quantity == QuantityProtein && f.Open() }

// way is the change offered for the day d: of the first kind that has one that
// holds, in the order portion, food added, another main or side.
func (h weekHelper) way(d DayEval) (WeekWay, bool) {
	room := dayRoom{d.BandLow - d.Kcal, d.BandHigh - d.Kcal, d.ProteinTargetG*ProteinDayMin - d.ProteinG}
	w := &waySearch{t: h.t, goal: GoalRaiseDay, pi: -1}
	if room.minProtein > 0 {
		w.goal = GoalMoreProtein // more only of a protein food
	}
	var plates []int
	for i, p := range h.s.Plates {
		if p.Date.Format(time.DateOnly) == d.Date && w.editable(h.s, p) && h.x.cells[idOf(p.Cell())].Mode == availability.ModePlan {
			plates = append(plates, i)
		}
	}
	for _, cands := range []func() []weekCand{
		func() []weekCand { return h.portions(w, plates, room) },
		func() []weekCand { return h.foods(plates, room, false) },
		func() []weekCand { return h.foods(plates, room, true) },
	} {
		list := cands()
		for _, c := range list[:min(len(list), maxWeekTries)] {
			if way, ok := h.try(d.Date, c); ok {
				return way, true
			}
		}
	}
	return WeekWay{}, false
}

// try judges c on the plan it leaves: the day fits, no issue of any kind is
// new or worse, no figure of the week that is open moves further out at all, no
// cooking time holds too many dishes and no pot cooked before today grows.
func (h weekHelper) try(date string, c weekCand) (WeekWay, bool) {
	c.next = h.asSaved(c.next, c.pi)
	if overloadedCooking(h.s, c.next) || slices.ContainsFunc(c.next.Sessions, h.growsCooked) {
		return WeekWay{}, false
	}
	ev := evaluateWith(c.next, h.t, false, true)
	diff := h.acc.Diff(h.base.Issues, ev.Issues)
	week, days := Verdicts(ev, h.pol, h.acc)
	if len(diff.New)+len(diff.Worsened) > 0 || h.weekWorse(ev) || days[date].State != VerdictFits {
		return WeekWay{}, false
	}
	p, before, after := h.s.Plates[c.pi], FiguresOf(h.base, 0, date), FiguresOf(ev, 0, date)
	c.way.PlateID, c.way.Date, c.way.SlotID, c.way.Food = p.ID, date, p.SlotID, h.s.Foods[c.way.FoodID].Name
	c.way.DayBefore, c.way.DayAfter = DayFigures{before.DayKcal, before.DayProteinG}, DayFigures{after.DayKcal, after.DayProteinG}
	c.way.WeekStateAfter = week.State
	return c.way, true
}

// growsCooked reports whether ss, of a plan after a change, holds more than it
// did and was cooked before today.
func (h weekHelper) growsCooked(ss Session) bool {
	i, ok := h.x.byRef[ss.ref()]
	return ok && h.s.Sessions[i].CookDate.Before(h.s.Today) && plate.Exceeds(ss.Portions, h.s.Sessions[i].Portions)
}

// weekWorse reports whether a figure of the week that is open is further out of
// its range in ev, also by less than the step that counts as worse (WorseStep).
func (h weekHelper) weekWorse(ev Evaluation) bool {
	was := map[string]float64{}
	for _, is := range h.base.Issues {
		if weekFigure(is) {
			was[is.Code], _ = Badness(is)
		}
	}
	return slices.ContainsFunc(ev.Issues, func(is Issue) bool {
		now, _ := Badness(is)
		return weekFigure(is) && !h.acc.Covers(is) && now > was[is.Code]+1e-9
	})
}

// asSaved is next, a plan with a change on plate pi, as the save leaves it: a
// recipe new on the plate cooks a batch of its own, at the plate's cell unless
// the change names another; it is no longer proposed (a proposed one makes the
// rules judge the plan as a run's result, without the repeats of its other
// dishes); and a batch the change leaves without a meal is gone.
func (h weekHelper) asSaved(next State, pi int) State {
	next.Plates, next.Sessions = slices.Clone(next.Plates), slices.Clone(next.Sessions)
	p := &next.Plates[pi]
	p.Components = slices.Clone(p.Components)
	for i := range p.Components {
		c := &p.Components[i]
		if c.Proposed && c.Portions != nil && c.SessionID == 0 {
			if c.SessionKey == "" {
				next.Sessions = append(next.Sessions, Session{CookSession: plate.CookSession{
					FoodID: c.FoodID, CookDate: p.Date, CookSlotID: p.SlotID, Portions: *c.Portions * p.Eaters,
				}})
			}
			c.SessionID, c.SessionKey = math.MaxInt64, ""
			ss := &next.Sessions[len(next.Sessions)-1] // the only new one
			ss.ID, ss.Key = c.SessionID, ""
		}
		c.Proposed = false
	}
	links := newIndex(next, h.t).links
	next.Sessions = slices.DeleteFunc(next.Sessions, func(ss Session) bool {
		return len(links[ss.ref()]) == 0 && len(h.x.links[ss.ref()]) > 0
	})
	return next
}

// portions are the other amounts of a food on the plates that leave the day in
// range, the smallest step first. A dish the household must not eat gets none.
func (h weekHelper) portions(w *waySearch, plates []int, room dayRoom) []weekCand {
	dir := 1
	if room.maxKcal < 0 {
		dir = -1
	}
	var out []weekCand
	for _, pi := range plates {
		for _, e := range w.quantityEdits(h.s, pi, dir) {
			ci := slices.IndexFunc(h.s.Plates[pi].Components, func(c Component) bool { return c.ID == *e.ops[0].PlateComponentID })
			was, now := h.s.Plates[pi].Components[ci], e.s.Plates[pi].Components[ci]
			f := h.s.Foods[was.FoodID]
			m, step := f.Macros, now.Multiplier()-was.Multiplier()
			if h.s.barred(f) != "" || h.s.barredAt(f, h.s.Plates[pi].Cell()) || m.Kcal*step < room.minKcal || m.Kcal*step > room.maxKcal || m.Protein*step < room.minProtein {
				continue
			}
			way := WeekWay{Kind: WeekWayPortion, FoodID: was.FoodID, Ops: e.ops}
			way.From, _ = amountOf(was.Portions, was.Grams)
			way.To, way.Unit = amountOf(now.Portions, now.Grams)
			out = append(out, weekCand{way: way, pi: pi, next: h.synced(e.s), kcal: math.Abs(m.Kcal * step)})
		}
	}
	slices.SortStableFunc(out, func(a, b weekCand) int { return cmp.Compare(a.kcal, b.kcal) })
	return out
}

// foods are the foods of the alternatives (altCandidates) for the plates that
// leave the day in range and open nothing on their own, the best-ranked first:
// added, or in place of a component (swap). Of a large library the best
// maxWeekTries are looked at, by what of the rank is known without trying them.
func (h weekHelper) foods(plates []int, room dayRoom, swap bool) []weekCand {
	type pick struct {
		pi, old int
		kind    string
		c       altCand
		alt     Alternative
	}
	var picks []pick
	cooked, meals := map[int64]bool{}, h.x.dishMeals()
	for _, ev := range h.x.cooks {
		cooked[ev.foodID] = cooked[ev.foodID] || h.s.Window.Contains(ev.cell.Date)
	}
	list := func(pi, old int, kind, what string) {
		p, comp := h.s.Plates[pi], Component{}
		if old >= 0 {
			comp = h.s.Plates[pi].Components[old]
		}
		m := h.s.Foods[comp.FoodID].Macros // zero for an added food
		oldKcal, oldProtein := m.Kcal*comp.Multiplier(), m.Protein*comp.Multiplier()
		req := AltRequest{What: what, Constraints: AltConstraints{MaxKcal: oldKcal + room.maxKcal, MinProteinG: oldProtein + room.minProtein}}
		if req.Constraints.MaxKcal <= 0 {
			return
		}
		for _, c := range h.s.altCandidates(h.x, p, old, req) {
			if c.food.Macros.Kcal*c.comp.Multiplier()-oldKcal < room.minKcal || h.s.barredAt(c.food, p.Cell()) ||
				(!swap && room.minProtein > 0 && !proteinFood(c.food)) {
				continue
			}
			rank := altRank{source: 2, dishMeals: meals[c.food.ID], weekCook: c.session == nil && cooked[c.food.ID], lastEaten: math.MinInt64}
			switch {
			case c.session != nil:
				rank.source = 0
			case c.cookAt != nil:
				rank.source = 1
			case c.food.Composed():
				rank.addsCook = !h.x.occasions[dayOf(p.Date)][idOf(p.Cell())]
			}
			if c.food.LastEaten != nil {
				rank.lastEaten = c.food.LastEaten.Unix()
			}
			picks = append(picks, pick{pi, old, kind, c, Alternative{FoodID: c.food.ID, rank: rank}})
		}
	}
	for _, pi := range plates {
		if !swap {
			list(pi, -1, WeekWayAdd, AltAdd)
			continue
		}
		for ci, c := range h.s.Plates[pi].Components {
			switch {
			case !isMainComp(h.s, h.s.Plates[pi], ci):
				list(pi, ci, WeekWaySide, AltSide)
			case h.s.Foods[c.FoodID].Composed(): // a single food as the main has no alternative
				list(pi, ci, WeekWayMain, AltMain)
			}
		}
	}
	slices.SortStableFunc(picks, func(a, b pick) int { return altCmp(a.alt, b.alt) })
	hard, soft := hardKeys(h.base.Issues), softKeys(h.base.Issues)
	var out []weekCand
	for _, k := range picks[:min(len(picks), maxWeekTries)] {
		p := h.s.Plates[k.pi]
		a, why, _ := h.s.tryAltWith(h.t, k.pi, k.old, nil, k.c, h.base, hard, soft, len(h.x.occasions[dayOf(p.Date)]), cooked, false, altOpts{x: h.x})
		if why != "" || len(a.NewIssues) > 0 {
			continue
		}
		way := WeekWay{Kind: k.kind, FoodID: a.FoodID, CheckLabel: h.labels(a.FoodID), Ops: a.Ops}
		if k.old >= 0 {
			way.Replaces = p.Components[k.old].FoodID
		}
		way.To, way.Unit = amountOf(a.Ops[0].Portions, a.Ops[0].Amount)
		out = append(out, weekCand{way: way, pi: k.pi, next: a.next, alt: a})
	}
	slices.SortStableFunc(out, func(a, b weekCand) int { return altCmp(a.alt, b.alt) })
	return out
}

// amountOf is an amount per eater and its unit.
func amountOf(portions, grams *float64) (float64, string) {
	if portions != nil {
		return *portions, "portion"
	}
	return *grams, "g"
}

// synced gives the batches of next, a plan with other portions, the size the
// save gives them (D11, plate.Sync).
func (h weekHelper) synced(next State) State {
	was, now := newIndex(h.s, h.t), newIndex(next, h.t)
	next.Sessions = slices.Clone(next.Sessions)
	for i, ss := range next.Sessions {
		next.Sessions[i].Portions, next.Sessions[i].FrozenPortions = plate.Sync(was.usage(ss), now.usage(ss), ss.Portions, ss.FrozenPortions)
	}
	return next
}

// labels are the ingredients of food id whose label must be read.
func (h weekHelper) labels(id int64) []LabelCheck {
	listed := gates.HouseholdAllergens(h.s.Profile.Restrictions)
	var out []LabelCheck
	for _, in := range h.s.Foods[id].Named {
		if open := in.OpenAllergens(listed); len(open) > 0 {
			out = append(out, LabelCheck{Name: in.Name, Allergens: open})
		}
	}
	return out
}

// causes are the facts to tell: with protein open, how many of the mains the
// household eats hold the share of energy from protein its goal asks for, when
// that is at most half of them; and the meals left empty with no cooking time
// for them, with the settings that decide it.
func (h weekHelper) causes(proteinOpen bool) []WeekCause {
	out := []WeekCause{}
	diets := DietRestricts(h.s.Profile.DietType)
	if target, kcal := h.pol.DayProteinTargetG(1), h.s.Profile.KcalTarget; proteinOpen && target > 0 && kcal != nil {
		mains, enough := 0, 0
		for _, f := range h.s.Foods {
			if !f.isDish() || f.Archived || !isMain(f.Role, mealFull) || h.s.barred(f) != "" || !f.NutritionComplete || f.Macros.Kcal <= 0 ||
				(diets && !fitsDiet(f.DietClass, diet.Class(h.s.Profile.DietType))) {
				continue
			}
			mains++
			enough += b2i(f.Macros.Protein/f.Macros.Kcal**kcal >= target)
		}
		if enough*2 <= mains {
			out = append(out, WeekCause{CauseLibraryProtein, map[string]any{"enough": enough, "mains": mains}})
		}
	}
	empty := 0
	for _, d := range h.base.Days {
		if at, err := time.Parse(time.DateOnly, d.Date); err == nil && d.EmptyMeals > 0 && capUsed(h.s, h.t, at) {
			empty += d.EmptyMeals
		}
	}
	if set := h.s.Settings; empty > 0 {
		days := 0
		for d := range window.Length {
			days += b2i(h.s.Profile.CookDays.Cooks(time.Weekday(d)))
		}
		if limit, limited := h.s.weekCookLimit(); limited {
			days = min(days, limit)
		}
		out = append(out, WeekCause{CauseMealsEmpty, map[string]any{
			"empty": empty, "cooks_per_day": set.MaxCookOccasionsPerDay, "batch": set.BatchCooking, "cooking_days": days,
		}})
	}
	return out
}

// WeekHelp is HelpWeek for the window at start (POST /api/plan/ways). Nothing
// writes.
func (s *Service) WeekHelp(ctx context.Context, start, today time.Time) (WeekHelp, error) {
	var out WeekHelp
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		st, err := s.windowState(ctx, start, today)
		if err != nil {
			return err
		}
		var acc Accepted
		if s.d.Accepted != nil {
			if acc, err = s.d.Accepted(ctx, st.Window.Start); err != nil {
				return err
			}
		}
		out = HelpWeek(st, WindowTarget(st), acc)
		return nil
	})
	return out, err
}
