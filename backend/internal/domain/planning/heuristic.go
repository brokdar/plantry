package planning

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Heuristic is the deterministic chooser for planning without AI (spec
// §6.7, D17): a greedy walk over the target's empty plan cells in cell
// order. Each cell eats from an existing session with room left (fixed
// sessions first, then the most recent proposed one). Otherwise a cell
// before the day's last open cell grows the latest proposed session that may
// feed it, so cooking happens at dinner; a cell nothing can feed (day one,
// or batch cooking off) gets a new session, sized to the recipe's reference
// portions over the following cells within its keep days, plus a fresh side
// for a main. Ties break by food id, so the same input gives the same plan.
type Heuristic struct{}

// Choose implements Chooser. It fails with ErrNotEnoughRecipes when no
// recipe fits a cell.
func (Heuristic) Choose(ctx context.Context, in ChooseInput) (Proposal, error) {
	recordContext(ctx, in, "heuristic", nil)
	h := newPlanner(in)
	var prop Proposal
	var err error
	if in.Side != nil {
		prop, err = h.side(*in.Side)
	} else {
		if h, prop, err = walkWeek(in); err == nil {
			h, prop = settleWalk(in, h, prop)
		}
	}
	h.recordChoices(ctx)
	return prop, err
}

// settleWalk is the plan of a walk: with what it cooks the day before (cookDayBefore)
// and the passes over the finished walk. The passes change both plans, so it gives way to
// the finished plan without those cooks where it misses a want of that one or costs more.
func settleWalk(in ChooseInput, h *planner, prop Proposal) (*planner, Proposal) {
	passes := func(in ChooseInput, h *planner, prop Proposal) (*planner, Proposal) {
		h, prop = spreadDishes(in, h, prop)
		// The week's meat budget and one fish meal, by verified swaps
		// (the picks above only weigh them as tie-breaks).
		prop, notes := guardWeek(in.State, in.Target, prop, idSet(in.Exclude), in.wantsFish(), sidePickerFor(in, prop))
		prop = varyBatches(in.State, in.Target, prop, idSet(in.Exclude))
		prop.Notes = joinNotes(append([]string{prop.Notes}, notes...)...)
		return h, prop
	}
	ahead, ah, ap := cookDayBefore(in, h, prop)
	ah, ap = passes(ahead, ah, ap)
	if len(ahead.before) == 0 {
		return ah, ap
	}
	h, prop = passes(in, h, prop)
	if losesWant(Merge(in.State, in.Target, prop).wants(), Merge(in.State, in.Target, ap).wants()) ||
		dayCostOf(in, ap, true).dearer(dayCostOf(in, prop, true), in.MaxCookDays == 0) {
		return h, prop
	}
	return ah, ap
}

// walkWeek is the walk over the target's cells with its reruns: for meals the
// cooking cap left empty, for the kitchen minutes and for cold repeats.
func walkWeek(in ChooseInput) (h *planner, prop Proposal, err error) {
	walk := func() {
		next := newPlanner(in)
		if h != nil && in.State.fewDays() {
			next.forced = h.forced // the walk before found the cooks the gaps need
		}
		if h, prop, err = planWithForcedCooks(in, next); err == nil {
			h, prop = planWithinMinutes(in, h, prop)
		}
	}
	// A meal made without heat may repeat a dish where the finished plan
	// relaxes the variety rule for it (H8: more such meals than the library
	// has recipes for). Where it does not, the walk runs again without the
	// repeat on those meals, which rather stay empty; after coldWalks such
	// walks, once more without any such repeat (coldWalks+2 walks at most).
	for n := 0; ; n++ {
		walk()
		if err != nil || in.coldStrict {
			break
		}
		open := h.coldRepeatOpen(prop)
		if len(open) == 0 {
			break
		}
		if in.coldStrict = n == coldWalks; in.coldBan == nil {
			in.coldBan = map[cellID]bool{}
		}
		for _, c := range open {
			in.coldBan[c] = true
		}
	}
	return h, prop, err
}

// epsilon absorbs float noise in portion sums.
const epsilon = 1e-9

// supply is a session cells can eat from: fixed (id) or proposed (index
// into the proposal's sessions, with its side's index or -1).
type supply struct {
	id       int64
	proposed int
	side     int
	// sideFrac is the portion of the side session each plate eats (1 unless
	// the full side would take the plate over its share, see sideFor).
	sideFrac float64
	// mainFrac is the portion of the main each plate eats (1 unless a side
	// that fits only beside a smaller main came with it, see sideFor).
	mainFrac float64
	food     int64
	cook     plate.CookSession
	// keep is how long its plates may eat it, sideKeep how long they get the
	// side with it: under keep only for a batch that feeds a run (runAt).
	keep, sideKeep int
	// free is what is left for fresh and leftover cells, frozen for cells
	// past keep days.
	free   float64
	frozen float64
}

type planner struct {
	in    ChooseInput
	s     State
	x     *index
	order plate.SlotOrder
	prop  Proposal
	// open are the target's empty plan cells in cell order; done marks the
	// ones the proposal fills.
	open     []plate.CellKey
	done     map[cellID]bool
	supplies []*supply
	// barred are the batches with portions left that the household must not eat
	// any more (State.barred): they feed no meal, the note names them.
	barred []*supply
	// occasions holds each day's cook cells (H2), routine cells excluded.
	occasions map[int]map[cellID]bool
	meatDays  map[int]bool
	// balance marks the final balancing pass over a plan a model made
	// (balancePlan): fresh components grow too and a day may take a side recipe.
	balance bool
	// sided are the days that took a side recipe in that pass.
	sided map[int]bool
	// meatLimitG is the DGE meat limit prorated to the planned days (S7).
	meatLimitG float64
	// allowMeat lets a leftover add a meat day past the limit: the last
	// resort for a cell nothing else can fill (H1 weighs more than H5); it
	// also lets a batch pass its S8 dish cap then.
	allowMeat bool
	// wantsOff lets a batch feed a meal that wants something else (eatAnyway).
	wantsOff bool
	// notes are the run-note lines of rules the heuristic had to bend or
	// could not meet (a meat day past the limit, a cell without a main).
	notes []string
	seen  map[int64][]time.Time
	// kept caches keptDays per number of main cooks.
	kept map[int]int
	// exposed are the eaten and placed plates' mains (monotony, TASTE-9).
	exposed []exposure
	used    map[int64]int
	// usedDish counts the same placements by dish (a variant group is one).
	usedDish   map[int64]int
	avoid      map[int64]bool
	avoidBatch map[int64]bool
	// exclude are foods the target may not hold at all (ChooseInput.Exclude).
	exclude map[int64]bool
	// routineFoods are the recipes the target's routine plates eat: they are
	// breakfast routines, never planned into another cell.
	routineFoods map[int64]bool
	// explorePlaced and fillPlaced count the explore recipes and the
	// never-eaten fillers the proposal cooks toward the quota (D17).
	explorePlaced, fillPlaced int
	// cooks and themeCooks count the main cook sessions and those that fit a
	// week theme (THEME-3).
	cooks, themeCooks int
	// topUpBase is the portions of a component (plate, component index) before
	// the kcal passes grew it: the 1.5x cap holds over all of them.
	topUpBase map[[2]int]float64
	// withinBand is set while topUpDay may grow a meal only to the top of its
	// slot band (liftDay).
	withinBand bool
	// floorLift is set while topUpFloors lifts a day to its safety floor: any
	// verified food may fill the gap, so the plate-fit starch filter is off.
	floorLift bool
	// nutritionPass is set while nutritionFill lifts what the culinary
	// filler passes left short (plate fit is off for that pass).
	nutritionPass bool
	// adds counts each day's no-cook adds over every pass (dayAdds).
	adds map[int]*dayAdds
	// evals, when set, is the week fit's budget of evaluations still to
	// spend: addNoCook takes one for its own and one for each food it
	// verifies, and adds nothing once it is used up.
	evals *int
	// choices log what was chosen per cell and why (the run's
	// heuristic.choices step).
	choices []heuristicChoice
	// empty and crowded are what the finished walk leaves to feed (unfed).
	empty, crowded []plate.CellKey
	// stranded are the cells left empty because their day's cooking cap was
	// used and no batch could feed them; forced are cells that must cook
	// (and are never covered by another cook) so the stranded cell they map to
	// can eat their leftovers; the recipes cooked there must keep that long.
	stranded []plate.CellKey
	forced   map[cellID]plate.CellKey
	// relaxLight lets a light cell eat a main's leftover although a standalone
	// recipe is in the library (no standalone batch could feed it); aheadPick
	// marks the pick of a standalone recipe that is cooked ahead.
	relaxLight, aheadPick bool
	// coldOnly limits pickMain and the side beside it to recipes made without
	// heat (FoodFacts.NoHeat): the cook then takes no cooking time (cookCold).
	// coldSkip are the recipes cookCold found to repeat a dish, coldRepeated
	// the ones it cooked all the same (never on the strict walk). coldLight
	// limits the pick to breakfast recipes (standalone).
	coldOnly     bool
	coldLight    bool
	coldSkip     map[int64]bool
	coldRepeated map[int64]bool
	// late are the light cells that waited for their day's lunch and dinner:
	// they take the cooking time those left (starves).
	late map[cellID]bool
	// kitchen caches kitchenUse: each day's kitchen minutes of the plan so
	// far, for the proposal kitchenOf describes (kitchenNow is its scratch).
	kitchen               map[int]*kitchenDay
	kitchenOf, kitchenNow []kitchenPart
	// sideInMinutes is set while sideFor picks the side a fresh main comes
	// with: one that takes the day over its kitchen minutes is no choice.
	sideInMinutes bool
	// reserve holds, per cook cell, the cooks an earlier run of the walk put
	// on the cell's day after its own (planWithinMinutes).
	reserve map[cellID][]reserved
	// again are the dishes a food rule wants although they were eaten lately, for
	// the meal pickMain looked at last (wantRank).
	again map[int64]bool
	// meatWants are the wants only meat meets; meatDue memoises meatDaysAt.
	meatWants []planFoodRule
	meatDue   map[int]bool
	meatDueAt meatKey
}

func newPlanner(in ChooseInput) *planner {
	s := in.State
	h := &planner{
		in: in, s: s, x: newIndex(s, in.Target), order: s.SlotOrder,
		done: map[cellID]bool{}, late: map[cellID]bool{}, occasions: map[int]map[cellID]bool{},
		meatDays: map[int]bool{}, seen: map[int64][]time.Time{}, kept: map[int]int{}, used: map[int64]int{}, usedDish: map[int64]int{},
		avoid: idSet(in.Avoid), avoidBatch: idSet(in.AvoidBatches), exclude: idSet(in.Exclude), routineFoods: nil,
	}
	h.routineFoods = h.x.routineFoods()
	if s.Profile.MeatDaysPerWeekMax != nil {
		h.meatWants = s.onlyMeat()
	}
	h.meatLimitG = DGEMeatMaxG
	if b, ok := MeatBudgetOf(s, in.Target); ok {
		h.meatLimitG = b.LimitG
	}
	for day, cells := range h.x.occasions {
		h.occasions[day] = map[cellID]bool{}
		for c := range cells {
			h.occasions[day][c] = true
		}
	}
	for _, c := range s.Cells {
		if c.Mode == availability.ModePlan && h.x.inTarget(c.Key()) && len(h.x.byCell[idOf(c.Key())]) == 0 {
			h.open = append(h.open, c.Key())
		}
	}
	slices.SortStableFunc(h.open, func(a, b plate.CellKey) int { return plate.Compare(a, b, h.order) })
	for _, p := range s.Plates {
		for _, c := range p.Components {
			if f, ok := s.Foods[c.FoodID]; ok && f.DietClass == diet.Omnivore && s.Window.Contains(p.Date) {
				h.meatDays[dayOf(p.Date)] = true
			}
		}
	}
	for _, ss := range s.Sessions {
		k := s.dish(ss.FoodID)
		h.seen[k] = append(h.seen[k], ss.CookDate)
	}
	for _, hp := range slices.Concat(s.History, s.EarlierMeals) {
		for _, id := range hp.FoodIDs {
			k := s.dish(id)
			h.seen[k] = append(h.seen[k], hp.Date)
		}
	}
	h.initExposure()
	for _, ss := range s.Sessions {
		f, ok := s.Foods[ss.FoodID]
		if !ok || !varietyRole(f.Role) || !f.Composed() {
			continue
		}
		free, frozen := h.x.spare(ss)
		sup := &supply{
			id: ss.ID, proposed: -1, side: -1, food: ss.FoodID, cook: ss.CookSession, keep: h.x.keepDays(ss.FoodID),
			free: free, frozen: frozen,
		}
		switch {
		case sup.free <= epsilon && sup.frozen <= epsilon:
		case s.barred(f) != "":
			h.barred = append(h.barred, sup)
		default:
			h.supplies = append(h.supplies, sup)
		}
	}
	h.closeDays()
	for _, b := range in.before {
		if h.forced == nil {
			h.forced = map[cellID]plate.CellKey{}
		}
		h.forced[idOf(b.cook)] = b.meal
	}
	return h
}

func (h *planner) plan() (Proposal, error) {
	queue := slices.Clone(h.open)
	for i := 0; i < len(queue); i++ {
		c := queue[i]
		if h.done[idOf(c)] {
			continue
		}
		eaters := h.eaters(c.Date)
		h.reopenDay(c.Date)
		// A day that may not cook is maxed from the start (cookLimit): its
		// meals eat batches of a cooking day or are made without heat.
		maxed := h.s.cookFull(c.Date, len(h.occasions[dayOf(c.Date)]))
		// The user's cooking-day limit: a day that does not cook yet is closed
		// once the limit's days cook (a day that cooks already stays open).
		daysUsed := h.in.MaxCookDays > 0 && len(h.occasions[dayOf(c.Date)]) == 0 && h.cookDays() >= h.in.MaxCookDays
		maxed = maxed || daysUsed
		// A forced cell cooks unless earlier cooks of the rerun used its
		// day's cap meanwhile.
		if _, ok := h.forced[idOf(c)]; ok && (!maxed || h.occasions[dayOf(c.Date)][idOf(c)]) && !h.feedsNoMeal(c) {
			if err := h.cook(c); err != nil {
				return Proposal{}, err
			}
			continue
		}
		// A lunch or dinner that may eat from a batch leaves the day's last
		// cooking times to the meals that may not (State.NoBatch).
		yields := h.yields(c)
		maxed = maxed || yields
		// later moves c behind its day's other open cells.
		later := func() {
			last := i
			for last+1 < len(queue) && dayOf(queue[last+1].Date) == dayOf(c.Date) {
				last++
			}
			queue = slices.Insert(queue, last+1, c)
			h.late[idOf(c)] = true
		}
		// A breakfast or snack never takes a cooking time the day's lunch and
		// dinner need (h57): it cooks a main whose batch feeds them too, else
		// it waits until they are served and takes what is left.
		waits := func() bool {
			if h.x.mealOf(c.SlotID) != mealLight || !h.starves(c) {
				return false
			}
			if h.s.Settings.BatchCooking && !h.feedsNoMeal(c) {
				if _, shared := h.pickNew(c); shared {
					return false
				}
			}
			later()
			return true
		}
		// On a day without cooking a breakfast or snack comes after the day's
		// lunch and dinner: a batch cooked ahead for them is theirs first.
		// Where a batch reaches it, it comes after the whole week: the recipes made
		// without heat go to the meals no batch reaches first.
		if h.x.mealOf(c.SlotID) == mealLight && !h.late[idOf(c)] && h.s.someDays() && !h.s.cooksOn(c.Date) {
			if h.s.fewDays() && h.batchReaches(c, eaters) {
				queue = append(queue, c)
				h.late[idOf(c)] = true
				continue
			}
			if !h.lastOpenOfDay(c) {
				later()
				continue
			}
		}
		h.relaxLight = false
		sup := h.supplyFor(c, eaters)
		if sup == nil && h.lightAhead(c, eaters) {
			continue
		}
		capped := maxed && !h.occasions[dayOf(c.Date)][idOf(c)]
		if sup == nil && h.x.mealOf(c.SlotID) == mealLight {
			// Without batch cooking a breakfast or snack that would take a cooking
			// time the day's lunch and dinner need is made without heat when the
			// library has such a recipe (h60): muesli needs none. With batch
			// cooking it keeps its way (a batch cooked ahead, a leftover, a batch
			// shared with lunch and dinner): a cold recipe comes only where
			// nothing feeds the meal (below, after eatAnyway), and first on a day
			// without cooking: the batch is the lunch and dinner of that day already.
			if (!h.s.Settings.BatchCooking && h.starves(c)) || (h.s.fewDays() && !h.s.cooksOn(c.Date) && (!h.late[idOf(c)] || !h.lastCold(c))) {
				if ok, err := h.cookCold(c); err != nil {
					return Proposal{}, err
				} else if ok {
					continue
				}
			}
			if ok, err := h.coldInstead(c); err != nil {
				return Proposal{}, err
			} else if ok {
				continue
			}
			h.relaxLight = true
			sup = h.supplyFor(c, eaters)
		}
		if sup != nil {
			h.eat(sup, c, eaters, false)
			continue
		}
		// Cook on the day's last open cell (dinner, spec §6.7 step 1): an
		// earlier cell eats from the latest proposed session that may still
		// feed it, which cooks more; so does any cell of a day that may not
		// cook again. Only a cell nothing can feed cooks early.
		if h.s.Settings.BatchCooking && (maxed || !h.lastOpenOfDay(c) || h.cookedBefore(c) != nil) {
			if h.s.runDays(c.SlotID) > 0 {
				if h.growRun(c, maxed) {
					continue
				}
			} else if sup := h.growable(c); sup != nil {
				h.eat(sup, c, eaters, true)
				continue
			}
		}
		if capped {
			if h.eatAnyway(c, eaters) {
				continue
			}
			// No batch feeds the meal and the day may not cook again: a dish
			// made without heat needs no cooking time.
			if ok, err := h.cookCold(c); err != nil {
				return Proposal{}, err
			} else if ok {
				continue
			}
			if yields && !h.late[idOf(c)] && h.hungry(c.Date) < 2 {
				// It looks again once the meals that take no batch have cooked.
				later()
				continue
			}
			if yields && !daysUsed {
				// Nothing else feeds the meal: it cooks after all, and the rerun
				// looks for an earlier batch that feeds it (feederFor).
				h.stranded = append(h.stranded, c)
				if err := h.cook(c); err != nil {
					return Proposal{}, err
				}
				continue
			}
			if daysUsed && !h.s.cookFull(c.Date, len(h.occasions[dayOf(c.Date)])) {
				// Only the cooking-day limit stops this cell: an empty meal breaks
				// a hard rule, a third cooking day does not. Cook, and say so:
				// the day's lunch or dinner before its breakfast (waits).
				if waits() {
					continue
				}
				if h.canCook(c) {
					note := fmt.Sprintf(h.text(textCookDays), h.weekday(c.Date), h.in.MaxCookDays)
					if h.s.WishCookDays > 0 {
						h.prop.wishNotes = append(h.prop.wishNotes, note)
					} else {
						h.notes = append(h.notes, note)
					}
				}
				if err := h.cook(c); err != nil {
					return Proposal{}, err
				}
				continue
			}
			// The day's cap is used by other cells' cooks (confirmed ones
			// included) and no batch can feed c: leave it empty; the checker
			// reports it (H1). A cell that already is an occasion may cook.
			h.choices = append(h.choices, heuristicChoice{Date: c.Date.Format(time.DateOnly), SlotID: c.SlotID, Reason: "left_empty_cook_cap"})
			h.stranded = append(h.stranded, c)
			continue
		}
		if h.s.Settings.BatchCooking && h.cookRepeats(c) {
			// Every other main is out (a wish's time limit, the variety
			// weeks): a batch the plan cooks anyway feeds c before a dish
			// repeats (H8 is hard, the fresh cook only a preference).
			if sup := h.growable(c); sup != nil {
				h.eat(sup, c, eaters, true)
				continue
			}
		}
		if waits() {
			continue
		}
		if err := h.cook(c); err != nil {
			return Proposal{}, err
		}
	}
	// Without leftovers every meal needs a cooking time of its own: say why
	// meals stay empty (a short run names each, emptyMealLines). Not where a
	// breakfast or snack cooks beside an empty lunch or dinner (one that was
	// planned before the run): there lunch and dinner did not come first.
	lightFirst := slices.ContainsFunc(h.stranded, func(c plate.CellKey) bool {
		if h.x.mealOf(c.SlotID) != mealFull {
			return false
		}
		for o := range h.occasions[dayOf(c.Date)] {
			if h.x.mealOf(o.slot) == mealLight {
				return true
			}
		}
		return false
	})
	// A day that may not cook has its own line (cookDayLines, weekCookLine).
	n := len(slices.DeleteFunc(slices.Clone(h.stranded), func(c plate.CellKey) bool { return !h.s.cooksOn(c.Date) }))
	if n > 0 && !lightFirst && !h.s.Settings.BatchCooking && distinctDays(h.in.Target) >= minDGEDays {
		once, times, _ := strings.Cut(noteTexts[h.lang()].sameWhy[4], "|")
		if limit := h.s.Settings.MaxCookOccasionsPerDay; limit != 1 {
			once = fmt.Sprintf(times, limit)
		}
		h.notes = append(h.notes, fmt.Sprintf(h.text(textCookCapEmpty), n, once))
	}
	h.topUpFloors()
	h.fitMealsToBands()
	h.dropSidesOverBand()
	h.prop.MaxCookDays = h.in.MaxCookDays
	h.prop.OwnSet = true
	h.prop.Own = strings.TrimSpace(strings.Join(append([]string{h.exploreNote()}, h.notes...), "\n"))
	if note := lightNote(h.s.Light, h.in.Locale); note != "" {
		h.notes = append(h.notes, note)
	}
	if note := kcalNote(Merge(h.s, h.in.Target, h.prop), h.in.Target, h.in.Locale); note != "" {
		h.notes = append(h.notes, note)
	}
	if note := floorNote(Merge(h.s, h.in.Target, h.prop), h.in.Target, h.in.Locale); note != "" {
		h.notes = append(h.notes, note)
	}
	if note := mealNote(Merge(h.s, h.in.Target, h.prop), h.in.Target, h.in.Locale); note != "" {
		h.notes = append(h.notes, note)
	}
	if note := proteinNote(Merge(h.s, h.in.Target, h.prop), h.in.Target, h.in.Locale); note != "" {
		h.notes = append(h.notes, note)
	}
	h.prop.Notes = strings.Join(append(append([]string{h.exploreNote()}, h.prop.wishNotes...), h.notes...), "\n")
	h.prop.Notes = strings.TrimSpace(h.prop.Notes)
	return h.prop, nil
}

// planWithForcedCooks plans, and while a cell is left empty by the cooking
// cap that a cook the greedy walk did not make could fill, reruns with those
// cooks forced. It returns the planner of the last run.
func planWithForcedCooks(in ChooseInput, h *planner) (*planner, Proposal, error) {
	prop, err := h.plan()
	forced := map[cellID]plate.CellKey{}
	maps.Copy(forced, h.forced)
	kept, keptProp := h, prop
	var clean *planner // the best walk that breaks no hard rule
	var cleanProp Proposal
	for err == nil {
		h.empty, h.crowded = h.stranded, nil
		if in.State.fewDays() {
			h.empty, h.crowded = h.unfed(prop)
			if (clean == nil || h.fedBetter(clean)) && !h.breaksRule(prop) {
				clean, cleanProp = h, prop
			}
			if h == kept || h.fedBetter(kept) {
				kept, keptProp = h, prop
			} else if len(kept.empty) == 0 {
				break
			}
		}
		more := false
		var fed []plate.CellKey // the cell forced last
		for _, c := range h.empty {
			// The batch for a later meal feeds the ones on the way to it too.
			if len(fed) > 0 && plate.Before(fed[0], c, h.order) {
				continue
			}
			if f, ok := h.feederFor(c, forced, false); ok {
				forced[idOf(f)], more = c, true
				if in.State.fewDays() {
					fed = []plate.CellKey{f}
				}
			}
		}
		for _, c := range h.crowded {
			if f, ok := h.feederFor(c, forced, true); ok {
				forced[idOf(f)], more = c, true
			}
		}
		if !more {
			break
		}
		h = newPlanner(in)
		h.forced = maps.Clone(forced)
		prop, err = h.plan()
	}
	if err == nil && in.State.fewDays() {
		h, prop = kept, keptProp
		if clean != nil && clean != kept {
			// A dish that repeats too soon may still give way to another one.
			if fixed, _ := fixVariety(in, prop); h.breaksRule(fixed) {
				h, prop = clean, cleanProp
			}
		}
	}
	return h, prop, err
}

// breaksRule reports whether prop breaks a hard rule that would keep the run
// from saving it: an empty meal and the energy minimum do not, and a repeat made
// without heat is taken back by the next walk (walkWeek).
func (h *planner) breaksRule(prop Proposal) bool {
	cold := h.coldRepeatOpen(prop)
	return slices.ContainsFunc(openHard(Merge(h.s, h.in.Target, prop), h.in.Target), func(is Issue) bool {
		return is.Code != CodeMissingPlate && is.Code != CodeKcalBelowFloor &&
			(is.SlotID == nil || !slices.Contains(cold, idOf(plate.CellKey{Date: dateOf(is.Date), SlotID: *is.SlotID})))
	})
}

// unfed is what the plan prop of a household that cooks on some days only
// leaves to feed: the empty meals, those the next week needs a batch for
// included (carryAhead), and the meals that have a dish more often a week than
// S8 allows because nothing else feeds them, the latest first.
func (h *planner) unfed(prop Proposal) (empty, crowded []plate.CellKey) {
	empty = slices.Clone(h.stranded)
	merged := Merge(h.s, h.in.Target, carryAhead(h.s, h.in.Target, prop))
	x := newIndex(merged, h.in.Target)
	limit := h.s.Settings.MaxDishMeals()
	counts := x.dishMeals()
	plates := slices.Clone(merged.Plates)
	slices.SortStableFunc(plates, func(a, b Plate) int { return plate.Compare(b.Cell(), a.Cell(), h.order) })
	for _, p := range plates {
		if id := merged.mealDish(merged.mainOf(p)); p.Proposed() && x.mealOf(p.SlotID) == mealFull && counts[id] > limit {
			crowded = append(crowded, p.Cell())
			counts[id]--
		}
	}
	fed, left := aheadMeals(merged, h.in.Target)
	for i, cells := range fed {
		if merged.Sessions[i].Proposed() && len(cells) > limit {
			crowded = append(crowded, cells[limit:]...)
		}
	}
	for _, u := range left {
		if !u.behind {
			empty = append(empty, u.cell)
		}
	}
	latest := func(a, b plate.CellKey) int { return plate.Compare(b, a, h.order) }
	slices.SortFunc(empty, latest)
	slices.SortFunc(crowded, latest)
	return empty, crowded
}

// fedBetter reports whether h's plan leaves fewer meals empty than o's, or as
// many and fewer with a dish past its weekly limit (unfed).
func (h *planner) fedBetter(o *planner) bool {
	return cmp.Or(cmp.Compare(len(h.empty), len(o.empty)), cmp.Compare(len(h.crowded), len(o.crowded))) < 0
}

// feederFor is the latest open cell before the stranded cell c that may cook
// (a lunch or dinner of a day with a free cooking occasion, not cooking yet)
// for which a main exists whose leftovers reach c within its keep days. On a
// household that cooks on some days only, the walk's breakfast and snack
// cooks leave the occasion to it (lightCooks). Under the week's cooking-day
// limit, and for a day too short for every recipe, a cell the walk cooked on
// may be forced as well, a breakfast's cook included, and again for a later
// cell than before: it then takes a main that keeps until c and repeats no
// dish (H8 refuses the plan, an empty meal does not).
func (h *planner) feederFor(c plate.CellKey, forced map[cellID]plate.CellKey, anew bool) (plate.CellKey, bool) {
	full := h.s.fewDays() && h.x.mealOf(c.SlotID) == mealFull
	noCook := len(h.s.closed) > 0 || h.onlyTimeBlocks(c) > 0 || full
	from := c.Date.AddDate(0, 0, -daysSinceCooking(h.s, c.Date))
	for _, o := range slices.Backward(h.open) {
		if anew && o.Date.Before(from) {
			break // a dish that keeps that long is for a meal nothing else feeds
		}
		occ := h.occasions[dayOf(o.Date)]
		// A cooking time the plan holds already takes one more dish.
		beside := h.x.occasions[dayOf(o.Date)][idOf(o)]
		again := noCook && !anew && occ[idOf(o)] && (full || !beside)
		until, isForced := forced[idOf(o)]
		if again && isForced && plate.Before(until, c, h.order) {
			isForced = false
		}
		if !plate.Before(o, c, h.order) || isForced || h.x.routine(o) || (h.x.mealOf(o.SlotID) != mealFull && !again) {
			continue
		}
		used := len(occ) - h.lightCooks(o.Date)
		if full {
			used += h.dishTimes(o.Date, forced)
		}
		if !again && (occ[idOf(o)] || h.s.cookFull(o.Date, used)) {
			continue
		}
		for _, f := range h.s.Foods {
			if h.mainCandidate(f, o) && (!full || h.mayFeed(f, c)) && !h.s.refusesAt(f, c) && h.s.feedsUntil(f, o, c) && (!noCook || !h.repeatsAt(f, o)) {
				return o, true
			}
		}
	}
	return plate.CellKey{}, false
}

// repeatsAt reports whether a cook of f on o repeats a dish: one eaten within
// the days the library can keep its mains apart for, or one the plan cooks
// before o.
func (h *planner) repeatsAt(f FoodFacts, o plate.CellKey) bool {
	return h.recent(f.ID, o.Date, h.keptDays()) || slices.ContainsFunc(h.prop.Sessions, func(ss ProposedSession) bool {
		return h.s.dish(ss.FoodID) == h.s.dish(f.ID) && plate.Before(plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}, o, h.order)
	})
}

