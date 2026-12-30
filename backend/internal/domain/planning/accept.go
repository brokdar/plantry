package planning

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// AcceptKey identifies a break of a rule the user may accept: the rule and
// what causes it, never a row id, so the same break is the same key after a
// move, an undo or a regenerate gave its plate or batch a new id.
//
//   - a dated rule (too many cooking times, a day's or meal's kcal, a day's
//     protein): rule, code, date and meal;
//   - a rule about a food (a repeated dish, a food outside the diet, an
//     extra): also the food, so another dish on the same meal asks again;
//   - a food rule of the household: also the rule in words;
//   - a rule of the whole week: rule and code;
//   - a day under its range with a meal still empty (IsOpenDay): also
//     "open", so keeping it never keeps the finished day's own S2.
//
// How bad the break was when accepted is not part of the key: it is the
// acceptance's Level (see Accepted.Covers).
func AcceptKey(is Issue) string {
	switch is.Rule {
	case "S9", "S8", "S6", "S6b":
		return IssueKey(is) // already without row ids
	}
	var slot int64
	if is.SlotID != nil {
		slot = *is.SlotID
	}
	key := fmt.Sprintf("%s|%s|%s|%d", is.Rule, is.Code, is.Date, slot)
	if id := paramID(is, "food_id"); id != 0 {
		key += fmt.Sprintf("|%d", id)
	}
	if IsOpenDay(is) {
		key += "|open"
	}
	if a, ok := is.Params["allergen"].(string); ok && a != "" {
		key += "|" + a // one food may hold several listed allergens
	}
	if r, ok := is.Params["food_rule"].(string); ok && r != "" {
		key += "|" + r // the rule as it was accepted: a changed one asks again
	}
	return key
}

// paramID reads an id from an issue's params, as the checker set it or as
// JSON decoded it.
func paramID(is Issue, k string) int64 {
	switch v := is.Params[k].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

// Acceptance is a break of a rule the user accepted: Keep on the notice of
// the edit that opened it.
type Acceptance struct {
	// Key is the AcceptKey of the accepted issue.
	Key string
	// Level is the issue's Badness when it was accepted; nil for a rule that
	// is either broken or not.
	Level *float64
}

// Accept is the acceptance of is as it stands.
func Accept(is Issue) Acceptance {
	a := Acceptance{Key: AcceptKey(is)}
	if b, ok := Badness(is); ok {
		a.Level = &b
	}
	return a
}

// Accepted are the acceptances of one plan window by key. A nil map accepts
// nothing.
type Accepted map[string]Acceptance

// Covers reports whether the user accepted is: its break was accepted and is
// not worse than it was then by a real step (WorseStep, the measure of
// "worsened"). A day accepted with two cooking times asks again at three; a
// day accepted 300 kcal under its range asks again 350 under, not 320 under.
func (a Accepted) Covers(is Issue) bool {
	acc, ok := a[AcceptKey(is)]
	if !ok {
		return false
	}
	b, measured := Badness(is)
	return !measured || acc.Level == nil || b < *acc.Level+WorseStep(is.Code)-1e-9
}

// Diff is DiffIssues without what the user accepted: an issue that only
// looks new because its plate or batch got a new id (the same break was open
// before), and an issue that got worse but stays within what was accepted.
// A break that was not open before is new whatever was accepted: the
// acceptance belongs to an earlier break.
func (a Accepted) Diff(before, after []Issue) IssueDiff {
	if len(a) == 0 {
		return DiffIssues(before, after)
	}
	return DiffAccepted(before, after, func(Issue) Accepted { return a })
}

// DiffAccepted is Accepted.Diff for issues of several plan windows: of
// returns the acceptances of the window an issue belongs to, so a break
// accepted in one week never covers the same rule in another.
func DiffAccepted(before, after []Issue, of func(Issue) Accepted) IssueDiff {
	d := DiffIssues(before, after)
	open := make(map[string]bool, len(before))
	for _, is := range before {
		open[AcceptKey(is)] = true
	}
	out := IssueDiff{}
	for _, is := range d.New {
		if !of(is).Covers(is) || !open[AcceptKey(is)] {
			out.New = append(out.New, is)
		}
	}
	for _, c := range d.Worsened {
		if !of(c.After).Covers(c.After) {
			out.Worsened = append(out.Worsened, c)
		}
	}
	return out
}

// withoutAccepted drops from still, the hard issues a finished plan holds,
// those the user accepted that the run left no worse (keptAccepted): a break
// on plates the run keeps does not make it fail.
func (s *Service) withoutAccepted(ctx context.Context, start time.Time, before, still []Issue) []Issue {
	if s.d.Accepted == nil || len(still) == 0 {
		return still
	}
	acc, err := s.d.Accepted(ctx, start)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "plan.run.accepted read failed", "error", err)
		return still
	}
	return slices.DeleteFunc(still, func(is Issue) bool { return keptAccepted(acc, before, is) })
}

// keptAccepted reports whether is, open after a run, is a break the user
// accepted that the run only kept: it was open before the run, is no worse
// than it was then, and no worse than what was accepted. A break the run
// opened or made worse is the run's, accepted or not.
func keptAccepted(acc Accepted, before []Issue, is Issue) bool {
	if !acc.Covers(is) {
		return false
	}
	for _, b := range before {
		if AcceptKey(b) == AcceptKey(is) {
			return !Worsened(b, is)
		}
	}
	return false
}

// AcceptStore keeps the accepted breaks per plan window (plan_issue_accepts).
// Every method joins the unit of work in ctx.
type AcceptStore interface {
	// List returns the acceptances of the window starting on start.
	List(ctx context.Context, start time.Time) (Accepted, error)
	// Put stores a, replacing the acceptance of the same key.
	Put(ctx context.Context, start time.Time, a Acceptance) error
	// Delete removes the acceptance of key; none is no error.
	Delete(ctx context.Context, start time.Time, key string) error
	// Windows lists the starts of the windows that hold an acceptance.
	Windows(ctx context.Context) ([]time.Time, error)
}
