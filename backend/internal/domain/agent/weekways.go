package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

const findWeekWaysName = "find_week_ways"

const findWeekWaysSchema = `{"type":"object","properties":{},"additionalProperties":false}`

const findWeekWaysDescription = `For a wish about the whole week. Reads the week against its goals and returns next (what to do now), levers (changes checked on a copy of the plan, each with the ones before it: none opens a problem or a warning), apply.ops (all levers, for one apply_changes call), reach (how far they get, what stays out of reach), needs_a_yes (goes further but breaks what its would says) and user_options. Saves nothing.`

// Bounds of one find_week_ways call: each check is a dry run of the write.
const (
	weekWaysChecks = 12
	weekWaysDays   = 4
	weekWaysPerDay = 3
)

// weekTarget is one day find_week_ways tries to move and the figure it is for.
type weekTarget struct {
	goal, date, quantity string
	// gap is how far the day is from where it should be (ranking only).
	gap float64
	// week: the day's own figure is fine, it is tried for the week's.
	week int
}

// weekLever is a checked change of one day, in the model's words.
type weekLever struct {
	What   string `json:"what"`
	Day    string `json:"day"`
	Effect string `json:"effect"`
	// Would says what a lever that needs a yes breaks.
	Would string `json:"would,omitempty"`
	// CheckLabel are the ingredients to check of what the lever puts on the plan.
	CheckLabel []labelOut          `json:"check_label,omitempty"`
	Ops        []planning.OptionOp `json:"ops"`
}