// lightCooks is the cooking times the walk gave day d's breakfasts and snacks
// on a household that cooks on some days only: a lunch or dinner the rerun
// forces there to feed the days without cooking comes before them (starves).
// 0 where the household cooks every day.
func (h *planner) lightCooks(d time.Time) int {
	if !h.s.someDays() {
		return 0
	}
	n := 0
	for o := range h.occasions[dayOf(d)] {
		if h.x.mealOf(o.slot) == mealLight && !h.x.occasions[dayOf(d)][o] {
			n++
		}
	}
	return n
}

// dishTimes is the cooking times of day d a further cook for the days after it
// may not take although lightCooks frees them or the walk left them: the
// breakfast or snack that cooks the day's lunch or dinner dish, and the cells
// forced since.
func (h *planner) dishTimes(d time.Time, forced map[cellID]plate.CellKey) int {
	n := 0
	for o := range h.occasions[dayOf(d)] {
		if h.x.mealOf(o.slot) == mealLight && !h.x.occasions[dayOf(d)][o] && slices.ContainsFunc(h.prop.Sessions, func(ss ProposedSession) bool {
			return idOf(plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}) == o && isMain(h.s.Foods[ss.FoodID].Role, mealFull)
		}) {
			n++
		}
	}
	for o := range forced {
		n += b2i(o.day == dayOf(d) && !h.occasions[o.day][o])
	}
	return n
}

