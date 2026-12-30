// Package foodrule holds the household's standing food rules: what is never
// eaten, or is wanted, at some meals of every week ("never fish on Fridays").
// The planner, the plan check and the assistant read them (planning.State).
package foodrule

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// MaxRules is the most rules a household has, MaxFood the longest food of one.
const MaxRules, MaxFood = 20, 60

// The classes a rule may name in place of a dish or an ingredient.
const (
	Meat = "meat"
	Fish = "fish"
)

// Weekdays are the days of a rule, in the order they are kept.
var Weekdays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// Rule is one standing rule.
type Rule struct {
	// Weekdays are mon..sun; every day when empty.
	Weekdays []string
	// SlotID is the meal; 0 is every meal for a never and the lunches and
	// dinners for a want.
	SlotID int64
	// Want asks for the food; else no meal of the rule holds it (never).
	Want bool
	// Food is a class (meat, fish, vegetarian, vegan), else the words of a dish
	// or an ingredient.
	Food string
}

// ClassOf is the class a word names, in English or German, "" for none.
func ClassOf(word string) string {
	word = diet.Fold(word)
	switch {
	case word == Meat || word == "fleisch":
		return Meat
	case word == Fish || word == "fisch":
		return Fish
	case strings.Contains(word, " "):
		return ""
	case strings.HasPrefix(word, "vegetari"):
		return string(diet.Vegetarian)
	case strings.HasPrefix(word, "vegan"):
		return string(diet.Vegan)
	}
	return ""
}

// wholeDiet reports whether the rule is about a vegetarian or vegan meal.
func (r Rule) wholeDiet() bool {
	return r.Food == string(diet.Vegetarian) || r.Food == string(diet.Vegan)
}

// Error is a refused list: the rule at Index is wrong, or clashes with the one
// at Other (-1 for none).
type Error struct {
	Index, Other int
	Err          error
}

func (e *Error) Error() string {
	if e.Other >= 0 {
		return fmt.Sprintf("rules %d and %d: %v", e.Other+1, e.Index+1, e.Err)
	}
	return fmt.Sprintf("rule %d: %v", e.Index+1, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// Repository stores the rules in their order.
type Repository interface {
	List(ctx context.Context) ([]Rule, error)
	Replace(ctx context.Context, rules []Rule) error
}

// Slots lists the household's meals.
type Slots interface {
	List(ctx context.Context, activeOnly bool) ([]slot.TimeSlot, error)
}

// Service reads and saves the rules.
type Service struct {
	repo  Repository
	slots Slots
	tx    domain.Transactor
}

// NewService creates a food rule service.
func NewService(repo Repository, slots Slots, tx domain.Transactor) *Service {
	return &Service{repo: repo, slots: slots, tx: tx}
}

// List returns the rules in the user's order.
func (s *Service) List(ctx context.Context) ([]Rule, error) { return s.repo.List(ctx) }

// Replace checks the whole list and saves it in place of the stored one, or
// refuses it (Error) and changes nothing.
func (s *Service) Replace(ctx context.Context, rules []Rule) error {
	if len(rules) > MaxRules {
		return fmt.Errorf("%w: %d, at most %d", domain.ErrTooManyFoodRules, len(rules), MaxRules)
	}
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		slots, err := s.slots.List(ctx, false)
		if err != nil {
			return err
		}
		out, err := check(rules, slots)
		if err != nil {
			return err
		}
		return s.repo.Replace(ctx, out)
	})
}

// check is the list as it is stored, or its first refusal (Error).
func check(rules []Rule, slots []slot.TimeSlot) (out []Rule, err error) {
	out = make([]Rule, len(rules))
	for i, r := range rules {
		if out[i], err = clean(r, slots); err != nil {
			return nil, &Error{Index: i, Other: -1, Err: err}
		}
		for j, o := range out[:i] {
			if same(o, out[i]) {
				return nil, &Error{Index: i, Other: j, Err: domain.ErrDuplicateFoodRule}
			}
			if clash(o, out[i], slots) || clash(out[i], o, slots) {
				return nil, &Error{Index: i, Other: j, Err: domain.ErrFoodRulesClash}
			}
		}
	}
	return out, nil
}

// clean is r as it is stored: its days in order, its food cleaned as data and a
// class by its name.
func clean(r Rule, slots []slot.TimeSlot) (Rule, error) {
	days := []string{}
	for _, d := range Weekdays {
		if slices.Contains(r.Weekdays, d) {
			days = append(days, d)
		}
	}
	for _, d := range r.Weekdays {
		if !slices.Contains(Weekdays, d) {
			return r, fmt.Errorf("%w: %q", domain.ErrInvalidFoodRuleDay, d)
		}
	}
	if r.SlotID != 0 && !slices.ContainsFunc(slots, func(s slot.TimeSlot) bool { return s.ID == r.SlotID }) {
		return r, fmt.Errorf("%w: %d", domain.ErrFoodRuleSlotUnknown, r.SlotID)
	}
	r.Weekdays, r.Food = days, food.Line(r.Food, MaxFood+1)
	if n := len([]rune(r.Food)); n > MaxFood || len(diet.Words(r.Food)) == 0 {
		return r, fmt.Errorf("%w: %d characters", domain.ErrInvalidFoodRuleFood, n)
	}
	if c := ClassOf(r.Food); c != "" {
		r.Food = c
	}
	if r.wholeDiet() && !r.Want {
		return r, fmt.Errorf("%w: never %s", domain.ErrInvalidFoodRuleFood, r.Food)
	}
	return r, nil
}

func same(a, b Rule) bool {
	return a.SlotID == b.SlotID && a.Want == b.Want && slices.Equal(a.Weekdays, b.Weekdays) && diet.Fold(a.Food) == diet.Fold(b.Food)
}

// clash reports whether bar rules out what want asks for: at every lunch and
// dinner one of which would be enough, or at one of the meals it means each of.
func clash(want, bar Rule, slots []slot.TimeSlot) bool {
	switch {
	case !want.Want:
		return false
	case bar.Want && (!bar.wholeDiet() || (want.Food != Meat && want.Food != Fish)):
		return false
	case !bar.Want && diet.Fold(want.Food) != diet.Fold(bar.Food):
		return false
	}
	open, barred := map[string]bool{}, map[string]bool{}
	for _, d := range Weekdays {
		for _, s := range slots {
			if !want.holds(d, s) {
				continue
			}
			unit := ""
			switch {
			case len(want.Weekdays) == 0: // one meal of the week
			case want.SlotID == 0: // one meal of the day
				unit = d
			default:
				unit = fmt.Sprintf("%s %d", d, s.ID)
			}
			if bar.holds(d, s) {
				barred[unit] = true
			} else {
				open[unit] = true
			}
		}
	}
	for unit := range barred {
		if !open[unit] {
			return true
		}
	}
	return false
}

// holds reports whether the rule means the meal s on the day.
func (r Rule) holds(day string, s slot.TimeSlot) bool {
	if r.SlotID == 0 && (!s.Active || (r.Want && s.Kind != slot.KindMeal)) {
		return false
	}
	return (r.SlotID == 0 || r.SlotID == s.ID) && (len(r.Weekdays) == 0 || slices.Contains(r.Weekdays, day))
}