func toolFindWeekWays(svc Services) Tool {
	return Tool{
		Name:        findWeekWaysName,
		Description: findWeekWaysDescription,
		Schema:      json.RawMessage(findWeekWaysSchema),
		Handler: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, ToolEffect, error) {
			if svc.State == nil || svc.Tx == nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: find_week_ways is not available (no plan reader)", domain.ErrInvalidInput)
			}
			w, ok := windowFrom(ctx)
			if !ok {
				return nil, ToolEffectNone, fmt.Errorf("%w: no plan window in this conversation turn", domain.ErrInvalidInput)
			}
			st, err := svc.State(ctx, w, todayFrom(ctx))
			if err != nil {
				return nil, ToolEffectNone, fmt.Errorf("read the plan: %w", err)
			}
			st.Light = planning.MergeLight(st.Light, lightFrom(ctx))
			st.Avoid, st.PairAddOns = svc.Removed.avoid(ctx), true
			base, err := evalWindows(ctx, svc, []window.Window{w}, false, nil)
			if err != nil {
				return nil, ToolEffectNone, fmt.Errorf("read the plan: %w", err)
			}
			pol, by := planning.PolicyOf(st.Profile), acceptedIn(ctx, svc, w)
			verdict := func(ev planning.Evaluation) (planning.WeekVerdict, map[string]planning.Verdict) {
				return planning.Verdicts(ev, pol, by.set(ev))
			}
			week, days := verdict(base)
			unjudged := weekUnjudged(base, days)
			if len(days) == 0 {
				if len(unjudged) > 0 {
					return mustJSON(map[string]any{"next": weekNextUnjudged, "unjudged": unjudged, "levers": []weekLever{}}), ToolEffectNone, nil
				}
				return mustJSON(map[string]any{"next": "change nothing: the plan has no calorie goal or no complete day to judge, say so", "levers": []weekLever{}}), ToolEffectNone, nil
			}

			cur, checks := base, 0
			var ops []planning.OptionOp
			levers, held := []weekLever{}, []weekLever{}
			// try checks a way on a copy of the plan together with the levers taken
			// so far: ok when it moves its day by a real step and breaks no hard
			// rule; the lever's Would says what else it would open or worsen.
			try := func(tg weekTarget, way planning.Way) (weekLever, planning.Evaluation, bool) {
				all, err := changeOpsOf(slices.Concat(ops, way.Ops))
				if err != nil {
					return weekLever{}, cur, false
				}
				run, err := runApply(ctx, svc, w, applyInput{Ops: all, DryRun: true, quiet: true}, nil)
				if err != nil {
					return weekLever{}, cur, false
				}
				_, nowDays := verdict(cur)
				effect, real := tg.effect(cur, run.after, nowDays)
				if !real || len(brokenHard(cur, run.after, by)) > 0 {
					return weekLever{}, cur, false
				}
				return weekLever{What: way.What, Day: dayLabelStr(tg.date), Effect: effect, Ops: way.Ops, CheckLabel: opLabels(st, way.Ops), Would: weekLeverBreaks(by.diff(cur.Issues, run.after.Issues), st)}, run.after, true
			}
			// heldWay is what a held lever was checked from, and after how many levers.
			type heldWay struct {
				tg     weekTarget
				way    planning.Way
				levers int
			}
			var heldFrom []heldWay
			for _, tg := range weekTargets(week, days) {
				if checks >= weekWaysChecks {
					break
				}
				if !tg.open(verdict(cur)) {
					continue
				}
				res, err := planning.Ways(st, planning.WindowTarget(st), planning.WayRequest{Date: tg.date, Goal: tg.goal, Limit: 8})
				if err != nil {
					continue
				}
				nameWays(st, res.Ways)
				tried, heldHere := 0, false
				for _, way := range res.Ways {
					if tried == weekWaysPerDay || checks == weekWaysChecks {
						break
					}
					if len(way.Light) > 0 || len(way.Ops) == 0 {
						continue // a marked day is the user's to ask for
					}
					tried++
					checks++
					lever, after, ok := try(tg, way)
					if !ok {
						continue
					}
					if lever.Would != "" {
						if !heldHere && len(held) < 2 {
							held, heldFrom, heldHere = append(held, lever), append(heldFrom, heldWay{tg, way, len(levers)}), true
						}
						continue
					}
					ops, cur, levers = append(ops, way.Ops...), after, append(levers, lever)
					break
				}
			}
			// A lever held back before a later one was taken is checked again on the
			// plan the levers leave: its numbers are the ones a yes would give.
			for i := 0; i < len(held); {
				if heldFrom[i].levers == len(levers) {
					i++
					continue
				}
				lever, _, ok := try(heldFrom[i].tg, heldFrom[i].way)
				if !ok || lever.Would == "" {
					held, heldFrom = slices.Delete(held, i, i+1), slices.Delete(heldFrom, i, i+1)
					continue
				}
				held[i] = lever
				i++
			}

			afterWeek, afterDays := verdict(cur)
			out := map[string]any{
				"verdict": modelState(figureState(week), week.Kept > 0),
				"week":    weekFigures(week),
				"now":     weekNow(week, days),
				"levers":  levers,
				"reach":   weekReach(week, afterWeek, afterDays, len(levers), len(held)),
			}
			if len(levers) > 0 {
				out["apply"] = map[string]any{"ops": ops}
				out["verdict_after"], out["week_after"] = modelState(figureState(afterWeek), afterWeek.Kept > 0), weekFigures(afterWeek)
			}
			if len(unjudged) > 0 {
				out["unjudged"] = unjudged
			}
			if len(held) > 0 {
				out["needs_a_yes"] = held
			}
			if slices.ContainsFunc(slices.Concat(levers, held), func(l weekLever) bool { return len(l.CheckLabel) > 0 }) {
				out["check_label_note"] = labelNote
			}
			also := weekAlsoOpen(base, by, st)
			if len(also) > 0 {
				out["also_open"] = also
			}
			if opts := weekUserOptions(afterWeek); len(opts) > 0 {
				out["user_options"] = opts
			}
			out["next"] = weekNext(week, afterWeek, len(levers), len(held), len(also) > 0)
			return mustJSON(out), ToolEffectNone, nil
		},
	}
}