// reaches reports whether a batch of f cooked on from still feeds c as a
// leftover within f's keep days.
func reaches(f FoodFacts, from, c plate.CellKey, set Settings) bool {
	return plate.Classify(c, plate.CookSession{CookDate: from.Date, CookSlotID: from.SlotID}, set.KeepDays(f.KeepDays)) == plate.KindLeftover
}

// feedsUntil reports whether a batch of f cooked on from still feeds c: as a
// leftover within f's keep days or, on a household that cooks on some days
// only, frozen.
func (s *State) feedsUntil(f FoodFacts, from, c plate.CellKey) bool {
	return reaches(f, from, c, s.Settings) || (s.fewDays() && s.Settings.FreezingEnabled && f.Freezable && !c.Date.After(from.Date.AddDate(0, 0, s.Settings.FreezerKeepDays)))
}

// eatAnyway fills c from a batch even if that adds a meat day past the
// limit, when the day's cooking cap leaves nothing else.
func (h *planner) eatAnyway(c plate.CellKey, eaters float64) bool {
	if len(h.s.foodRules) > 0 {
		// What a want asks for gives way before any limit does.
		h.wantsOff = true
		sup, grow := h.supplyFor(c, eaters), false
		if sup == nil && h.s.Settings.BatchCooking {
			sup, grow = h.growable(c), true
		}
		h.wantsOff = false
		if sup != nil {
			h.eat(sup, c, eaters, grow)
			return true
		}
	}
	h.allowMeat = true
	defer func() { h.allowMeat = false }()
	place := func(sup *supply, grow bool) bool {
		h.allowMeat = false
		if h.supplyOverMeat(sup, c) {
			if h.s.wishAt(c) {
				return false // a wish breaks no limit: the meal stays empty
			}
			h.notes = append(h.notes, fmt.Sprintf(h.text(textMeatOver), h.weekday(c.Date), *h.s.Profile.MeatDaysPerWeekMax))
		}
		h.eat(sup, c, eaters, grow)
		return true
	}
	if sup := h.supplyFor(c, eaters); sup != nil {
		return place(sup, false)
	}
	if h.s.Settings.BatchCooking {
		if sup := h.growable(c); sup != nil {
			if h.s.fewDays() {
				sup.keep = h.s.Settings.KeepDays(h.s.Foods[sup.food].KeepDays) // without the side where that keeps shorter
			}
			return place(sup, true)
		}
	}
	return false
}

// supplyOverMeat reports whether eating sup (and its side) on c adds a meat
// day past meat_days_per_week_max (H5): leftovers count as meat days too.
func (h *planner) supplyOverMeat(sup *supply, c plate.CellKey) bool {
	if h.allowMeat && !h.s.fewDays() {
		return false
	}
	if h.overMeat(h.s.Foods[sup.food], c) {
		return true
	}
	return sup.proposed >= 0 && sup.side >= 0 && h.overMeat(h.s.Foods[h.prop.Sessions[sup.side].FoodID], c)
}

// exploreNote names a shortfall of the explore quota: fewer explore recipes
// than asked, filled with never-eaten ones where possible; empty when met.
func (h *planner) exploreNote() string {
	q := h.in.ExploreQuota
	if q <= 0 || h.explorePlaced >= q {
		return ""
	}
	return fmt.Sprintf(h.text(textExploreShortfall), h.explorePlaced, q, h.fillPlaced)
}

// lastOpenOfDay reports whether no open cell of c's date comes after c.
func (h *planner) lastOpenOfDay(c plate.CellKey) bool {
	for _, o := range h.open {
		if dayOf(o.Date) == dayOf(c.Date) && !h.done[idOf(o)] && plate.Before(c, o, h.order) {
			return false
		}
	}
	return true
}

// eaters is the eater count of a date's plates (D16).
func (h *planner) eaters(d time.Time) float64 {
	if n := h.in.EatersByDate[d.Format(time.DateOnly)]; n > 0 {
		return n
	}
	return h.s.Profile.HouseholdPortions
}

// kindAt tells how cell c may eat from sup: fresh, leftover or frozen, or
// false when it may not (before the cook cell, past keep days without
// freezing or of a dish that cannot be frozen, or past the freezer keep days).
func (h *planner) kindAt(sup *supply, c plate.CellKey) (plate.LinkKind, bool) {
	if plate.Before(c, sup.cook.CookCell(), h.order) {
		return "", false
	}
	k := plate.Classify(c, sup.cook, sup.keep)
	if k == plate.KindFrozen && (!h.s.Settings.FreezingEnabled || !h.s.Foods[sup.food].Freezable || c.Date.After(sup.cook.CookDate.AddDate(0, 0, h.s.Settings.FreezerKeepDays))) {
		return "", false
	}
	return k, true
}

// supplyFor picks the session cell c eats from: a fixed one before a
// proposed one, then the most recent cook cell.
func (h *planner) supplyFor(c plate.CellKey, eaters float64) *supply {
	if !h.s.Settings.BatchCooking {
		return nil
	}
	// A replaced plate leaves its batch unless nothing else can feed the cell.
	if best := h.pickSupply(c, eaters, true); best != nil {
		return best
	}
	return h.pickSupply(c, eaters, false)
}

func (h *planner) pickSupply(c plate.CellKey, eaters float64, skipAvoided bool) *supply {
	var best *supply
	var until time.Time
	for _, sup := range h.supplies {
		if skipAvoided && sup.proposed < 0 && h.avoidBatch[sup.food] {
			continue
		}
		if !h.feeds(sup, c, eaters) {
			continue
		}
		// An excluded food (a replaced plate) feeds the cell only as the last
		// resort of eatAnyway: an empty cell (H1) weighs more.
		if h.supplyOverMeat(sup, c) || (h.exclude[sup.food] && !h.allowMeat) {
			continue
		}
		k, _ := h.kindAt(sup, c)
		if u := h.s.until(h.s.Foods[sup.food], sup.cook, k); best == nil || (best.proposed >= 0 && sup.proposed < 0) ||
			(best.proposed >= 0) == (sup.proposed >= 0) && h.s.eatFirst(sup.cook, best.cook, u, until) {
			best, until = sup, u
		}
	}
	return best
}

// feeds reports whether c may eat from sup as a later meal of its batch, with
// enough portions left for eaters.
func (h *planner) feeds(sup *supply, c plate.CellKey, eaters float64) bool {
	k, ok := h.kindAt(sup, c)
	if !ok || k == plate.KindFresh || !h.supplySuits(sup, c) {
		return false
	}
	room := sup.free
	if k == plate.KindFrozen {
		room = sup.frozen
	}
	return room+epsilon >= eaters
}

// cookRepeats reports whether the main a cook on c would pick is a dish the
// plan already cooks or one eaten within the days the library can keep its
// mains apart for (H8, keptDays).
func (h *planner) cookRepeats(c plate.CellKey) bool {
	id, ok := h.pickMain(c)
	return ok && !h.again[id] && (h.usedDish[h.s.dish(id)] > 0 || h.recent(id, c.Date, h.keptDays()))
}

// keptDays is how many days the library can keep its mains apart for when
// the plan cooks one more (h8's keptDays; the variety weeks unless the
// library is small). The plan's later cooks can only shorten it.
func (h *planner) keptDays() int {
	cooks := 1
	for _, ss := range h.prop.Sessions {
		if f := h.s.Foods[ss.FoodID]; f.Composed() && varietyRole(f.Role) && f.Role != food.RoleStandalone && h.s.Window.Contains(ss.CookDate) {
			cooks++
		}
	}
	days, ok := h.kept[cooks]
	if !ok {
		days = h.x.keptDays(7*h.s.Settings.VarietyWeeks, cooks)
		h.kept[cooks] = days
	}
	return days
}

// growable is the most recent proposed session c could eat from as a
// leftover once it cooks more: the way to fill a cell on a day that may not
// cook again.
func (h *planner) growable(c plate.CellKey) *supply { return h.growableBatch(c, false) }

