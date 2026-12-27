package planning

import (
	"math"
	"slices"
)

// The verdict is the one answer to "does this fit?" for a day and for the
// week. It adds no rule and no band of its own: a figure is off exactly when
// the checker emitted an issue for it (H9, S2 to S5), its numbers are the
// evaluation's and its range the policy's. The week also counts the other
// hard rules the board shows (BreakRules) and the planned days the checker
// could not judge. Screens render it instead of comparing numbers
// themselves, so they can never say "fits" where the checker says otherwise.

// Verdict states.
const (
	VerdictFits = "fits"
	// VerdictNear: the only open figures are near misses.
	VerdictNear = "near"
	VerdictOff  = "off"
	// VerdictUnjudged: nothing is open, but the week was not judged as a
	// whole: no week figure (under MinWeekDays judged days) or a planned day
	// the checker does not judge (a meal still empty, nutrition data missing).
	// Only the week has it.
	VerdictUnjudged = "unjudged"
)

// BreakRules are the hard rules besides the day's energy minimum (H9, a
// figure) that the week's verdict counts as breaks: those the board shows
// (FilterBoardIssues), without H1's empty meal: that makes its day not
// judged (WeekVerdict.UnjudgedDays).
var BreakRules = []string{"H1", "H2", "H5", "H8"}

// isBreak reports whether is counts as a break of the week's verdict.
func isBreak(is Issue) bool {
	return is.Severity == SeverityViolation && is.Code != CodeMissingPlate && slices.Contains(BreakRules, is.Rule)
}

// Figure quantities, states and units.
const (
	QuantityKcal    = "kcal"
	QuantityProtein = "protein"
	QuantityCarbs   = "carbs"
	QuantityFat     = "fat"

	FigureOK   = "ok"
	FigureLow  = "low"
	FigureHigh = "high"

	UnitKcal = "kcal"
	UnitG    = "g"
	// UnitPct: a share of the energy in percent (the week's carbs and fat).
	UnitPct = "pct"
)

// NearProteinWeek is wording only, never a rule: a weekly protein average the
// checker reports as too low (under Policy.WeekProteinMin) is called a near
// miss from this share of the target on, e.g. 174 of 175 g. That happens only
// where the minimum is above it: a target at or near the reference value. The
// issue stays open and counts as before; the screen says "just under" instead
// of "too low".
const NearProteinWeek = 0.95

// Figure is one judged quantity of a day or of the week, per eater.
type Figure struct {
	Quantity string `json:"quantity"`
	// State is ok, low or high: low or high exactly when the checker has an
	// issue for the quantity (Code names the gravest).
	State string `json:"state"`
	// Value against Target, in Unit; Low and High are the accepted range (0:
	// no bound on that side). A week figure is the average per day.
	Value  float64 `json:"value"`
	Target float64 `json:"target,omitempty"`
	Low    float64 `json:"low,omitempty"`
	High   float64 `json:"high,omitempty"`
	Unit   string  `json:"unit"`
	Code   string  `json:"code,omitempty"`
	// Hard: the issue is a hard rule (H9, the day's energy minimum).
	Hard bool `json:"hard,omitempty"`
	// Near: off by so little that it is worded as a near miss (NearProteinWeek).
	Near bool `json:"near,omitempty"`
	// Kept: the user accepted every issue behind the figure; it needs no
	// attention and does not count against the verdict.
	Kept bool `json:"kept,omitempty"`
}

// Open reports whether the figure counts against the verdict.
func (f Figure) Open() bool { return f.State != FigureOK && !f.Kept }

// Verdict is whether a day or the week is acceptable: fits when no figure is
// open, near when the open ones are all near misses, else off.
type Verdict struct {
	State   string   `json:"state"`
	Figures []Figure `json:"figures"`
}

// WeekVerdict is the week's verdict: its own figures (the averages), what
// its days add and the week's breaks of the other hard rules. State covers
// all of them: one open day or one open break makes the week off, and a week
// it could not judge as a whole is unjudged, never fits.
type WeekVerdict struct {
	Verdict
	// Days is how many days were judged (complete, with nutrition data).
	Days int `json:"days"`
	// UnjudgedDays counts the planned days that were not judged: a day with
	// a plate and a meal still empty or a food without nutrition data, and a
	// day whose planned meals the board marks empty (DayEval.EmptyMeals). An
	// empty week that is no draft has none: nothing is planned yet.
	UnjudgedDays int `json:"unjudged_days"`
	// KcalDaysOff and ProteinDaysLow count the judged days with an open
	// energy or protein figure.
	KcalDaysOff    int `json:"kcal_days_off"`
	ProteinDaysLow int `json:"protein_days_low"`
	// Kept counts the kept figures of the week and its days.
	Kept int `json:"kept"`
	// Breaks counts the open breaks of the BreakRules in the window,
	// BreaksKept those the user accepted (they count as kept, not as fine).
	Breaks     int `json:"breaks"`
	BreaksKept int `json:"breaks_kept"`
}

// FigureState is the state of the week's calories and macros alone: State
// without the breaks.
func (w WeekVerdict) FigureState() string {
	state := stateOf(w.Figures)
	if w.KcalDaysOff+w.ProteinDaysLow > 0 {
		state = VerdictOff
	}
	if state == VerdictFits && (len(w.Figures) == 0 || w.UnjudgedDays > 0) {
		state = VerdictUnjudged
	}
	return state
}