// weekTargets are the days to try, in the order of the nutrition rules (spec
// 2.5): energy before protein, the days furthest off first. A figure the user
// keeps is no target. Carbs and fat have no lever of their own.
func weekTargets(week planning.WeekVerdict, days map[string]planning.Verdict) []weekTarget {
	var kcal, protein []weekTarget
	weekKcal, _ := figureOf(week.Figures, planning.QuantityKcal)
	weekProtein, _ := figureOf(week.Figures, planning.QuantityProtein)
	for date, v := range days {
		if f, ok := figureOf(v.Figures, planning.QuantityKcal); ok && !f.Kept {
			switch {
			case f.State == planning.FigureHigh:
				kcal = append(kcal, weekTarget{planning.GoalLowerDay, date, planning.QuantityKcal, f.Value - f.High, 0})
			case f.State == planning.FigureLow:
				kcal = append(kcal, weekTarget{planning.GoalRaiseDay, date, planning.QuantityKcal, f.Low - f.Value, 0})
			case weekKcal.Open() && weekKcal.State == planning.FigureHigh:
				kcal = append(kcal, weekTarget{planning.GoalLowerDay, date, planning.QuantityKcal, f.Value - f.High, 1})
			case weekKcal.Open():
				kcal = append(kcal, weekTarget{planning.GoalRaiseDay, date, planning.QuantityKcal, f.Low - f.Value, 1})
			}
		}
		if f, ok := figureOf(v.Figures, planning.QuantityProtein); ok && !f.Kept {
			switch {
			case f.State == planning.FigureLow:
				protein = append(protein, weekTarget{planning.GoalMoreProtein, date, planning.QuantityProtein, f.Low - f.Value, 0})
			case weekProtein.Open():
				protein = append(protein, weekTarget{planning.GoalMoreProtein, date, planning.QuantityProtein, f.Low - f.Value, 1})
			}
		}
	}
	var out []weekTarget
	for _, list := range [][]weekTarget{kcal, protein} {
		slices.SortFunc(list, func(a, b weekTarget) int {
			return cmp.Or(cmp.Compare(a.week, b.week), cmp.Compare(b.gap, a.gap), cmp.Compare(a.date, b.date))
		})
		out = append(out, list[:min(len(list), weekWaysDays)]...)
	}
	return out
}

// open reports whether the target's figure still counts against the verdict.
func (t weekTarget) open(week planning.WeekVerdict, days map[string]planning.Verdict) bool {
	if t.week == 1 {
		f, _ := figureOf(week.Figures, t.quantity)
		return f.Open()
	}
	f, _ := figureOf(days[t.date].Figures, t.quantity)
	return f.Open()
}

// effect says what a checked change does to the target's day, and whether it
// is a real step: the day's energy by the step a worsening counts from, the
// protein by a meaningful amount or the rest of the gap.
func (t weekTarget) effect(before, after planning.Evaluation, days map[string]planning.Verdict) (string, bool) {
	day := func(ev planning.Evaluation) planning.DayEval {
		i := slices.IndexFunc(ev.Days, func(d planning.DayEval) bool { return d.Date == t.date })
		if i < 0 {
			return planning.DayEval{}
		}
		return ev.Days[i]
	}
	b, a := day(before), day(after)
	if t.goal == planning.GoalMoreProtein {
		f, _ := figureOf(days[t.date].Figures, planning.QuantityProtein)
		step := planning.RelMinProteinG
		if gap := f.Low - f.Value; f.State == planning.FigureLow && gap < step {
			step = gap
		}
		return fmt.Sprintf("protein goes from %s to %s g that day (at least %s g is the goal), energy from %.0f to %.0f kcal", fmtNum(round1(b.ProteinG)), fmtNum(round1(a.ProteinG)), fmtNum(f.Low), b.Kcal, a.Kcal),
			a.ProteinG-b.ProteinG >= step-0.05
	}
	moved := b.Kcal - a.Kcal
	if t.goal == planning.GoalRaiseDay {
		moved = -moved
	}
	return fmt.Sprintf("the day goes from %.0f to %.0f kcal (its range is %.0f to %.0f kcal)", b.Kcal, a.Kcal, a.BandLow, a.BandHigh),
		moved >= planning.WorseStep(planning.CodeKcalAboveBand)-0.5
}