// growableBatch is growable, with once without the batches whose dish c's day
// already holds as often as S12 allows.
//
// On a household that cooks on some days only the last resort of eatAnyway
// also takes a batch whose side does not keep until c (c eats the dish alone)
// or that c eats frozen, and of several the one whose dish the week holds the
// fewest times.
func (h *planner) growableBatch(c plate.CellKey, once bool) *supply {
	var best *supply
	last, meals := h.allowMeat && h.s.fewDays() && h.x.mealOf(c.SlotID) == mealFull, 0
	for _, sup := range h.supplies {
		if last {
			if f := h.s.Foods[sup.food]; sup.proposed < 0 || !h.supplySuits(sup, c) || plate.Before(c, sup.cook.CookCell(), h.order) || !h.s.feedsUntil(f, sup.cook.CookCell(), c) || h.supplyOverMeat(sup, c) || h.exclude[sup.food] {
				continue
			}
			if n := h.dishMeals(h.s.mealDish(sup.food)); best == nil || n < meals || (n == meals && plate.Before(best.cook.CookCell(), sup.cook.CookCell(), h.order)) {
				best, meals = sup, n
			}
			continue
		}
		if sup.proposed < 0 || !h.supplySuits(sup, c) {
			continue
		}
		if k, ok := h.kindAt(sup, c); !ok || k != plate.KindLeftover || h.supplyOverMeat(sup, c) || h.supplyAtDishCap(sup, c) || h.supplyAtFishCap(sup) || h.exclude[sup.food] || (once && h.dayFull(sup.food, c)) {
			continue
		}
		if best == nil || plate.Before(best.cook.CookCell(), sup.cook.CookCell(), h.order) {
			best = sup
		}
	}
	return best
}

// batchReaches reports whether a batch of the plan could feed the breakfast or
// snack c with a lunch or dinner dish.
func (h *planner) batchReaches(c plate.CellKey, eaters float64) bool {
	h.relaxLight = true
	defer func() { h.relaxLight = false }()
	return h.supplyFor(c, eaters) != nil || (h.s.Settings.BatchCooking && h.growable(c) != nil)
}

// supplySuits reports whether the dish of sup is a meal for cell c: a lunch or
// dinner takes a main, never a standalone recipe (a batch of oats), and a
// light cell takes a standalone recipe of the plan before the leftover of a
// main while the library has one to cook (a breakfast is not last night's
// dinner), unless the last-resort fill of eatAnyway is at work.
func (h *planner) supplySuits(sup *supply, c plate.CellKey) bool {
	role := h.s.Foods[sup.food].Role
	if f := h.s.Foods[sup.food]; h.s.refusesAt(f, c) || (!h.allowMeat && !h.wantsOff && h.wantsElse(c, f)) {
		return false
	}
	if h.x.mealOf(c.SlotID) == mealFull {
		return isMain(role, mealFull)
	}
	if sup.proposed < 0 && role != food.RoleStandalone && (h.s.someDays() || len(h.s.NoBatch) > 0) && h.hasLightRecipe(c) {
		return false // a batch of the week before is cooked for lunches and dinners (carryAhead)
	}
	return role == food.RoleStandalone || sup.proposed < 0 || h.allowMeat || h.relaxLight || !h.hasLightRecipe(c)
}

// lightAhead fills the light cell c (breakfast) with a standalone recipe
// without a cooking time of its own: it eats a standalone batch that can grow,
// else a new batch of one is cooked at the latest cooking time of the plan
// before c that still reaches c within its keep days (oats the evening
// before, beside the dinner). Without such a time it fills nothing and the
// cell takes the usual way.
func (h *planner) lightAhead(c plate.CellKey, eaters float64) bool {
	if !h.s.Settings.BatchCooking || h.x.mealOf(c.SlotID) != mealLight || h.x.routine(c) || !h.hasLightRecipe(c) {
		return false
	}
	if sup := h.growableBatch(c, true); sup != nil {
		h.eat(sup, c, eaters, true)
		return true
	}
	// A batch whose dish the day holds already comes after another recipe
	// cooked ahead that keeps its day within the kitchen minutes.
	again := h.growable(c)
	repeat := func() bool {
		if again != nil {
			h.eat(again, c, eaters, true)
		}
		return again != nil
	}
	h.aheadPick = true
	id, ok := h.pickMain(c)
	h.aheadPick = false
	if !ok || h.s.Foods[id].Role != food.RoleStandalone {
		return repeat()
	}
	f := h.s.Foods[id]
	at, fits := h.aheadAt(f, c)
	if at == nil || (again != nil && (!fits || h.dayFull(id, c))) {
		return repeat()
	}
	cook := plate.CookSession{FoodID: id, CookDate: at.CookDate, CookSlotID: at.CookSlotID}
	ps := ProposedSession{Key: fmt.Sprintf("s%d", len(h.prop.Sessions)+1), FoodID: id, CookDate: cook.CookDate, CookSlotID: cook.CookSlotID, Portions: eaters, Reason: h.recipeReason(f)}
	h.prop.Sessions = append(h.prop.Sessions, ps)
	h.supplies = append(h.supplies, &supply{proposed: len(h.prop.Sessions) - 1, side: -1, sideFrac: 1, mainFrac: 1, food: id, cook: cook, keep: h.s.Settings.KeepDays(f.KeepDays)})
	h.used[id]++
	h.usedDish[h.s.dish(id)]++
	h.cooks++
	h.place(ProposedPlate{
		Date: c.Date, SlotID: c.SlotID, Eaters: eaters, Reason: h.leftoverReason(cook.CookDate),
		Components: []ProposedComponent{{FoodID: id, Portions: 1, SessionKey: ps.Key}},
	}, "cook_ahead_light")
	return true
}

// aheadAt is the cooking time of the plan where f is cooked ahead for the
// light cell c: the latest one before c that reaches c within f's keep days
// and whose day stays within its kitchen minutes (fits), else the latest. A
// meal made without heat that takes no cooking time in the walk's count
// (coldFill, set by cook) is no place to cook beside: the cook ahead would be
// one more cooking time of that day.
func (h *planner) aheadAt(f FoodFacts, c plate.CellKey) (at *ProposedSession, fits bool) {
	for i := range h.prop.Sessions {
		ps := h.prop.Sessions[i]
		o := plate.CellKey{Date: ps.CookDate, SlotID: ps.CookSlotID}
		if ps.coldFill || !plate.Before(o, c, h.order) || !reaches(f, o, c, h.s.Settings) || h.x.routine(o) {
			continue
		}
		if ok := !h.overDay(f, o, 0); at == nil || (ok && !fits) ||
			(ok == fits && plate.Before(plate.CellKey{Date: at.CookDate, SlotID: at.CookSlotID}, o, h.order)) {
			at, fits = &h.prop.Sessions[i], ok
		}
	}
	return at, fits
}

// lightCookFree reports whether a cook on the light cell c leaves the day a
// cooking time for its lunch and dinner (or has none left to feed).
func (h *planner) lightCookFree(c plate.CellKey) bool {
	if limit, ok := h.s.cookLimit(c.Date); !ok || len(h.occasions[dayOf(c.Date)])+1 < limit {
		return true
	}
	for _, o := range h.open {
		if dayOf(o.Date) == dayOf(c.Date) && !o.Equal(c) && !h.done[idOf(o)] && h.x.mealOf(o.SlotID) == mealFull {
			return false
		}
	}
	return true
}

// starves reports whether a cook on the light cell c would leave an open
// lunch or dinner of its day empty. Without batch cooking each of them needs a
// cooking time of its own, and so does one that takes no batch (ownCooks). With
// it one cooking time feeds them all, and none is needed where a batch feeds the
// meal: one it may eat or grow (the last resort of eatAnyway included) or one a
// forced cook of the rerun brings (feederFor). A light cell that waited for them (late) starves none.
func (h *planner) starves(c plate.CellKey) bool {
	limit, limited := h.s.cookLimit(c.Date)
	if !limited || h.late[idOf(c)] {
		return false
	}
	left := limit - len(h.occasions[dayOf(c.Date)])
	if !h.occasions[dayOf(c.Date)][idOf(c)] {
		left-- // the cooking time c would take
	}
	if h.s.someDays() {
		// A lunch or dinner the rerun forces to feed the days without
		// cooking (feederFor) needs a cooking time of its own.
		n := 0
		for _, o := range h.open {
			if _, forced := h.forced[idOf(o)]; forced && dayOf(o.Date) == dayOf(c.Date) && !h.done[idOf(o)] && !h.occasions[dayOf(o.Date)][idOf(o)] {
				n++
			}
		}
		if n > 0 && left-n < 0 {
			return true
		}
		left -= n
	}
	if n := h.ownCooks(c); n > 0 {
		if left -= n; left < 0 {
			return true
		}
	}
	was := h.allowMeat
	h.allowMeat = true
	defer func() { h.allowMeat = was }()
	for _, o := range h.open {
		if dayOf(o.Date) != dayOf(c.Date) || o.Equal(c) || h.done[idOf(o)] || h.x.mealOf(o.SlotID) != mealFull {
			continue
		}
		if !h.s.Settings.BatchCooking {
			if left--; left < 0 {
				return true
			}
			continue
		}
		if h.s.NoBatch[o.SlotID] {
			continue // counted above
		}
		if left > 0 || h.supplyFor(o, h.eaters(o.Date)) != nil || h.growable(o) != nil {
			continue
		}
		if _, fed := h.feederFor(o, h.forced, false); !fed {
			return true
		}
	}
	return false
}

// hasLightRecipe reports whether a standalone recipe may be cooked on light
// cell c.
func (h *planner) hasLightRecipe(c plate.CellKey) bool {
	for _, f := range h.s.Foods {
		if f.Role == food.RoleStandalone && h.mainCandidate(f, c) {
			return true
		}
	}
	return false
}

// supplyAtDishCap reports whether growing sup for a lunch or dinner on c
// would make its dish the main of more meals than S8 allows (never while
// eatAnyway fills a cell nothing else can: S8 is soft). Portions a batch
// already has are eaten regardless.
func (h *planner) supplyAtDishCap(sup *supply, c plate.CellKey) bool {
	return !h.allowMeat && h.x.mealOf(c.SlotID) == mealFull && h.dishFull(sup.food)
}

// supplyAtFishCap reports whether growing a fish sup would pass the week's
// fish limit (soft like S8: not while eatAnyway fills a cell nothing else can).
func (h *planner) supplyAtFishCap(sup *supply) bool {
	return !h.allowMeat && h.s.Foods[sup.food].Groups.FishG >= minMealG && h.dgeState().fishMeals >= DGEFishMaxMeals
}

// eat places a plate on c eating from sup (and its side); grow cooks the
// portions it needs first.
func (h *planner) eat(sup *supply, c plate.CellKey, eaters float64, grow bool) {
	k, _ := h.kindAt(sup, c)
	side, mainFrac := sup.side, sup.mainFrac
	if side >= 0 && ((k == plate.KindLeftover && plate.Classify(c, sup.cook, sup.sideKeep) != k) ||
		(k == plate.KindFrozen && !h.s.Foods[h.prop.Sessions[side].FoodID].Freezable) || h.s.barredAt(h.s.Foods[h.prop.Sessions[side].FoodID], c)) {
		side, mainFrac = -1, 1 // a run may outlast the side, a rule bar it
	}
	switch {
	case grow:
		h.prop.Sessions[sup.proposed].Portions += eaters * mainFrac
		if side >= 0 {
			h.prop.Sessions[side].Portions += eaters * sup.sideFrac
		}
		if k == plate.KindFrozen {
			h.prop.Sessions[sup.proposed].FrozenPortions += eaters * mainFrac
			if side >= 0 {
				h.prop.Sessions[side].FrozenPortions += eaters * sup.sideFrac
			}
		}
	case k == plate.KindFrozen:
		sup.frozen -= eaters
	default:
		sup.free -= eaters
	}
	pp := ProposedPlate{Date: c.Date, SlotID: c.SlotID, Eaters: eaters, Reason: h.leftoverReason(sup.cook.CookDate)}
	code := "leftover_fixed_batch"
	switch {
	case grow:
		code = "leftover_grown_batch"
	case k == plate.KindFrozen:
		code = "frozen_portion"
	case sup.proposed >= 0:
		code = "leftover_proposed_batch"
	}
	if sup.proposed >= 0 {
		pp.Components = append(pp.Components, ProposedComponent{FoodID: sup.food, Portions: mainFrac, SessionKey: h.prop.Sessions[sup.proposed].Key})
		if side >= 0 {
			ss := h.prop.Sessions[side]
			pp.Components = append(pp.Components, ProposedComponent{FoodID: ss.FoodID, Portions: sup.sideFrac, SessionKey: ss.Key})
		}
	} else {
		pp.Components = append(pp.Components, ProposedComponent{FoodID: sup.food, Portions: 1, SessionID: sup.id})
	}
	h.place(pp, code)
}

func (h *planner) place(pp ProposedPlate, code string) {
	h.logChoice(pp, code)
	h.done[idOf(plate.CellKey{Date: pp.Date, SlotID: pp.SlotID})] = true
	for _, pc := range pp.Components {
		if h.s.Foods[pc.FoodID].DietClass == diet.Omnivore && h.s.Window.Contains(pp.Date) {
			h.meatDays[dayOf(pp.Date)] = true
		}
	}
	h.prop.Plates = append(h.prop.Plates, pp)
	h.expose(pp)
}

// pickNew is pickMain, at a meal of noRepeat without the dishes that come again
// too soon.
func (h *planner) pickNew(c plate.CellKey) (id int64, ok bool) {
	if !h.in.noRepeat[idOf(c)] {
		return h.pickMain(c)
	}
	exclude := h.exclude
	defer func() { h.exclude = exclude }()
	h.exclude = maps.Clone(exclude)
	for id, ok = h.pickMain(c); ok && h.repeatsMore(id, c); id, ok = h.pickMain(c) {
		h.exclude[id] = true
	}
	return id, ok
}

