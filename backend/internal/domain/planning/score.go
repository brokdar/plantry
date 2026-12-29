package planning

import (
	"math"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Score holds the quality components of a plan (spec §6.5, D23). There is
// no weighted total.
type Score struct {
	// Coverage is filled plan cells / plan cells of the target (1 without
	// plan cells).
	Coverage float64 `json:"coverage"`
	// HardViolations counts violations by rule.
	HardViolations map[string]int `json:"hard_violations"`
	MacroDeviation MacroDeviation `json:"macro_deviation"`
	CookOccasions  CookOccasions  `json:"cook_occasions"`
	Variety        Variety        `json:"variety"`
	// PreferenceFit sums, over the target's cooks, 1 per favorite plus the
	// recipe's taste score (FoodFacts.Taste).
	PreferenceFit float64 `json:"preference_fit"`
	// WastePortions are the target sessions' portions no meal eats, not
	// frozen and good no longer than the window: they spoil. What still keeps
	// after it is there for the next week (carryAhead).
	WastePortions float64 `json:"waste_portions"`
	// UnknownDataShare is the share of foods on target plates with an
	// unknown diet class or incomplete nutrition.
	UnknownDataShare float64 `json:"unknown_data_share"`
}

// MacroDeviation is the mean absolute % deviation of kcal and of the P/F/C
// targets that are set, per eater: averaged over the days (DailyPct) and of
// the days' average (WeeklyPct). Nil without a kcal target or without
// planned days.
type MacroDeviation struct {
	DailyPct  *float64 `json:"daily_pct"`
	WeeklyPct *float64 `json:"weekly_pct"`
}

// CookOccasions are the cooking occasions per target day (YYYY-MM-DD) and
// the number of target days with at least one leftover or frozen plate.
type CookOccasions struct {
	PerDay           map[string]int `json:"per_day"`
	DaysWithPrepared int            `json:"days_with_prepared"`
}

// Variety counts the distinct mains cooked in the target outside routine
// cells, the H8 repeats among them and the explore quota (D17).
type Variety struct {
	Distinct int         `json:"distinct"`
	Repeats  int         `json:"repeats"`
	Explore  ExploreMeet `json:"explore"`
}

// ExploreMeet is the "explore quota met" component: the quota asked for and
// the explore recipes the target cooks.
type ExploreMeet struct {
	Target int `json:"target"`
	Placed int `json:"placed"`
}

// ComputeScore scores the target of s (usually after Merge) given the
// issues Check returned for it.
func ComputeScore(s State, t Target, issues []Issue, exploreQuota int) Score {
	x := newIndex(s, t)
	sc := Score{
		Coverage:       x.coverage(),
		HardViolations: map[string]int{},
		MacroDeviation: x.macroDeviation(),
		CookOccasions:  x.cookOccasions(),
	}
	sc.Variety.Explore.Target = exploreQuota
	for _, is := range issues {
		if is.Severity == SeverityViolation {
			sc.HardViolations[is.Rule]++
		}
		if is.Rule == "H8" {
			sc.Variety.Repeats++
		}
	}
	mains := map[int64]bool{}
	for _, c := range x.targetCooks() {
		f := x.s.Foods[c.foodID]
		if f.Favorite {
			sc.PreferenceFit++
		}
		sc.PreferenceFit += f.Taste
		if varietyRole(f.Role) && !c.routine && !mains[f.ID] {
			mains[f.ID] = true
			if f.Explore() {
				sc.Variety.Explore.Placed++
			}
		}
		sc.WastePortions += c.waste
	}
	sc.Variety.Distinct = len(mains)
	sc.UnknownDataShare = x.unknownDataShare()
	return sc
}

func (x *index) coverage() float64 {
	cells, filled := 0, 0
	for _, c := range x.s.Cells {
		if c.Mode != availability.ModePlan || !x.inTarget(c.Key()) {
			continue
		}
		cells++
		if len(x.byCell[idOf(c.Key())]) > 0 {
			filled++
		}
	}
	if cells == 0 {
		return 1
	}
	return float64(filled) / float64(cells)
}

// cook is one cook event on a target cell with its waste (WastePortions); 0
// for a component cooked fresh for its plate.
type cook struct {
	foodID  int64
	waste   float64
	routine bool
}

func (x *index) targetCooks() []cook {
	var out []cook
	for _, ev := range x.cooks {
		if _, ok := x.food(ev.foodID); !ok || !x.inTarget(ev.cell) {
			continue
		}
		c := cook{foodID: ev.foodID, routine: x.routine(ev.cell)}
		if ev.session >= 0 {
			ss := x.s.Sessions[ev.session]
			if !plate.UseBy(ss.CookSession, x.keepDays(ss.FoodID)).After(x.s.Window.End) {
				free, _ := x.spare(ss)
				c.waste = math.Max(0, free)
			}
		}
		out = append(out, c)
	}
	return out
}

func (x *index) macroDeviation() MacroDeviation {
	p := x.s.Profile
	if p.KcalTarget == nil || *p.KcalTarget <= 0 {
		return MacroDeviation{}
	}
	kcal := *p.KcalTarget
	targets, macros := macroTargets(p, kcal)
	// Per-eater intake per target day with a plate, in targets' order.
	var days [][]float64
	for _, d := range x.days {
		intake := make([]float64, 4)
		planned := false
		for _, pl := range x.s.Plates {
			if dayOf(pl.Date) != dayOf(d) {
				continue
			}
			planned = true
			for _, c := range pl.Components {
				f, ok := x.food(c.FoodID)
				if !ok {
					continue
				}
				m := c.Multiplier()
				intake[0] += f.Macros.Kcal * m
				intake[1] += f.Macros.Protein * m
				intake[2] += f.Macros.Fat * m
				intake[3] += f.Macros.Carbs * m
			}
		}
		if planned {
			days = append(days, pick(intake, macros))
		}
	}
	if len(days) == 0 {
		return MacroDeviation{}
	}
	avg := make([]float64, len(targets))
	daily := 0.0
	for _, day := range days {
		daily += meanDeviation(day, targets)
		for i, v := range day {
			avg[i] += v / float64(len(days))
		}
	}
	daily /= float64(len(days))
	weekly := meanDeviation(avg, targets)
	return MacroDeviation{DailyPct: &daily, WeeklyPct: &weekly}
}

// macroTargets returns the kcal target followed by the macro targets in grams
// that are set, and the intake index (1 protein, 2 fat, 3 carbs) of each macro
// target. Protein is the nutrition policy's g per kg target when a weight is
// known, so the score judges the same protein number as the soft rules and the
// board; otherwise the profile's protein share.
func macroTargets(p Profile, kcal float64) (targets []float64, macros []int) {
	targets = []float64{kcal}
	if g := PolicyOf(p).ProteinTargetG(1); g > 0 {
		targets = append(targets, g)
		macros = append(macros, 1)
	} else if p.ProteinPct != nil && *p.ProteinPct > 0 {
		targets = append(targets, kcal*(*p.ProteinPct)/100/4)
		macros = append(macros, 1)
	}
	for i, m := range []struct {
		pct         *float64
		kcalPerGram float64
	}{{p.FatPct, 9}, {p.CarbsPct, 4}} {
		if m.pct != nil && *m.pct > 0 {
			targets = append(targets, kcal*(*m.pct)/100/m.kcalPerGram)
			macros = append(macros, i+2)
		}
	}
	return targets, macros
}

// pick keeps kcal plus the macros macroTargets selected, in its order.
func pick(intake []float64, macros []int) []float64 {
	out := []float64{intake[0]}
	for _, i := range macros {
		out = append(out, intake[i])
	}
	return out
}

func meanDeviation(actual, targets []float64) float64 {
	sum := 0.0
	for i, t := range targets {
		sum += math.Abs(actual[i]-t) / t * 100
	}
	return sum / float64(len(targets))
}

func (x *index) cookOccasions() CookOccasions {
	co := CookOccasions{PerDay: make(map[string]int, len(x.days))}
	prepared := map[int]bool{}
	for _, ss := range x.s.Sessions {
		for _, l := range x.links[ss.ref()] {
			if !l.Cell.Equal(ss.CookCell()) {
				prepared[dayOf(l.Cell.Date)] = true
			}
		}
	}
	for _, d := range x.days {
		co.PerDay[d.Format(time.DateOnly)] = len(x.occasions[dayOf(d)])
		if prepared[dayOf(d)] {
			co.DaysWithPrepared++
		}
	}
	return co
}

func (x *index) unknownDataShare() float64 {
	seen := map[int64]bool{}
	unknown := 0
	for _, p := range x.s.Plates {
		if !x.inTarget(p.Cell()) {
			continue
		}
		for _, c := range p.Components {
			f, ok := x.food(c.FoodID)
			if !ok || seen[f.ID] {
				continue
			}
			seen[f.ID] = true
			if !diet.Valid(f.DietClass) || !f.NutritionComplete {
				unknown++
			}
		}
	}
	if len(seen) == 0 {
		return 0
	}
	return float64(unknown) / float64(len(seen))
}