// weekLeverBreaks says what a checked change would open or make worse ("" for
// a change that keeps every rule): a week figure first, else the first new
// issue in its own sentence.
func weekLeverBreaks(diff planning.IssueDiff, st planning.State) string {
	if breaks := planning.WeekBreaks(diff); len(breaks) > 0 {
		en, _ := weekWould(breaks[0])
		return en
	}
	if len(diff.New) > 0 {
		en, _ := issueSentence(diff.New[0], st)
		return "it would add a warning: " + en
	}
	if len(diff.Worsened) > 0 {
		en, _ := issueSentence(diff.Worsened[0].After, st)
		return "it would make a warning worse: " + en
	}
	return ""
}

// weekFigureNow is a week figure in one sentence part: value and goal.
func weekFigureNow(f planning.Figure) string {
	switch f.Quantity {
	case planning.QuantityKcal:
		return fmt.Sprintf("the week averages %.0f kcal a day; its range is %.0f to %.0f kcal", f.Value, f.Low, f.High)
	case planning.QuantityProtein:
		// A figure that fits under its goal is judged by its minimum: name
		// it, or a week between the two reads "the goal is 150 g: reached" at
		// 145 g. One that is off is under both, and the goal is what it misses.
		if f.State == planning.FigureOK && f.Low > 0 && f.Value < f.Target {
			return fmt.Sprintf("the week's protein averages %s g a day; it needs at least %s g (goal %s g)", fmtNum(f.Value), fmtNum(f.Low), fmtNum(f.Target))
		}
		return fmt.Sprintf("the week's protein averages %s g a day; the goal is %s g", fmtNum(f.Value), fmtNum(f.Target))
	}
	return fmt.Sprintf("the week's share of %s is %s%%; its range is %.0f to %.0f%%", f.Quantity, fmtNum(f.Value), f.Low, f.High)
}

// weekFigures are the week's judged figures in one sentence, each with whether
// it fits: from the bare numbers a model told a week whose figures all fit
// (only two days' protein was open) as outside its ranges.
func weekFigures(week planning.WeekVerdict) string {
	parts := make([]string, len(week.Figures))
	for i, f := range week.Figures {
		state := "fits"
		switch {
		case f.Open():
			state = "off"
		case f.Kept:
			state = "kept as it is"
		}
		parts[i] = weekFigureNow(f) + " (" + state + ")"
	}
	return strings.Join(parts, "; ")
}

// weekAlsoOpen are up to three open problems and warnings of the plan that are not about
// its calories and macros (a dish repeated, too many cooking times), each in
// its own sentence: the week tool has no lever for them, the reply names them.
func weekAlsoOpen(ev planning.Evaluation, by acceptedBy, st planning.State) []string {
	figures := []string{
		planning.CodeKcalBelowFloor, planning.CodeKcalBelowBand, planning.CodeKcalAboveBand, planning.CodeProteinLow,
		planning.CodeWeekKcalBelowBand, planning.CodeWeekKcalAboveBand, planning.CodeWeekProteinLow, planning.CodeWeekCarbsRange, planning.CodeWeekFatRange,
	}
	open, _ := openIssues(ev.Issues, by.set(ev))
	var out []string
	// Problems first, then warnings; a note about missing data is neither.
	for _, sev := range []planning.Severity{planning.SeverityViolation, planning.SeverityWarning} {
		for _, is := range open {
			if is.Severity != sev || slices.Contains(figures, is.Code) || is.Code == planning.CodeDietUnknown || is.Code == planning.CodeVarietyRelaxed || len(out) == 3 {
				continue
			}
			if en, _ := issueSentence(is, st); en != "" && !slices.Contains(out, en) {
				out = append(out, en)
			}
		}
	}
	return out
}