// cook starts a session (plus a side for a main) on c and places the plates
// it covers.
func (h *planner) cook(c plate.CellKey) error {
	main, ok := h.pickNew(c)
	// Rules that leave no dish are told of the finished plan (foodRuleNotes).
	ruled := false
	if !ok && len(h.s.foodRules) > 0 {
		ruled = len(newIndex(Merge(h.s, h.in.Target, h.prop), h.in.Target).emptiedBy(c)) > 0
	}
	if !ok && (ruled || h.in.noRepeat[idOf(c)]) && h.s.Settings.BatchCooking && h.eatAnyway(c, h.eaters(c.Date)) {
		return nil
	}
	if !ok && hasRecipes(h.s) {
		// No recipe can be cooked here (a library of standalone recipes, a
		// diet that rules the mains out, or every recipe over the slot's
		// time allowance, GATE-2): the library has recipes, so the plan is
		// not refused; the cell stays empty and the checker reports it (H1).
		// A day too short for every recipe is fed like one that may not cook:
		// by a batch that can grow, else by the rerun's (feederFor).
		if h.s.Settings.BatchCooking && h.onlyTimeBlocks(c) > 0 {
			if h.eatAnyway(c, h.eaters(c.Date)) {
				return nil
			}
			h.stranded = append(h.stranded, c)
		}
		day, meal := h.weekday(c.Date), slotWord(h.s, c.SlotID, h.lang())
		switch mins := h.onlyTimeBlocks(c); {
		case ruled:
		case mins > 0:
			h.notes = append(h.notes, fmt.Sprintf(h.text(textNoRecipeTime), day, meal, mins))
		case h.x.mealOf(c.SlotID) != mealFull:
			h.notes = append(h.notes, fmt.Sprintf(h.text(textNoRecipe), day, meal))
		default:
			h.notes = append(h.notes, fmt.Sprintf(h.text(textNoMain), day, meal))
		}
		h.choices = append(h.choices, heuristicChoice{Date: c.Date.Format(time.DateOnly), SlotID: c.SlotID, Reason: "left_empty_no_main"})
		return nil
	}
	if !ok {
		return fmt.Errorf("%w: no recipe for %s", domain.ErrNotEnoughRecipes, c.Date.Format(time.DateOnly))
	}
	f := h.s.Foods[main]
	keep := h.s.Settings.KeepDays(f.KeepDays)
	mainKeep, sideKeep, freezable := keep, keep, f.Freezable
	side, sideFrac, mainFrac := int64(0), 1.0, 1.0
	if f.Role == food.RoleMain {
		if id, frac, mf, ok := h.sideFor(c, f); ok {
			side, sideFrac, mainFrac = id, frac, mf
			sf := h.s.Foods[side]
			sideKeep = h.s.Settings.KeepDays(sf.KeepDays)
			keep = min(keep, sideKeep)
			freezable = freezable && sf.Freezable
		}
	}
	cook := plate.CookSession{FoodID: main, CookDate: c.Date, CookSlotID: c.SlotID}
	omni := f.DietClass == diet.Omnivore || (side != 0 && h.s.Foods[side].DietClass == diet.Omnivore)
	cover := h.cover(c, cook, keep, freezable, f.ReferencePortions, omni)
	if len(cover) > 1 && slices.ContainsFunc(cover, func(cc covered) bool { return cc.run }) {
		keep = mainKeep
	}
	// A meal of a run that outlasts the side eats the dish without it.
	bare := func(cc covered) bool {
		if side == 0 || h.s.barredAt(h.s.Foods[side], cc.cell) {
			return true
		}
		if cc.frozen {
			return !h.s.Foods[side].Freezable
		}
		return cc.cell.Date.After(c.Date.AddDate(0, 0, sideKeep))
	}

	reason := h.recipeReason(f)
	// A cook made without heat takes no cooking time. While the generation
	// counts such cooks (State.coldCounts) only the one made to fill a meal
	// (cookCold) is free, here and in the check. The session says so
	// (coldFill): what the walk counts and what the check counts are one.
	free := f.NoHeat && (side == 0 || h.s.Foods[side].NoHeat) && (h.coldOnly || !h.s.coldCounts)
	ps := ProposedSession{Key: fmt.Sprintf("s%d", len(h.prop.Sessions)+1), FoodID: main, CookDate: c.Date, CookSlotID: c.SlotID, Reason: reason, coldFill: free}
	sidePortions, sideFrozen := 0.0, 0.0
	for i := range cover {
		cc := &cover[i]
		cc.main = mainFrac
		if cc.bare = bare(*cc); cc.bare {
			cc.main = 1
		} else {
			sidePortions += cc.eaters * sideFrac
		}
		ps.Portions += cc.eaters * cc.main
		if cc.frozen {
			ps.FrozenPortions += cc.eaters * cc.main
			if !cc.bare {
				sideFrozen += cc.eaters * sideFrac
			}
		}
	}
	h.prop.Sessions = append(h.prop.Sessions, ps)
	sup := &supply{proposed: len(h.prop.Sessions) - 1, side: -1, sideFrac: 1, mainFrac: mainFrac, food: main, cook: cook, keep: keep, sideKeep: sideKeep}
	if side != 0 {
		ss := ps
		ss.Key = fmt.Sprintf("s%d", len(h.prop.Sessions)+1)
		ss.FoodID = side
		ss.Reason = h.recipeReason(h.s.Foods[side])
		ss.Portions, ss.FrozenPortions = sidePortions, sideFrozen
		h.prop.Sessions = append(h.prop.Sessions, ss)
		sup.side, sup.sideFrac = len(h.prop.Sessions)-1, sideFrac
		h.used[side]++
		h.usedDish[h.s.dish(side)]++
	}
	h.supplies = append(h.supplies, sup)
	h.used[main]++
	h.usedDish[h.s.dish(main)]++
	h.cooks++
	if f.Theme {
		h.themeCooks++
	}
	switch {
	case f.Explore():
		h.explorePlaced++
	case f.LastEaten == nil && h.in.ExploreQuota > h.explorePlaced+h.fillPlaced:
		h.fillPlaced++
	}
	if !free {
		h.addOccasion(c)
	}
	for _, cc := range cover {
		pp := ProposedPlate{Date: cc.cell.Date, SlotID: cc.cell.SlotID, Eaters: cc.eaters, Reason: reason}
		if !cc.cell.Equal(c) {
			pp.Reason = h.leftoverReason(c.Date)
		}
		pp.Components = append(pp.Components, ProposedComponent{FoodID: main, Portions: cc.main, SessionKey: ps.Key})
		if sup.side >= 0 && !cc.bare {
			pp.Components = append(pp.Components, ProposedComponent{FoodID: side, Portions: sideFrac, SessionKey: h.prop.Sessions[sup.side].Key})
		}
		code := "cook_new"
		if !cc.cell.Equal(c) {
			code = "leftover_of_new_batch"
		}
		h.place(pp, code)
	}
	return nil
}

// cookCold cooks on c a recipe that is made without heat, with no side or one
// made without heat too, so c's day needs no cooking time for it. It reports
// false when no such recipe may be the meal of c. A batch of it is made once
// and eaten as leftovers like any other (cover).
//
// A recipe whose cook does not repeat a dish against the variety rule (H8)
// comes first. When every one repeats, the first walk cooks the best of them
// all the same: a week with more such meals than the library has recipes for
// relaxes the rule, which only the finished plan shows (coldRepeatOpen). The
// strict walk leaves the meal empty instead, as it was before: the passes
// after the walk could only replace the dish by one that needs the cooking
// time the day does not have.
//
// A breakfast or snack takes a breakfast recipe (standalone) that way before
// it takes a main made without heat, also one that comes again: the mains are
// what a lunch or dinner without a cooking time is made from.
func (h *planner) cookCold(c plate.CellKey) (bool, error) {
	h.coldOnly = true
	defer func() { h.coldOnly, h.coldLight, h.coldSkip = false, false, nil }()
	if h.x.mealOf(c.SlotID) == mealLight {
		h.coldLight = true
		if ok, err := h.coldPick(c); ok || err != nil {
			return ok, err
		}
		h.coldLight, h.coldSkip = false, nil
	}
	return h.coldPick(c)
}

// lastCold reports whether one recipe made without heat is left that the
// variety rule allows for the breakfast or snack c: the next week's meals no
// batch reaches need it.
func (h *planner) lastCold(c plate.CellKey) bool {
	n := 0
	for _, f := range h.s.Foods {
		n += b2i(f.NoHeat && f.Role == food.RoleStandalone && h.mainCandidate(f, c) &&
			h.usedDish[h.s.dish(f.ID)] == 0 && !h.recent(f.ID, c.Date, 7*h.s.Settings.VarietyWeeks))
	}
	return n == 1
}

// coldPick is cookCold over the recipes coldOnly and coldLight leave.
func (h *planner) coldPick(c plate.CellKey) (bool, error) {
	for first := true; ; first = false {
		id, ok := h.pickMain(c)
		if !ok {
			if first || h.in.coldStrict || h.in.coldBan[idOf(c)] {
				return false, nil
			}
			h.coldSkip = nil
			if id, ok = h.pickMain(c); ok {
				if h.coldRepeated == nil {
					h.coldRepeated = map[int64]bool{}
				}
				h.coldRepeated[id] = true
			}
			return true, h.cook(c)
		}
		if !h.repeatsMore(id, c) {
			return true, h.cook(c)
		}
		if h.coldSkip == nil {
			h.coldSkip = map[int64]bool{}
		}
		h.coldSkip[id] = true
	}
}

// repeatsMore reports whether the dish cooked on c breaks the variety rule (H8)
// where the plan without it does not.
func (h *planner) repeatsMore(id int64, c plate.CellKey) bool {
	repeats := func(p Proposal) int {
		return len(violationsOf(savedIssues(newIndex(Merge(h.s, h.in.Target, p), h.in.Target).h8())))
	}
	trial := cloneProposal(h.prop)
	trial.Sessions = append(trial.Sessions, ProposedSession{Key: "cold", FoodID: id, CookDate: c.Date, CookSlotID: c.SlotID, Portions: h.eaters(c.Date)})
	trial.Plates = append(trial.Plates, ProposedPlate{Date: c.Date, SlotID: c.SlotID, Eaters: h.eaters(c.Date), Components: []ProposedComponent{{FoodID: id, Portions: 1, SessionKey: "cold"}}})
	return repeats(trial) > repeats(h.prop)
}

// coldWalks is how many times the walk runs again with single meals kept from
// repeating a dish made without heat, before it runs once without such
// repeats: a generation walks at most coldWalks+2 times.
const coldWalks = 2

// coldRepeatOpen are the cook cells where prop breaks the variety rule with a
// recipe cookCold cooked although it repeats a dish.
func (h *planner) coldRepeatOpen(prop Proposal) []cellID {
	if len(h.coldRepeated) == 0 {
		return nil
	}
	var out []cellID
	for _, is := range violationsOf(savedIssues(newIndex(Merge(h.s, h.in.Target, prop), h.in.Target).h8())) {
		id, _ := is.Params["food_id"].(int64)
		day, err := time.Parse(time.DateOnly, is.Date)
		if !h.coldRepeated[id] || err != nil || is.SlotID == nil {
			continue
		}
		out = append(out, idOf(plate.CellKey{Date: day, SlotID: *is.SlotID}))
	}
	return out
}

// cookDays is the number of the window's days with a cooking time so far.
func (h *planner) cookDays() int {
	n := 0
	for _, d := range h.s.Window.Days() {
		if len(h.occasions[dayOf(d)]) > 0 {
			n++
		}
	}
	return n
}

func (h *planner) addOccasion(c plate.CellKey) {
	if h.x.routine(c) {
		return
	}
	d := dayOf(c.Date)
	if h.occasions[d] == nil {
		h.occasions[d] = map[cellID]bool{}
	}
	h.occasions[d][idOf(c)] = true
}

type covered struct {
	cell   plate.CellKey
	eaters float64
	frozen bool
	// run marks a meal of the run the cook starts (runAt); bare is one the side
	// does not keep for, main the portion of the main it eats.
	run, bare bool
	main      float64
}

