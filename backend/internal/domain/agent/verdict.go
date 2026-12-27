package agent

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// The model reads the verdict the plan page shows (planning.Verdicts, taken
// from the same plan read as GET /api/plan), never a judgment of its own: the
// calories and macros of a week or day "fit", are "near", "off" or (a week)
// "unjudged" exactly where the page says so. A figure the user chose to keep
// is marked kept, and where only kept figures are left the state is "kept",
// never "fits". The breaks of the other hard rules stand beside that state as
// counts, never in it, so an open diet break is not read as calories off.

// verdictOut is the week's verdict in get_plan: the state of the calories and
// macros, the counts, the week figures that are not ok and each judged day.
type verdictOut struct {
	State          string `json:"state"`
	KcalDaysOff    int    `json:"kcal_days_off,omitempty"`
	ProteinDaysLow int    `json:"protein_days_low,omitempty"`
	// UnjudgedDays: planned days not judged (a meal still empty, a food
	// without nutrition data); Breaks and BreaksKept: open and kept breaks of
	// the other hard rules (diet, cooking times, a dish repeated, a plate
	// where nobody is home).
	UnjudgedDays int             `json:"unjudged_days,omitempty"`
	Breaks       int             `json:"breaks,omitempty"`
	BreaksKept   int             `json:"breaks_kept,omitempty"`
	Kept         int             `json:"kept,omitempty"`
	Figures      []figureOut     `json:"figures,omitempty"`
	Days         []dayVerdictOut `json:"days"`
}

type dayVerdictOut struct {
	Date    string      `json:"date"`
	State   string      `json:"state"`
	Figures []figureOut `json:"figures,omitempty"`
}

// figureOut is a judged figure that is not ok. A rule code never reaches the
// model: UnderMinimum says the one thing it adds (the day's energy minimum).
type figureOut struct {
	Quantity     string  `json:"quantity"`
	State        string  `json:"state"`
	Value        float64 `json:"value"`
	Target       float64 `json:"target,omitempty"`
	Low          float64 `json:"low,omitempty"`
	High         float64 `json:"high,omitempty"`
	Unit         string  `json:"unit"`
	UnderMinimum bool    `json:"under_minimum,omitempty"`
	Near         bool    `json:"near,omitempty"`
	Kept         bool    `json:"kept,omitempty"`
}

// notOK are the figures of a verdict that are low or high, kept ones included.
func notOK(figures []planning.Figure) []figureOut {
	var out []figureOut
	for _, f := range figures {
		if f.State == planning.FigureOK {
			continue
		}
		out = append(out, figureOut{
			Quantity: f.Quantity, State: f.State, Value: f.Value, Target: f.Target, Low: f.Low, High: f.High, Unit: f.Unit,
			UnderMinimum: f.Hard, Near: f.Near, Kept: f.Kept,
		})
	}
	return out
}

// stateKept is the state the model reads where the plan page's verdict is
// "fits" only because the user keeps what is off. The page shows such a day
// calm; the assistant must never tell the user that it fits, so the model is
// not given the word. A figure under the day's minimum stays under_minimum.
const stateKept = "kept"

// modelState is a verdict state as the model reads it.
func modelState(state string, kept bool) string {
	if state == planning.VerdictFits && kept {
		return stateKept
	}
	return state
}

func anyKept(figures []planning.Figure) bool {
	return slices.ContainsFunc(figures, func(f planning.Figure) bool { return f.Kept })
}

// verdictOf is the verdict of p as the model reads it; nil when the plan has
// none (no kcal target).
func verdictOf(p *planview.Plan) *verdictOut {
	if p.Verdict == nil {
		return nil
	}
	w := p.Verdict
	v := &verdictOut{
		State: modelState(figureState(*w), w.Kept > 0), KcalDaysOff: w.KcalDaysOff, ProteinDaysLow: w.ProteinDaysLow,
		UnjudgedDays: w.UnjudgedDays, Breaks: w.Breaks, BreaksKept: w.BreaksKept, Kept: w.Kept, Figures: notOK(w.Figures), Days: []dayVerdictOut{},
	}
	for _, d := range p.Days {
		if d.Verdict != nil {
			v.Days = append(v.Days, dayVerdictOut{
				Date: d.Date.Format("2006-01-02"), State: modelState(d.Verdict.State, anyKept(d.Verdict.Figures)), Figures: notOK(d.Verdict.Figures),
			})
		}
	}
	return v
}

// planNumbers are what the reply lint knows of the plan page's verdict when a
// turn begins: goals are the numbers the household plans against (targets,
// ranges, the day's minimum), figures the measured ones (the week's average,
// a day's kcal), keptDays the weekdays ("Tue") of the breaks the user keeps.
type planNumbers struct {
	goals, figures, keptDays map[string]bool
}