// weekNow lists what is off now: the open week figures and the open days.
func weekNow(week planning.WeekVerdict, days map[string]planning.Verdict) []string {
	out := []string{}
	for _, f := range week.Figures {
		if f.Open() {
			out = append(out, weekFigureNow(f))
		}
	}
	var kcal, protein []string
	for _, date := range slices.Sorted(maps.Keys(days)) {
		for _, f := range days[date].Figures {
			switch {
			case !f.Open():
			case f.Quantity == planning.QuantityKcal:
				kcal = append(kcal, fmt.Sprintf("%s (%.0f kcal, range %.0f to %.0f kcal)", dayLabelStr(date), f.Value, f.Low, f.High))
			default:
				protein = append(protein, fmt.Sprintf("%s (%s g, at least %s g)", dayLabelStr(date), fmtNum(f.Value), fmtNum(f.Low)))
			}
		}
	}
	if len(kcal) > 0 {
		out = append(out, fmt.Sprintf("%d of %d days are outside their energy range: %s", len(kcal), week.Days, strings.Join(kcal, ", ")))
	}
	if len(protein) > 0 {
		out = append(out, fmt.Sprintf("%d of %d days are low on protein: %s", len(protein), week.Days, strings.Join(protein, ", ")))
	}
	return out
}

// weekReach says, per week figure that is off now, how far the levers get it,
// and how many days stay off after them: the honest end of the search.
func weekReach(before, after planning.WeekVerdict, afterDays map[string]planning.Verdict, levers, held int) []string {
	out := []string{}
	for _, b := range before.Figures {
		if !b.Open() {
			continue
		}
		a, _ := figureOf(after.Figures, b.Quantity)
		switch {
		case b.Quantity == planning.QuantityCarbs || b.Quantity == planning.QuantityFat:
			if a.Open() {
				out = append(out, fmt.Sprintf("%s: no single change was searched for this, it follows from the dishes of the week", weekFigureNow(a)))
			}
		case !a.Open():
			out = append(out, fmt.Sprintf("with the levers %s: reached", weekFigureNow(a)))
		case levers == 0 || a.Value == b.Value:
			out = append(out, fmt.Sprintf("no checked change that keeps your rules moves this: %s", weekFigureNow(b)))
		case b.Quantity == planning.QuantityProtein:
			out = append(out, fmt.Sprintf("with every checked change that keeps your rules the week's protein gets from %s to about %s g a day; the goal is %s g: not reached with the dishes in the library", fmtNum(b.Value), fmtNum(a.Value), fmtNum(a.Target)))
		default:
			out = append(out, fmt.Sprintf("with every checked change that keeps your rules the week gets from %.0f to about %.0f kcal a day; its range is %.0f to %.0f kcal: not reached with the dishes in the library", b.Value, a.Value, a.Low, a.High))
		}
	}
	if after.KcalDaysOff+after.ProteinDaysLow > 0 {
		var off []string
		for _, date := range slices.Sorted(maps.Keys(afterDays)) {
			if afterDays[date].State != planning.VerdictFits {
				off = append(off, dayLabelStr(date))
			}
		}
		// Only the counts that are not zero: "0 days stay outside their energy
		// range" was read as the week's energy being outside its range.
		stay := func(n int, what string) string {
			if n == 1 {
				return "1 day stays " + what
			}
			return fmt.Sprintf("%d days stay %s", n, what)
		}
		var parts []string
		if after.KcalDaysOff > 0 {
			parts = append(parts, stay(after.KcalDaysOff, "outside their energy range"))
		}
		if after.ProteinDaysLow > 0 {
			parts = append(parts, stay(after.ProteinDaysLow, "low on protein"))
		}
		out = append(out, fmt.Sprintf("after the levers %s (%s): no checked change that keeps your rules closes them", strings.Join(parts, " and "), strings.Join(off, ", ")))
	}
	if held > 0 {
		out = append(out, "needs_a_yes goes further, at the price it names")
	}
	return out
}