// cover is the cells a new session on c feeds: c, then (with batch cooking)
// the next open cells within keep days, or past them as frozen portions
// when freezing is on and the recipe freezable, until the recipe's
// reference portions are reached.
//
// A batch with an omnivore recipe skips cells whose day would be a new meat
// day past meat_days_per_week_max (H5).
func (h *planner) cover(c plate.CellKey, cook plate.CookSession, keep int, freezable bool, ref float64, omni bool) []covered {
	out := []covered{{cell: c, eaters: h.eaters(c.Date)}}
	if !h.s.Settings.BatchCooking {
		return out
	}
	total := out[0].eaters
	run := h.coverRun(c, cook.FoodID)
	for _, cc := range run {
		if !cc.cell.Equal(c) {
			out = append(out, cc)
			total += cc.eaters
		}
	}
	useBy := cook.CookDate.AddDate(0, 0, keep)
	freezeBy := cook.CookDate.AddDate(0, 0, h.s.Settings.FreezerKeepDays)
	meat := maps.Clone(h.meatDaysAt(h.s.Foods[cook.FoodID], c))
	if omni && h.s.Window.Contains(c.Date) {
		meat[dayOf(c.Date)] = true
	}
	for _, cc := range run {
		if omni && h.s.Window.Contains(cc.cell.Date) {
			meat[dayOf(cc.cell.Date)] = true
		}
	}
	limit := h.s.Profile.MeatDaysPerWeekMax
	// S8: the batch stops growing once its dish is the main of as many
	// lunches and dinners as the setting allows.
	dishes := h.dishMeals(cook.FoodID)
	if h.x.mealOf(c.SlotID) == mealFull && (h.s.runDays(c.SlotID) == 0 || len(run) < 2) {
		dishes++
	}
	// A fish batch stops growing at the week's fish limit (at least the cook's
	// own meal): it is soft, so the next cell takes another main instead.
	fishLeft := math.MaxInt
	if h.s.Foods[cook.FoodID].Groups.FishG >= minMealG {
		fishLeft = max(1, DGEFishMaxMeals-h.dgeState().fishMeals)
	}
	for _, o := range h.open {
		if total+epsilon >= ref || len(out) >= fishLeft {
			break
		}
		if h.done[idOf(o)] || !plate.Before(c, o, h.order) || h.isForced(o) || h.s.runDays(o.SlotID) > 0 {
			continue // a slot with a run has its own meals above (coverRun)
		}
		full := h.x.mealOf(o.SlotID) == mealFull
		if full && !isMain(h.s.Foods[cook.FoodID].Role, mealFull) {
			continue // a standalone recipe is no lunch or dinner
		}
		if h.s.refusesAt(h.s.Foods[cook.FoodID], o) || h.wantsElse(o, h.s.Foods[cook.FoodID]) {
			continue
		}
		if !full && h.s.Foods[cook.FoodID].Role != food.RoleStandalone && h.hasLightRecipe(o) {
			continue // a breakfast takes the standalone recipe, not last night's dinner
		}
		if full && dishes >= h.s.Settings.MaxDishMeals() {
			continue
		}
		if h.spreadsPast(cook, c, o, out) {
			continue
		}
		if omni && limit != nil && h.s.Window.Contains(o.Date) && !meat[dayOf(o.Date)] {
			if len(meat)+1 > *limit {
				continue
			}
			meat[dayOf(o.Date)] = true
		}
		frozen := o.Date.After(useBy)
		if frozen && (!h.s.Settings.FreezingEnabled || !freezable || o.Date.After(freezeBy)) {
			break
		}
		n := h.eaters(o.Date)
		out = append(out, covered{cell: o, eaters: n, frozen: frozen})
		total += n
		if full {
			dishes++
		}
	}
	return out
}

// candidate is a recipe's rank for a cook cell: lower keys first.
type candidate struct {
	id   int64
	keys []float64
}

// pickMain ranks the recipes that may be cooked as a meal on c (spec §6.7
// step 2, D17): not yet in the proposal, not eaten within variety weeks
// (H8), not replaced, complete nutrition (a day with unknown kcal is never
// lifted), an explore recipe (newest first) while the explore
// quota is open, then never-eaten ones to fill a shortfall; never-eaten
// recipes last otherwise; known diet class, the week theme's turn (THEME-3:
// a recipe that fits it while the theme is under half of the cook sessions,
// one that does not otherwise), staples (THEME-1), fewest monotony caps passed
// (TASTE-9), best taste score (TASTE, soft: learned items never exclude), a
// main that can fill its meals (mainReach, PL7), least recently eaten, favorite, liked, closest to the meal's kcal share,
// food id. Diet-incompatible recipes never
// qualify; one that adds a meat day past the limit only when nothing else
// does. A recipe a routine plate eats is never picked, and mains come before
// standalone and role-less recipes among equals (a breakfast recipe is not a
// lunch).
func (h *planner) pickMain(c plate.CellKey) (int64, bool) {
	span := 7 * h.s.Settings.VarietyWeeks
	keptSpan := h.keptDays()
	share := h.kcalShare(c)
	light := h.s.lightMeal(c.Date, c.SlotID) || h.s.lightDay(c.Date)
	// A light slot (breakfast) takes a standalone recipe before a main.
	lightFirst := h.x.mealOf(c.SlotID) == mealLight && (h.aheadPick || h.coldOnly || h.lightCookFree(c))
	// A light cell cooking on a cooking time the day's lunch and dinner need
	// cooks their main: a breakfast batch would feed neither. A recipe made
	// without heat takes no cooking time from them.
	shared := h.x.mealOf(c.SlotID) == mealLight && !h.aheadPick && !h.coldOnly && h.s.Settings.BatchCooking && h.starves(c)
	var cands []candidate
	dge := h.dgeState()
	expo := h.exposureAt(c)
	runSlot, runs := h.runAt(c)
	runProtein := h.s.runProteinPerKcal()
	wantTheme := h.wantTheme()
	reach := h.mainReach(c)
	// KIT-1: a cook that takes its day over the kitchen minutes comes after
	// every cook that does not. The day is c's, with what its later meals
	// still need (reserveFor); a recipe cooked ahead counts on the day it is
	// cooked.
	reserve := h.reserveFor(c)
	overDay := func(f FoodFacts) bool { return h.overDay(f, c, reserve) }
	wantRank := h.wantRank(c)
	if h.aheadPick {
		overDay = func(f FoodFacts) bool {
			at, fits := h.aheadAt(f, c)
			return at != nil && !fits
		}
	}
	for _, f := range h.s.Foods {
		if !h.mainCandidate(f, c) || (!h.s.fewDays() && !h.reachesForced(f, c)) || (h.coldOnly && (!f.NoHeat || h.coldSkip[f.ID] || (h.coldLight && f.Role != food.RoleStandalone))) {
			continue
		}
		if shared && !isMain(f.Role, mealFull) {
			continue
		}
		isNew := f.LastEaten == nil
		newKey, exploreOrder := b2f(isNew), 0.0
		if h.in.ExploreQuota > h.explorePlaced+h.fillPlaced {
			// Explore recipes first, newest food id (latest accept) first,
			// then never-eaten fillers, then the rest.
			switch {
			case f.Explore():
				newKey, exploreOrder = 0, -float64(f.ID)
			case isNew:
				newKey = 1
			default:
				newKey = 2
			}
		}
		// The newest date the dish was eaten or is planned: a library with
		// fewer dishes than the variety weeks need goes through all of them
		// before one comes again.
		last := 0.0
		if f.LastEaten != nil {
			last = float64(f.LastEaten.Unix())
		}
		for _, d := range h.seen[h.s.dish(f.ID)] {
			last = max(last, float64(d.Unix()))
		}
		fit := 0.0
		if share > 0 {
			fit = math.Abs(f.Macros.Kcal - share)
		}
		// A light cell asks for a recipe within its (reduced) share first.
		heavy := light && share > 0 && f.Macros.Kcal > share
		// S8: a dish already at its weekly cap comes only when nothing
		// else qualifies.
		atCap := h.x.mealOf(c.SlotID) == mealFull && h.dishFull(f.ID)
		themeKey := 0.0
		if len(h.s.Themes) > 0 {
			themeKey = b2f(f.Theme != wantTheme)
		}
		tooLight := b2f(f.Macros.Kcal*MaxDishPortions < reach)
		// The dish that lasts for the run of a slot (State.SameDish) comes before
		// what the household likes better, but not one too light or with too
		// little protein for its days: it is on that many of them.
		runWeak, runKey := 0.0, 0.0
		starves, missesDay, missesFed, missesWeek, wantedLater := wantRank(f)
		if runs {
			runWeak = max(tooLight, b2f(f.Macros.Protein < runProtein*f.Macros.Kcal))
			runKey = -float64(len(h.runSpan(f, c, runSlot, h.s.runDays(runSlot))))
		}
		used, kept, recent := float64(h.usedDish[h.s.dish(f.ID)]), b2f(h.recent(f.ID, c.Date, keptSpan)), b2f(h.recent(f.ID, c.Date, span))
		if h.again[f.ID] {
			used, kept, recent = 0, 0, 0
		}
		cands = append(cands, candidate{id: f.ID, keys: []float64{
			// A household that cooks on few days keeps its meat days (H5)
			// before the meal the cook is forced for.
			b2f(h.s.fewDays() && h.isForced(c) && (!h.reachesForced(f, c) || h.overMeat(f, c))), b2f(h.s.tooSlow(f, c)), b2f(overDay(f)), b2f(atCap), b2f(h.overMeat(f, c)), b2f(heavy), b2f(lightFirst && f.Role != food.RoleStandalone), starves, used, kept, missesDay, missesFed, missesWeek, wantedLater, recent, b2f(h.avoid[f.ID]), b2f(!f.NutritionComplete), b2f(f.Role != food.RoleMain), runWeak, runKey,
			newKey, exploreOrder, b2f(!diet.Valid(f.DietClass)), themeKey, b2f(!f.Staple), float64(overMonotony(f, expo)), dge.overFish(f), -tasteKey(f), tooLight, last, b2f(!f.Favorite), math.Round(fit / dgeFitBucket), b2f(h.nearFamily(f, c)), dge.fish(f), dge.legume(f), dge.meat(f), fit,
		}})
	}
	return best(cands)
}

// mainReach is the kcal a main cooked on c must reach at its largest portion
// so that its plates can land in their slot band beside two usual sides (the
// median side recipe): a dish too light for the household's target leaves
// every meal of its batch under the band, whatever the portions do later.
// With batch cooking the batch feeds the household's other full meals too, so
// the highest band counts. 0: no target, no band, or a light meal or day.
func (h *planner) mainReach(c plate.CellKey) float64 {
	if h.x.mealOf(c.SlotID) != mealFull || h.bandExempt(c.Date, c.SlotID) {
		return 0
	}
	accounts := h.x.dayAccounts([]time.Time{c.Date})
	if len(accounts) == 0 || accounts[0].Target <= 0 {
		return 0
	}
	low := 0.0
	for id, b := range h.s.SlotBand {
		if id == c.SlotID || (h.s.Settings.BatchCooking && h.x.mealOf(id) == mealFull && !h.s.NoBatch[id]) {
			lo, _ := accounts[0].bandKcal(b, id)
			low = max(low, lo)
		}
	}
	var sides []float64
	for _, f := range h.s.Foods {
		if f.Composed() && !f.Archived && sideRole(f.Role) && f.Macros.Kcal > 0 {
			sides = append(sides, f.Macros.Kcal)
		}
	}
	if len(sides) == 0 {
		return low
	}
	slices.Sort(sides)
	return low - 2*sides[len(sides)/2]
}

// wantTheme reports whether the next cook session should fit a week theme:
// every one for a whole-week theme, else while at most half of the cook
// sessions so far do, so the window lands at 40-60 % where the library
// supplies (THEME-3).
func (h *planner) wantTheme() bool {
	for _, t := range h.s.Themes {
		if t.WholeWeek {
			return true
		}
	}
	return 2*h.themeCooks <= h.cooks
}

// batchPlates is the number of plates a recipe cooked on c would feed at most:
// its reference portions over the eaters of the day (1 without batch cooking).
// A cheap stand-in for cover, which the candidate loop cannot afford.
func (h *planner) batchPlates(f FoodFacts, c plate.CellKey) int {
	eaters := h.eaters(c.Date)
	if !h.s.Settings.BatchCooking || eaters <= 0 || !h.s.batchFeeds(f) {
		return 1
	}
	return int((f.ReferencePortions + epsilon) / eaters)
}

// overAllowance is the KIT-1 check of one cook alone: whether cooking f on c
// takes longer than the kitchen's time allowance of c's day (KitchenLimit; a
// batch cook day is a recipe for at least 3 plates). Unknown minutes never
// exceed it. The minutes are the ones the
// kitchen counts (State.KitchenMinutes). The planner's own preference counts
// the whole day (overDay); this is GATE-2's test. plates is the
// number of plates the cook would feed.
func (s State) overAllowance(f FoodFacts, c plate.CellKey, plates int) bool {
	m := s.KitchenMinutes(f)
	return m > 0 && s.overAllowanceMin(m, c, plates)
}

// overAllowanceMin is the allowance check for a cook of minutes in c: the
// whole plate's kitchen minutes when it has sides.
func (s State) overAllowanceMin(minutes int, c plate.CellKey, plates int) bool {
	limit := s.KitchenLimit(c.Date, plates)
	return limit > 0 && minutes > limit
}

// slotBlocked is GATE-2: with the Chef on, a recipe over the slot's time
// allowance is ineligible for that slot. Equipment is not stored on recipes
// (the find pipeline checks it at keep), so only time applies here.
func (h *planner) slotBlocked(f FoodFacts, c plate.CellKey) bool {
	return h.s.slotBlocked(f, c, h.batchPlates(f, c))
}

// slotBlocked is the planner-free form of GATE-2: plates as in overAllowance.
func (s State) slotBlocked(f FoodFacts, c plate.CellKey, plates int) bool {
	return s.Settings.ChefOn && s.overAllowance(f, c, plates)
}

// householdPlates is the plates a cook of f feeds at the household's portions
// (1 without batch cooking): batchPlates for code without a planner.
func (s State) householdPlates(f FoodFacts) int {
	if !s.Settings.BatchCooking || s.Profile.HouseholdPortions <= 0 || !s.batchFeeds(f) {
		return 1
	}
	return int((f.ReferencePortions + epsilon) / s.Profile.HouseholdPortions)
}

// batchDayPlates is the plates a session must feed to count as a batch cook
// day (KIT-1).
const batchDayPlates = 3

// pairInPlanner turns the add-on pairing rules on in the planner's own top-ups (tests switch it off
// to measure what it changes).
var pairInPlanner = true