// planNumbersOf reads them from the board; the zero value without one.
func planNumbersOf(p *planview.Plan) planNumbers {
	out := planNumbers{goals: map[string]bool{}, figures: map[string]bool{}, keptDays: map[string]bool{}}
	if p == nil {
		return out
	}
	num := func(set map[string]bool, v float64) {
		if v != 0 {
			set[normNumber(strconv.FormatFloat(v, 'f', -1, 64))] = true
		}
	}
	read := func(figures []planning.Figure) (kept bool) {
		for _, f := range figures {
			num(out.figures, f.Value)
			num(out.goals, f.Target)
			num(out.goals, f.Low)
			num(out.goals, f.High)
			kept = kept || f.Kept
		}
		return kept
	}
	if t := p.Targets; t != nil {
		for _, v := range []float64{t.Kcal, t.ProteinG, t.FatG, t.CarbsG} {
			num(out.goals, math.Round(v))
		}
	}
	if p.Verdict != nil {
		read(p.Verdict.Figures)
	}
	for _, d := range p.Days {
		if d.Verdict != nil && read(d.Verdict.Figures) {
			out.keptDays[d.Date.Weekday().String()[:3]] = true
		}
	}
	for _, is := range slices.Concat(p.Issues, p.Soft) {
		if d, err := time.Parse(time.DateOnly, is.Date); err == nil && p.Accepted.Covers(is) {
			out.keptDays[d.Weekday().String()[:3]] = true
		}
	}
	return out
}

// planIssueOut is an issue with its kept mark: true while the user accepted
// this break and it did not get worse (planning.Accepted.Covers).
type planIssueOut struct {
	planning.Issue
	Kept bool `json:"kept,omitempty"`
}

func keptIssues(issues []planning.Issue, acc planning.Accepted) []planIssueOut {
	out := make([]planIssueOut, len(issues))
	for i, is := range issues {
		out[i] = planIssueOut{Issue: is, Kept: acc.Covers(is)}
	}
	return out
}

// markKept sets kept on the compact issues (planning.Evaluation.Compact keeps
// their order) that acc covers.
func markKept(compact map[string]any, issues []planning.Issue, acc planning.Accepted) {
	list, _ := compact["issues"].([]any)
	if len(list) != len(issues) {
		return
	}
	for i, is := range issues {
		if m, ok := list[i].(map[string]any); ok && acc.Covers(is) {
			m["kept"] = true
		}
	}
}

// openIssues are issues without the breaks the user chose to keep.
func openIssues(issues []planning.Issue, acc planning.Accepted) (open []planning.Issue, kept int) {
	for _, is := range issues {
		if acc.Covers(is) {
			kept++
			continue
		}
		open = append(open, is)
	}
	return open, kept
}

// verdictLine is the plan state's line on the week: the page's verdict, which
// is about calories and macros only (the other rules are the open issues
// counted beside it), and how many breaks the user keeps. "" when there is
// neither.
func verdictLine(week *planning.WeekVerdict, kept int) string {
	s := ""
	if week != nil {
		kept = max(kept, week.Kept+week.BreaksKept)
		s = fmt.Sprintf("The week's calories and macros, as the plan page judges them: %s.", modelState(figureState(*week), week.Kept > 0))
		if week.UnjudgedDays > 0 {
			s += fmt.Sprintf(" Planned days not judged (a meal still empty or a food without nutrition data): %d.", week.UnjudgedDays)
		}
	}
	if kept > 0 {
		if s != "" {
			s += " "
		}
		s += fmt.Sprintf("Kept by the user: %d (a deviation they chose to keep: it is not fine, never say it fits; do not fix it unless asked, never make it worse).", kept)
	}
	if s == "" {
		return ""
	}
	return s + "\n"
}

// figureState is the state of the week's calories and macros: the verdict's
// state without its open breaks of the other hard rules, which stand beside
// it (without an open break the two are the same).
func figureState(w planning.WeekVerdict) string {
	if w.Breaks > 0 {
		return w.FigureState()
	}
	return w.State
}

// figuresFit reports whether the week's calories and macros fit, whatever
// breaks of the other hard rules are open beside them (the plan state and
// find_week_ways name those apart). A week not judged as a whole does not.
func figuresFit(w planning.WeekVerdict) bool {
	return figureState(w) == planning.VerdictFits
}

// figureOf is the figure of quantity among a verdict's figures, and whether
// the verdict judges it.
func figureOf(figures []planning.Figure, quantity string) (planning.Figure, bool) {
	i := slices.IndexFunc(figures, func(f planning.Figure) bool { return f.Quantity == quantity })
	if i < 0 {
		return planning.Figure{}, false
	}
	return figures[i], true
}

// keptIn are the breaks the user keeps in the chat window w; nil without
// a reader or when it fails (nothing then counts as kept).
func keptIn(ctx context.Context, svc Services, w window.Window) planning.Accepted {
	if by := acceptedIn(ctx, svc, w); by != nil {
		return by(planning.Issue{})
	}
	return nil
}