// weekUserOptions are what the user can change when the levers leave a figure
// open: the program cannot do these for them.
func weekUserOptions(after planning.WeekVerdict) []string {
	var out []string
	protein, _ := figureOf(after.Figures, planning.QuantityProtein)
	kcal, _ := figureOf(after.Figures, planning.QuantityKcal)
	if protein.Open() || after.ProteinDaysLow > 0 {
		out = append(out, "add recipes with more protein per portion to the library (Recipes page) and plan the week again", "name a meal and ask for a dish with more protein there", "set a lower protein goal in Settings")
	}
	if kcal.Open() || after.KcalDaysOff > 0 {
		out = append(out, "name a day and ask to eat less or more on it", "set a different calorie goal in Settings")
	}
	if len(out) > 0 {
		out = append(out, "keep a day or the week as it is on the Plan page")
	}
	return out
}

// weekNextUnjudged is next for a week whose figures are not open but that was
// not judged as a whole: nothing to improve can be said, and nothing fits.
const weekNextUnjudged = "change nothing: the week's calories and macros are not judged as a whole, so never say they fit or are off. Say which days are not judged and why (unjudged), and that the week can be judged once their meals are planned and their foods have nutrition data"

// weekUnjudged names the planned days ev holds that have no verdict in days
// (planning.WeekVerdict.UnjudgedDays) and why, in order; none without a
// calorie goal.
func weekUnjudged(ev planning.Evaluation, days map[string]planning.Verdict) []string {
	plated := map[string]bool{}
	for _, p := range ev.Plates {
		plated[p.Date] = true
	}
	var out []string
	for _, d := range ev.Days {
		// A day without a kcal target is judged by nothing (no calorie goal).
		if _, judged := days[d.Date]; judged || d.TargetKcal == nil || (!plated[d.Date] && d.EmptyMeals == 0) {
			continue
		}
		why := "a planned meal is still empty"
		if d.Complete && d.NutritionMissing {
			why = "a food has no nutrition data"
		}
		out = append(out, dayLabelStr(d.Date)+": "+why)
	}
	return out
}

// weekNext tells the model what to do with the result, computed here so it
// reads it at the moment of choice.
func weekNext(before, after planning.WeekVerdict, levers, held int, also bool) string {
	switch {
	case figureState(before) == planning.VerdictUnjudged:
		return weekNextUnjudged
	case figuresFit(before) && also:
		return "the week's calories and macros are inside their ranges: say so (never that a kept deviation fits) and change nothing. also_open is what else is open in the plan: name it, and say you fix one when the user names it"
	case figuresFit(before):
		return "the week's calories and macros are inside their ranges: say so (never that a kept deviation fits), change nothing"
	case levers > 0:
		text := "the user asked to improve, fix or match the week: call apply_changes once with apply.ops (no goal, no light), then say in one sentence how far that gets (reach). If the user only asked what could be done, apply nothing: name the levers with their effect and reach"
		if !figuresFit(after) {
			text += ". Say what stays out of reach with its numbers and name one or two of user_options"
		}
		if held > 0 {
			text += ". needs_a_yes goes further at a price: name it, with what it would break, only on a turn that changes nothing, and apply it only when the user says yes"
		}
		return text
	case held > 0:
		return "change nothing: no checked change keeps every rule. Say reach with its numbers, offer needs_a_yes[0] as a choice with what it would break (apply it only when the user says yes) and name one or two of user_options"
	}
	return "change nothing: no checked change brings the week closer. Say reach with its numbers and name one or two of user_options; do not ask an open question"
}