// dgeFitBucket is the kcal width within which the kcal fit counts as equal,
// so the DGE keys decide only between recipes that fit the meal equally
// well: they never trade kcal fit for a food group. It is deliberately
// tight: any wider bucket (tried 2-60 kcal) re-ordered near-ties and
// regressed macro_daily_pct of replan_one_day by about +3 points.
const dgeFitBucket = 1

// dgeState is the DGE weekly food-group standing of the plan so far, for
// the tie-break of pickMain (see groups.go; soft, below kcal and protein).
type dgeState struct {
	needFish, needLegume bool
	meatG                float64
	limitG               float64
	fishMeals            int
}

// dgeState counts what the fixed plates and the recipes cooked so far hold:
// a fish or legume main is wanted while none is planned, and meat is
// estimated as one portion per eater for each of a recipe's reference
// portions (a batch feeds that many cells).
func (h *planner) dgeState() dgeState {
	t := diet.Class(h.s.Profile.DietType)
	d := dgeState{needFish: t == "" || diet.Compatible(diet.Pescetarian, t), needLegume: true, limitG: h.meatLimitG}
	// note takes the groups of one portion eaten (g) and the portions of
	// meat that count against the week.
	note := func(g FoodGroups, meatPortions float64) {
		d.needFish = d.needFish && g.FishG < minMealG
		d.needLegume = d.needLegume && g.LegumeG < minMealG
		d.meatG += g.MeatG * meatPortions
	}
	for _, p := range h.s.Plates {
		if !h.s.Window.Contains(p.Date) {
			continue
		}
		var pg FoodGroups // the sum of the plate: a meal is judged on the plate
		for _, c := range p.Components {
			pg = pg.add(h.s.Foods[c.FoodID].Groups.times(c.Multiplier()))
		}
		note(pg, 1)
		d.fishMeals += int(b2f(pg.FishG >= minMealG))
	}
	for _, id := range slices.Sorted(maps.Keys(h.used)) { // sorted: float sums are order-dependent
		f := h.s.Foods[id]
		note(f.Groups, float64(h.used[id])*f.ReferencePortions)
	}
	// A fish meal is a plate: a batch feeds as many as it has placed plates
	// (a session counts once however many meals it feeds).
	for _, pp := range h.prop.Plates {
		var pg FoodGroups
		for _, c := range pp.Components {
			if c.Portions > 0 {
				pg = pg.add(h.s.Foods[c.FoodID].Groups.times(c.Portions))
			}
		}
		d.fishMeals += int(b2f(pg.FishG >= minMealG))
	}
	return d
}

// fish is 0 for a fish main (a fish meal, see minMealG) while the week has none (1 otherwise).
func (d dgeState) fish(f FoodFacts) float64 { return b2f(!(d.needFish && f.Groups.FishG >= minMealG)) }

// overFish is 1 for a fish main once the week holds DGEFishMaxMeals fish meals
// (a batch counts as the meals it feeds): soft, so a library of fish mains
// only still plans.
func (d dgeState) overFish(f FoodFacts) float64 {
	return b2f(f.Groups.FishG >= minMealG && d.fishMeals >= DGEFishMaxMeals)
}

// legume is 0 for a legume main while the week has none.
func (d dgeState) legume(f FoodFacts) float64 {
	return b2f(!(d.needLegume && f.Groups.LegumeG >= minMealG))
}

// meat is 1 for a recipe that takes the estimated week past the DGE limit
// prorated to the planned days (the guard, guardWeek, trims what is left).
func (d dgeState) meat(f FoodFacts) float64 {
	return b2f(f.Groups.MeatG > 0 && d.meatG+f.Groups.MeatG*f.ReferencePortions > d.limitG)
}

// mainCandidate reports whether f may be cooked as the main of c.
func (h *planner) mainCandidate(f FoodFacts, c plate.CellKey) bool {
	if !f.Composed() || f.Archived || f.Never || !varietyRole(f.Role) || !h.fits(f) || h.routineFoods[f.ID] || h.exclude[f.ID] || h.slotBlocked(f, c) || h.trialTaken(f) || h.s.barredAt(f, c) {
		return false
	}
	return h.mealDish(f, c)
}

// onlyTimeBlocks is the cooking time in minutes the cell allows when a
// recipe would be cooked on c but for its time (GATE-2, Chef on), else 0:
// the note then says why the meal stays empty. When recipes meet different
// allowances (a batch of 3 plates gets the weekend one) the smallest is
// named, so the note does not depend on the order of the foods.
func (h *planner) onlyTimeBlocks(c plate.CellKey) int {
	if !h.s.Settings.ChefOn {
		return 0
	}
	best := 0
	for _, f := range h.s.Foods {
		if !f.Composed() || f.Archived || f.Never || !varietyRole(f.Role) || !h.fits(f) || h.routineFoods[f.ID] || h.exclude[f.ID] || h.trialTaken(f) || h.s.barredAt(f, c) || !h.mealDish(f, c) {
			continue
		}
		if !h.slotBlocked(f, c) {
			continue
		}
		limit := h.s.KitchenLimit(c.Date, h.batchPlates(f, c))
		if limit > 0 && (best == 0 || limit < best) {
			best = limit
		}
	}
	return best
}

// trialTaken reports whether f is on trial and already cooked in a session
// of the window, by this run or before it (NEW-1).
func (h *planner) trialTaken(f FoodFacts) bool {
	return h.s.Settings.ChefOn && f.Trial && (h.used[f.ID] > 0 || h.s.TrialCooked(f.ID))
}

func (h *planner) isForced(c plate.CellKey) bool {
	_, ok := h.forced[idOf(c)]
	return ok
}

// reachesForced is false for a recipe too short-lived to feed the stranded
// cell a forced cook on c is for; true when c is not forced.
func (h *planner) reachesForced(f FoodFacts, c plate.CellKey) bool {
	target, ok := h.forced[idOf(c)]
	if slices.ContainsFunc(h.in.before, func(b dayBefore) bool { return b.cook.Equal(c) && !b.foods[f.ID] }) {
		return false
	}
	if ok && h.s.fewDays() && h.x.mealOf(target.SlotID) == mealFull && !h.mayFeed(f, target) {
		return false
	}
	return !ok || (h.s.feedsUntil(f, c, target) && !h.s.barredAt(f, target))
}

// mayFeed reports whether the main f may feed the lunch or dinner c and those of
// the next week before it, on their meat days too (State.meatOver).
func (h *planner) mayFeed(f FoodFacts, c plate.CellKey) bool {
	return isMain(f.Role, mealFull) && !h.s.meatOver(f.ID, dayOf(c.Date)-dayOf(h.s.Window.End))
}

// pickSide ranks the side recipes for main (beside the plate's others)
// cooked on c: of role when given (a swap keeps veg veg and starch starch
// unless none exists), within the meat limit, not replaced, with plate fit on
// not served on another plate of the day (sideToday), used least in the
// proposal (the week's side rotation), then with plate fit on: no clash
// with the plate, the least plate fat above the week's range (excessFat),
// the side whose kcal come closest to what the plate lacks to its share (in
// sideKcalBucket steps), the fewest raised gaps (PLATE-4, PLATE-5), the best
// taste score, then as pickMain. The swapped-out food, a side the household would rather not
// get (State.RatherNot: the plate goes without a side instead; addSide may
// still add one for nutrition) and, with plate fit on, the proposal's
// excluded foods are no candidate, nor is the main or a food the plate
// already holds (no plate carries the same food twice).
func (h *planner) pickSide(c plate.CellKey, main int64, others []int64, exclude int64, role food.Role) (int64, bool) {
	return h.pickSideWithin(c, main, others, exclude, role, 0)
}

// sideOverShare is how far past its share of the day a plate with a fresh
// side may go (a meal is never exactly on its share; the day passes round it).
const sideOverShare = 1.1

// mainFloorFrac is the portion of a main on a shared batch that fitMealsToBands
// may shrink it to (wayPortionShared).
const mainFloorFrac = 0.75

// sideFloorFrac is the half portion of a side that sideFor adds beside a main
// at its floor.
const sideFloorFrac = 0.5

// sideFor is the side a freshly cooked main takes, the portion of it and the
// portion of the main each plate eats: a side that fits the plate's share of
// the day (S10) at one portion, else the best side at three quarters or half a
// portion. A vegetable that fits neither comes at half a portion beside the
// main at its floor portion (mainFloorFrac) while the two stay within the
// slot's band (plus sideOverShare): a plate with vegetables and a smaller main
// beats one without, except where the user asked for a hearty meal or day. A
// light meal keeps to its share exactly. Without a kcal
// target the best side comes whole.
func (h *planner) sideFor(c plate.CellKey, main FoodFacts) (id int64, sideFrac, mainFrac float64, ok bool) {
	h.sideInMinutes = true
	defer func() { h.sideInMinutes = false }()
	share := h.kcalShare(c)
	limit := share * sideOverShare
	if h.s.lightMeal(c.Date, c.SlotID) {
		limit = share
	}
	if share <= 0 {
		id, ok := h.pickSide(c, main.ID, nil, 0, "")
		return id, 1, 1, ok
	}
	room := limit - main.Macros.Kcal
	if room > 0 {
		if id, ok := h.pickSideWithin(c, main.ID, nil, 0, "", room); ok {
			return id, 1, 1, true
		}
	}
	id, ok = h.pickSide(c, main.ID, nil, 0, "")
	if !ok {
		return 0, 0, 0, false
	}
	side := h.s.Foods[id]
	for _, frac := range []float64{0.75, 0.5} {
		if side.Macros.Kcal*frac <= room {
			return id, frac, 1, true
		}
	}
	if b, has := h.s.SlotBand[c.SlotID]; has && side.Role == food.RoleSideVeg && !h.s.lightMeal(c.Date, c.SlotID) &&
		!h.s.heartyMeal(c.Date, c.SlotID) && !h.s.heartyDay(c.Date) &&
		side.Macros.Kcal*0.5+main.Macros.Kcal*mainFloorFrac <= *h.s.Profile.KcalTarget*b.MaxPct/100*sideOverShare {
		return id, 0.5, mainFloorFrac, true
	}
	return 0, 0, 0, false
}

// pickSideWithin is pickSide limited to sides of at most maxKcal per portion
// (0: no limit).
func (h *planner) pickSideWithin(c plate.CellKey, main int64, others []int64, exclude int64, role food.Role, maxKcal float64) (int64, bool) {
	fit := h.s.plateFitOn(main)
	need := 0.0               // with plate fit on: the kcal the plate lacks to its share
	var held nutrition.Macros // with plate fit on: the plate without the side
	if fit {
		for _, id := range append([]int64{main}, others...) {
			held.Kcal += h.s.Foods[id].Macros.Kcal
			held.Fat += h.s.Foods[id].Macros.Fat
		}
		if share := h.kcalShare(c); share > 0 {
			need = share
			for _, id := range append([]int64{main}, others...) {
				need -= h.s.Foods[id].Macros.Kcal
			}
		}
	}
	// The plate's cooking time so far, counting only what is cooked in c: a
	// side that takes it over a wish's limit or, with the Chef on, the slot's
	// allowance is no choice.
	plateMin := h.cellCookMinutes(c, main, exclude, FoodFacts.totalMinutes)
	kitchenMin := h.cellCookMinutes(c, main, exclude, h.s.KitchenMinutes)
	// What the day's minutes do not hold yet or no longer: a main that is not
	// cooked so far, less the side that leaves.
	pending := h.pendingKitchen(c, main, exclude) + h.reserveFor(c)
	var cands []candidate
	for _, f := range h.s.Foods {
		if f.Composed() && f.Minutes > 0 && h.sideTooLong(plateMin+f.Minutes, kitchenMin+h.s.KitchenMinutes(f), main, f, c) {
			continue
		}
		if maxKcal > 0 && f.Macros.Kcal > maxKcal {
			continue
		}
		if h.coldOnly && !f.NoHeat {
			continue
		}
		if !f.Composed() || f.Archived || f.Never || !sideRole(f.Role) || f.ID == exclude || f.ID == main || slices.Contains(others, f.ID) || (fit && h.exclude[f.ID]) || h.s.RatherNot[f.ID] || !h.fits(f) || (!h.reachesForced(f, c) && !h.s.fewDays()) || h.slotBlocked(f, c) || h.trialTaken(f) || h.s.barredAt(f, c) {
			continue
		}
		last := 0.0
		if f.LastEaten != nil {
			last = float64(f.LastEaten.Unix())
		}
		// A side that takes the day over its kitchen minutes comes after every
		// other (KIT-1); beside a fresh main it does not come at all.
		over := h.overDay(f, c, pending)
		if over && h.sideInMinutes {
			continue
		}
		keys := []float64{b2f(h.s.fewDays() && !h.reachesForced(f, c)), b2f(over), b2f(role != "" && f.Role != role), b2f(h.overMeat(f, c)), b2f(h.avoid[f.ID])}
		if fit {
			// With plate fit on, a side the day already serves on another
			// plate comes after every other (no side twice a day).
			keys = append(keys, b2f(h.sideToday(f.ID, c)))
		}
		keys = append(keys, float64(h.usedDish[h.s.dish(f.ID)]))
		if fit {
			clash, raised := h.s.sideFit(main, others, f)
			if clash {
				continue
			}
			fat := excessFat(nutrition.Macros{Kcal: held.Kcal + f.Macros.Kcal, Fat: held.Fat + f.Macros.Fat}, 1, h.x.pol.FatHigh)
			kcalKey := 0.0
			if need > 0 {
				kcalKey = math.Round(math.Abs(need-f.Macros.Kcal) / sideKcalBucket)
			}
			keys = append(keys, fat, kcalKey, float64(raised))
		}
		keys = append(keys, -tasteKey(f)) // taste breaks ties after plate fit
		cands = append(cands, candidate{id: f.ID, keys: append(keys,
			b2f(!diet.Valid(f.DietClass)), last, b2f(!f.Favorite),
		)})
	}
	return best(cands)
}