// Verdicts reads the verdict of the week and of each judged day (by date)
// from ev: the days and averages the checker judged, off where ev.Issues says
// so, kept where acc covers those issues. A day the checker does not judge (a
// meal still open, nutrition data missing, no kcal target) has no verdict; a
// day of them with a plate or an empty meal the board marks counts in the
// week's UnjudgedDays. The week also
// counts the breaks of BreakRules in ev, kept where acc covers them; a day's
// verdict is its energy and protein only.
func Verdicts(ev Evaluation, pol Policy, acc Accepted) (WeekVerdict, map[string]Verdict) {
	issues := ev.Issues
	if ev.AllIssues != nil {
		issues = ev.AllIssues
	}
	// behind collects the issues of codes on date ("" for the week) that are
	// about a whole day or week, never a single meal.
	behind := func(date string, codes ...string) []Issue {
		var out []Issue
		for _, is := range issues {
			if is.Date != date || is.SlotID != nil {
				continue
			}
			for _, c := range codes {
				if is.Code == c {
					out = append(out, is)
				}
			}
		}
		return out
	}
	// judge sets f's state from the issues behind it; dir is the state an
	// issue of that code means.
	judge := func(f Figure, found []Issue, dir func(Issue) string) Figure {
		f.State = FigureOK
		if len(found) == 0 {
			return f
		}
		f.Kept = true
		for _, is := range found {
			f.Kept = f.Kept && acc.Covers(is)
			if is.Severity == SeverityViolation {
				f.Hard = true
			}
			// The first issue names the figure, a hard one before a soft one.
			if f.Code == "" || is.Severity == SeverityViolation {
				f.State, f.Code = dir(is), is.Code
			}
		}
		return f
	}
	kcalDir := func(is Issue) string {
		if is.Code == CodeKcalAboveBand || is.Code == CodeWeekKcalAboveBand {
			return FigureHigh
		}
		return FigureLow
	}
	low := func(Issue) string { return FigureLow }

	week := WeekVerdict{Verdict: Verdict{Figures: []Figure{}}}
	days := map[string]Verdict{}
	counted := weekCounted(ev)
	withPlate := map[string]bool{}
	for _, p := range ev.Plates {
		withPlate[p.Date] = true
	}
	for _, d := range ev.Days {
		if !counted[d.Date] {
			// Without a kcal target no day is judged: that is no open meal.
			if d.TargetKcal != nil && (withPlate[d.Date] || d.EmptyMeals > 0) {
				week.UnjudgedDays++
			}
			continue
		}
		v := Verdict{Figures: []Figure{judge(Figure{
			Quantity: QuantityKcal, Unit: UnitKcal,
			Value: math.Round(d.Kcal), Target: math.Round(*d.TargetKcal), Low: d.BandLow, High: d.BandHigh,
		}, behind(d.Date, CodeKcalBelowFloor, CodeKcalBelowBand, CodeKcalAboveBand), kcalDir)}}
		if d.ProteinTargetG > 0 {
			v.Figures = append(v.Figures, judge(Figure{
				Quantity: QuantityProtein, Unit: UnitG,
				Value: round1(d.ProteinG), Target: round1(d.ProteinTargetG), Low: round1(d.ProteinTargetG * ProteinDayMin),
			}, behind(d.Date, CodeProteinLow), low))
		}
		v.State = stateOf(v.Figures)
		days[d.Date] = v
		week.Days++
		for _, f := range v.Figures {
			switch {
			case f.Kept:
				week.Kept++
			case f.Open() && f.Quantity == QuantityKcal:
				week.KcalDaysOff++
			case f.Open():
				week.ProteinDaysLow++
			}
		}
	}

	if w := ev.Week; w != nil && w.Days >= MinWeekDays {
		week.Figures = append(week.Figures, judge(Figure{
			Quantity: QuantityKcal, Unit: UnitKcal,
			Value: math.Round(w.AvgKcal), Target: math.Round(w.TargetKcal),
			Low: math.Round(w.TargetKcal * pol.WeekLow), High: math.Round(w.TargetKcal * pol.WeekHigh),
		}, behind("", CodeWeekKcalBelowBand, CodeWeekKcalAboveBand), kcalDir))
		if w.TargetProteinG > 0 {
			f := judge(Figure{
				Quantity: QuantityProtein, Unit: UnitG,
				Value: round1(w.AvgProteinG), Target: round1(w.TargetProteinG), Low: round1(w.TargetProteinG * pol.WeekProteinMin()),
			}, behind("", CodeWeekProteinLow), low)
			f.Near = f.State == FigureLow && w.ProteinPct >= NearProteinWeek*100
			week.Figures = append(week.Figures, f)
		}
		for _, m := range []struct {
			quantity, code string
			pct, lo, hi    float64
		}{
			{QuantityCarbs, CodeWeekCarbsRange, w.CarbsPct, pol.CarbsLow, pol.CarbsHigh},
			{QuantityFat, CodeWeekFatRange, w.FatPct, pol.FatLow, pol.FatHigh},
		} {
			week.Figures = append(week.Figures, judge(Figure{
				Quantity: m.quantity, Unit: UnitPct, Value: round1(m.pct), Low: math.Round(m.lo), High: math.Round(m.hi),
			}, behind("", m.code), func(Issue) string {
				if m.pct > m.hi {
					return FigureHigh
				}
				return FigureLow
			}))
		}
		for _, f := range week.Figures {
			if f.Kept {
				week.Kept++
			}
		}
	}
	for _, is := range issues {
		switch {
		case !isBreak(is):
		case acc.Covers(is):
			week.BreaksKept++
		default:
			week.Breaks++
		}
	}
	week.State = week.FigureState()
	if week.Breaks > 0 {
		week.State = VerdictOff
	}
	return week, days
}

// stateOf is the verdict state of figures.
func stateOf(figures []Figure) string {
	state := VerdictFits
	for _, f := range figures {
		switch {
		case !f.Open():
		case f.Near && state != VerdictOff:
			state = VerdictNear
		default:
			state = VerdictOff
		}
	}
	return state
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
