package agent

import (
	"context"
	"fmt"
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// The model reads the verdict the plan page shows (planning.Verdicts, taken
// from the same plan read as GET /api/plan), never a judgment of its own: a
// week or day "fits", is "near" or "off" exactly where the page says so, and
// a break the user chose to keep is marked kept.

// verdictOut is the week's verdict in get_plan: the state, the counts, the
// week figures that are not ok and each judged day.
type verdictOut struct {
	State          string          `json:"state"`
	KcalDaysOff    int             `json:"kcal_days_off,omitempty"`
	ProteinDaysLow int             `json:"protein_days_low,omitempty"`
	Kept           int             `json:"kept,omitempty"`
	Figures        []figureOut     `json:"figures,omitempty"`
	Days           []dayVerdictOut `json:"days"`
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

// verdictOf is the verdict of p as the model reads it; nil when the plan has
// none (no kcal target).
func verdictOf(p *planview.Plan) *verdictOut {
	if p.Verdict == nil {
		return nil
	}
	v := &verdictOut{
		State: p.Verdict.State, KcalDaysOff: p.Verdict.KcalDaysOff, ProteinDaysLow: p.Verdict.ProteinDaysLow,
		Kept: p.Verdict.Kept, Figures: notOK(p.Verdict.Figures), Days: []dayVerdictOut{},
	}
	for _, d := range p.Days {
		if d.Verdict != nil {
			v.Days = append(v.Days, dayVerdictOut{Date: d.Date.Format("2006-01-02"), State: d.Verdict.State, Figures: notOK(d.Verdict.Figures)})
		}
	}
	return v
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

// verdictLine is the plan state's line on the week: the page's verdict and
// how many breaks the user keeps. "" when there is neither.
func verdictLine(week *planning.WeekVerdict, kept int) string {
	s := ""
	if week != nil {
		s = fmt.Sprintf("Week as the plan page judges it: %s.", week.State)
	}
	if kept > 0 {
		if s != "" {
			s += " "
		}
		s += fmt.Sprintf("Kept by the user: %d (their choice, not open: leave them).", kept)
	}
	if s == "" {
		return ""
	}
	return s + "\n"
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