// cellCookMinutes is the cooking time already in cell c for a plate with the
// given main: every session cooked there (state and proposal; none of the
// food skip), plus the main's own minutes when it has no session yet (it is
// cooked here, not a leftover of an earlier cook). of is the time of one
// recipe: all of it for a wish's limit, the kitchen's count for the allowance.
func (h *planner) cellCookMinutes(c plate.CellKey, main, skip int64, of func(FoodFacts) int) int {
	total := h.s.cellSum(c, skip, of)
	cooked := false
	for _, ss := range h.s.Sessions {
		cooked = cooked || ss.FoodID == main
	}
	for _, ss := range h.prop.Sessions {
		cooked = cooked || ss.FoodID == main
		if f := h.s.Foods[ss.FoodID]; ss.FoodID != skip && dayOf(ss.CookDate) == dayOf(c.Date) && ss.CookSlotID == c.SlotID && f.Composed() {
			total += of(f)
		}
	}
	if m := h.s.Foods[main]; !cooked && m.Composed() {
		total += of(m)
	}
	return total
}

// pendingKitchen is what kitchenUse of c's day misses for a plate with the
// given main: the main's minutes while it is being picked (sideFor: its
// session comes after its side), less those of the side skip when it is
// cooked on c's day (it leaves the plate).
func (h *planner) pendingKitchen(c plate.CellKey, main, skip int64) int {
	leaves := false
	for _, ss := range h.s.Sessions {
		leaves = leaves || (ss.FoodID == skip && dayOf(ss.CookDate) == dayOf(c.Date))
	}
	for _, ss := range h.prop.Sessions {
		leaves = leaves || (ss.FoodID == skip && dayOf(ss.CookDate) == dayOf(c.Date))
	}
	n := 0
	if h.sideInMinutes {
		n += h.s.KitchenMinutes(h.s.Foods[main])
	}
	if leaves {
		n -= h.s.KitchenMinutes(h.s.Foods[skip])
	}
	return n
}

// sideTooLong reports whether a plate cooking minutes in c breaks a wish's
// time limit, or with the Chef on its kitchen minutes the slot's allowance
// (GATE-2 counts the plate's sides, not the main alone).
func (h *planner) sideTooLong(minutes, kitchen int, main int64, side FoodFacts, c plate.CellKey) bool {
	if h.s.wishOver(c, minutes) {
		return true
	}
	plates := max(h.batchPlates(h.s.Foods[main], c), h.batchPlates(side, c))
	return h.s.Settings.ChefOn && h.s.overAllowanceMin(kitchen, c, plates)
}

// sideToday reports whether food id is on another plate of c's day than c:
// a confirmed plate of the state or a plate of the proposal so far.
func (h *planner) sideToday(id int64, c plate.CellKey) bool {
	holds := func(d time.Time, slot int64, has func(int64) bool) bool {
		return dayOf(d) == dayOf(c.Date) && slot != c.SlotID && has(id)
	}
	for _, p := range h.prop.Plates {
		if holds(p.Date, p.SlotID, func(id int64) bool {
			return slices.ContainsFunc(p.Components, func(pc ProposedComponent) bool { return pc.FoodID == id })
		}) {
			return true
		}
	}
	for _, p := range h.s.Plates {
		if p.Confirmed && holds(p.Date, p.SlotID, func(id int64) bool {
			return slices.ContainsFunc(p.Components, func(pc Component) bool { return pc.FoodID == id })
		}) {
			return true
		}
	}
	return false
}

func best(cands []candidate) (int64, bool) {
	if len(cands) == 0 {
		return 0, false
	}
	slices.SortFunc(cands, func(a, b candidate) int {
		for i := range a.keys {
			if c := cmp.Compare(a.keys[i], b.keys[i]); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.id, b.id)
	})
	return cands[0].id, true
}

// fits reports whether f may be planned for the profile's diet type: an
// unknown class that is not known to break it is only a warning (H5), so it
// fits.
func (h *planner) fits(f FoodFacts) bool { return !f.BreaksDiet(h.s.Profile.DietType) }

// tasteKey is a food's taste score (FoodFacts.Taste) in tenths: a soft key,
// so scores closer than that count as equal.
func tasteKey(f FoodFacts) float64 { return math.Round(f.Taste*10) / 10 }

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func sideRole(r food.Role) bool {
	switch r {
	case food.RoleSideStarch, food.RoleSideVeg, food.RoleSideProtein:
		return true
	}
	return false
}

// recent reports whether food was eaten or cooked within span days before
// date, or anywhere later in the state (H8).
func (h *planner) recent(foodID int64, date time.Time, span int) bool {
	if span <= 0 {
		return false
	}
	since := date.AddDate(0, 0, -span)
	if le := h.s.Foods[foodID].LastEaten; le != nil && !le.Before(since) {
		return true
	}
	for _, d := range h.seen[h.s.dish(foodID)] {
		if !d.Before(since) {
			return true
		}
	}
	return false
}

// overMeat reports whether cooking f on c adds a meat day past
// meat_days_per_week_max (H5).
func (h *planner) overMeat(f FoodFacts, c plate.CellKey) bool {
	limit := h.s.Profile.MeatDaysPerWeekMax
	if limit == nil || f.DietClass != diet.Omnivore || h.meatDays[dayOf(c.Date)] || !h.s.Window.Contains(c.Date) {
		return false
	}
	days := h.meatDaysAt(f, c)
	return !days[dayOf(c.Date)] && len(days)+1 > *limit
}

// kcalShare is one meal's share of the daily kcal target on the cell's day:
// the target over the day's cells that need a plate; 0 without a target. A
// light day asks LightDayShare of it, a light meal LightMealShare of the
// meal's normal share (the evaluator's cap, mealCap).
func (h *planner) kcalShare(c plate.CellKey) float64 {
	t := h.s.Profile.KcalTarget
	if t == nil || *t <= 0 {
		return 0
	}
	var cells []Cell
	n := 0
	for _, o := range h.s.Cells {
		if dayOf(o.Date) == dayOf(c.Date) {
			cells = append(cells, o)
			if o.Mode != availability.ModeNone {
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	// The meal aims at its slot's expected share of the day's full target (SB2).
	// A routine meal that misses its own share moves it (SB5).
	weights, total := daySlotShares(h.s, cells)
	share := *t * weights[c.SlotID] / total
	if accounts := h.x.dayAccounts([]time.Time{c.Date}); len(accounts) > 0 {
		share = accounts[0].mealShare(c.SlotID)
	}
	switch {
	case h.s.lightMeal(c.Date, c.SlotID):
		return LightMealShare * share
	case h.s.heartyMeal(c.Date, c.SlotID):
		return HeartyMealShare * share
	case h.s.lightDay(c.Date):
		return share * LightDayShare
	case h.s.heartyDay(c.Date):
		return share * HeartyDayShare
	}
	return share
}

// side swaps a plate's side (the side scope): a new side recipe cooked at
// the old side's occasion with its portions, on every plate that ate the old
// one.
func (h *planner) side(sw SideSwap) (Proposal, error) {
	c := plate.CellKey{Date: sw.CookDate, SlotID: sw.CookSlotID}
	h.avoid[sw.FoodID] = true
	main, others := h.swapPlate(sw)
	id, ok := h.pickSide(c, main, others, sw.FoodID, sw.Role)
	if !ok {
		return Proposal{}, fmt.Errorf("%w: no other side", domain.ErrNotEnoughRecipes)
	}
	reason := h.text(textDifferentSide)
	ps := ProposedSession{Key: "s1", FoodID: id, CookDate: sw.CookDate, CookSlotID: sw.CookSlotID, Portions: sw.Portions, FrozenPortions: sw.FrozenPortions, Reason: reason}
	p := Proposal{Sessions: []ProposedSession{ps}}
	h.choices = append(h.choices, heuristicChoice{Date: sw.CookDate.Format(time.DateOnly), SlotID: sw.CookSlotID, Foods: []int64{id}, Reason: "side_swap"})
	for _, sp := range sw.Plates {
		p.Plates = append(p.Plates, ProposedPlate{
			PlateID: sp.PlateID, Date: sp.Date, SlotID: sp.SlotID, Eaters: sp.Eaters, Reason: reason,
			Components: []ProposedComponent{{FoodID: id, Portions: sp.PerEater, SessionKey: ps.Key}},
		})
	}
	return p, nil
}

// swapPlate is the main and the other sides of the first plate that eats
// the replaced side (main 0 when the state does not hold it).
func (h *planner) swapPlate(sw SideSwap) (int64, []int64) {
	for _, p := range h.s.Plates {
		if len(sw.Plates) == 0 || p.ID != sw.Plates[0].PlateID {
			continue
		}
		main := h.s.mainOf(p)
		var others []int64
		for _, c := range p.Components {
			if c.FoodID != sw.FoodID && c.FoodID != main {
				others = append(others, c.FoodID)
			}
		}
		return main, others
	}
	return 0, nil
}

// Reasons ("Why this?", D10) the heuristic writes, in the profile's locale
// (English unless German).
type textKey int

const (
	textNew textKey = iota
	textFavorite
	textLongest
	textLeftovers
	textDifferentSide
	textExploreShortfall
	textMeatOver
	textNoMain
	textNoRecipe
	textNoRecipeTime
	textCookMoved
	textCookDays
	textCookCapEmpty
)

var texts = map[string]map[textKey]string{
	"en": {
		textNew:              "New: never eaten yet",
		textFavorite:         "A favorite you haven't had in a while",
		textLongest:          "Not eaten for the longest time",
		textLeftovers:        "Leftovers from %s",
		textDifferentSide:    "A different side",
		textExploreShortfall: "Explore quota: %d of %d explore recipes available, filled with %d never-eaten",
		textMeatOver:         "%s is a meat day past the limit of %d per week: no other recipe fit",
		textNoMain:           "No main recipe available for %s %s: the meal stays empty",
		textNoRecipe:         "No recipe fits %s %s: the meal stays empty",
		textNoRecipeTime:     "No recipe for %s %s fits your %d minutes of cooking time: the meal stays empty",
		textCookMoved:        "%s now cooked %s %s",
		textCookDays:         "%s needed a cooking day beyond your limit of %d: without it a meal would stay empty",
		textCookCapEmpty:     "Meals left empty: %d. Without leftovers every meal has to be cooked on its own, and you cook at most %s a day. Lunch and dinner come first",
	},
	"de": {
		textNew:              "Neu: noch nie gegessen",
		textFavorite:         "Ein Lieblingsgericht, das es länger nicht gab",
		textLongest:          "Am längsten nicht gegessen",
		textLeftovers:        "Reste von %s",
		textDifferentSide:    "Eine andere Beilage",
		textExploreShortfall: "Entdecker-Quote: %d von %d Entdecker-Rezepten verfügbar, aufgefüllt mit %d bisher nie gegessenen Rezepten",
		textMeatOver:         "%s ist ein Fleischtag über dem Wochenlimit von %d: kein anderes Rezept passte",
		textNoMain:           "Kein Hauptgericht verfügbar für %s %s: die Mahlzeit bleibt leer",
		textNoRecipe:         "Kein Rezept passt für %s %s: die Mahlzeit bleibt leer",
		textNoRecipeTime:     "Kein Rezept für %s %s passt in deine %d Minuten Kochzeit: die Mahlzeit bleibt leer",
		textCookMoved:        "%s wird jetzt %s %s gekocht",
		textCookDays:         "%s brauchte einen Kochtag über deinem Limit von %d: sonst bliebe eine Mahlzeit leer",
		textCookCapEmpty:     "Leer gebliebene Mahlzeiten: %d. Ohne Reste muss jede Mahlzeit eigens gekocht werden, und du kochst höchstens %s am Tag. Mittag- und Abendessen gehen vor",
	},
}

var weekdays = map[string][7]string{
	"en": {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	"de": {"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
}

func (h *planner) lang() string {
	if h.in.Locale == "de" {
		return "de"
	}
	return "en"
}

func (h *planner) text(k textKey) string { return texts[h.lang()][k] }

func (h *planner) weekday(d time.Time) string { return weekdays[h.lang()][d.Weekday()] }

// hasRecipes reports whether the library holds any recipe.
func hasRecipes(s State) bool {
	for _, f := range s.Foods {
		if f.Composed() {
			return true
		}
	}
	return false
}

func (h *planner) recipeReason(f FoodFacts) string {
	switch {
	case f.LastEaten == nil:
		return h.text(textNew)
	case f.Favorite:
		return h.text(textFavorite)
	}
	return h.text(textLongest)
}

func (h *planner) leftoverReason(cookDate time.Time) string {
	return fmt.Sprintf(h.text(textLeftovers), weekdays[h.lang()][cookDate.Weekday()])
}

// distinctDays is the number of days the target's cells span.
func distinctDays(t Target) int {
	days := map[int]bool{}
	for _, c := range t.Cells {
		days[dayOf(c.Date)] = true
	}
	return len(days)
}
