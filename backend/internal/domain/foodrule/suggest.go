package foodrule

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// maxSuggested is the most rules suggested at once.
const maxSuggested = 10

// Suggestion is a rule read in the household's notes. Only the user saves it.
type Suggestion struct {
	Rule
	// Quote is the words of the notes the rule comes from.
	Quote string
	// Illness marks what may stand for an allergy or intolerance the notes speak
	// of: a food rule is no protection from one, so it is not offered.
	Illness bool
	// Allergen reports a never of an allergen group (nuts) at every meal of every
	// day: the notes name no allergy, but there may be one. Nobody is allergic on
	// Fridays only.
	Allergen bool
}

// Suggestions are the rules the household could save. Allergy reports that one
// was left out as an Illness.
type Suggestions struct {
	Items   []Suggestion
	Allergy bool
}

// Reader reads rules in the notes (planning.LLMExtractor).
type Reader interface {
	// Ready fails with domain.ErrAIProviderMissing without a provider.
	Ready(ctx context.Context) error
	// ReadNotes is given the meals a rule may name and the notes cleaned as data;
	// domain.ErrNotesUnread is an answer nobody can use.
	ReadNotes(ctx context.Context, slots []slot.TimeSlot, today time.Time, notes string) ([]Suggestion, error)
	// Version is the prompt version for the run log.
	Version() string
}

// Suggester finds rules in the stored notes to the assistant.
type Suggester struct {
	Rules   *Service
	Profile interface {
		Get(ctx context.Context) (*profile.Profile, error)
	}
	Reader   Reader
	Recorder *airun.Recorder
	Now      func() time.Time
}

// Suggest reads the notes and returns the rules in them the household could
// save. It saves nothing. Without notes no model is asked.
func (s *Suggester) Suggest(ctx context.Context) (out Suggestions, err error) {
	p, err := s.Profile.Get(ctx)
	if err != nil {
		return out, err
	}
	if p.SystemPrompt == nil {
		return out, nil
	}
	notes := food.Notes(*p.SystemPrompt, profile.MaxNotesRunes)
	if notes == "" {
		return out, nil
	}
	if err := s.Reader.Ready(ctx); err != nil {
		return out, err
	}
	slots, err := s.Rules.slots.List(ctx, false)
	if err != nil {
		return out, err
	}
	inUse := slices.DeleteFunc(slices.Clone(slots), func(sl slot.TimeSlot) bool { return !sl.Active })
	found, err := s.read(ctx, inUse, notes)
	if errors.Is(err, domain.ErrAIProviderFailed) {
		return out, fmt.Errorf("%w: %v", domain.ErrNotesUnread, err) // its own message is about a plan
	}
	if err != nil {
		return out, err
	}
	return s.Rules.offer(ctx, found, slots)
}

// read is one model call, logged as a run of its own.
func (s *Suggester) read(ctx context.Context, slots []slot.TimeSlot, notes string) ([]Suggestion, error) {
	ctx, run := s.Recorder.Start(ctx, airun.Start{Kind: airun.KindNoteRules, PromptVersion: s.Reader.Version()})
	found, err := s.Reader.ReadNotes(ctx, slots, s.Now(), notes)
	switch {
	case err == nil:
		run.Finish(ctx, airun.StatusOK, "")
	case ctx.Err() != nil:
		run.Finish(ctx, airun.StatusCancelled, "")
	default:
		key, _ := domain.MessageKey(err, "food_rule")
		run.Finish(ctx, airun.StatusError, key)
	}
	return found, err
}

// offer leaves out what the list would refuse beside the saved rules, or has
// already, and what a food rule must not stand for.
func (s *Service) offer(ctx context.Context, found []Suggestion, slots []slot.TimeSlot) (out Suggestions, err error) {
	saved, err := s.repo.List(ctx)
	if err != nil {
		return out, err
	}
	for _, f := range found {
		if f.Illness {
			out.Allergy = true
			continue
		}
		if f.Rule, err = clean(f.Rule, slots); err != nil || len(out.Items) == maxSuggested ||
			slices.ContainsFunc(saved, func(r Rule) bool { return same(r, f.Rule) || clash(r, f.Rule, slots) || clash(f.Rule, r, slots) }) ||
			slices.ContainsFunc(out.Items, func(o Suggestion) bool { return same(o.Rule, f.Rule) }) {
			continue
		}
		f.Allergen = barsAllergen(f.Rule)
		out.Items = append(out.Items, f)
	}
	return out, nil
}

// barsAllergen is Suggestion.Allergen.
func barsAllergen(r Rule) bool {
	return !r.Want && len(r.Weekdays) == 0 && r.SlotID == 0 && len(gates.RestrictionAllergens(r.Food)) > 0
}

// Offer is r as it would be saved behind the saved rules; it saves nothing. A
// refusal comes with the saved rules at fault: the one r equals or contradicts,
// or two that contradict each other.
func (s *Service) Offer(ctx context.Context, r Rule) (out Suggestion, atFault []Rule, err error) {
	saved, err := s.repo.List(ctx)
	if err != nil {
		return out, nil, err
	}
	slots, err := s.slots.List(ctx, false)
	if err != nil {
		return out, nil, err
	}
	if len(saved) >= MaxRules {
		return out, nil, domain.ErrTooManyFoodRules
	}
	if r.SlotID != 0 && !slices.ContainsFunc(slots, func(sl slot.TimeSlot) bool { return sl.ID == r.SlotID && sl.Active }) {
		return out, nil, fmt.Errorf("%w: %d", domain.ErrFoodRuleSlotUnknown, r.SlotID)
	}
	all, err := check(append(slices.Clone(saved), r), slots)
	var bad *Error
	if errors.As(err, &bad) {
		for _, i := range []int{bad.Other, bad.Index} {
			if i >= 0 && i < len(saved) {
				atFault = append(atFault, saved[i])
			}
		}
	}
	if err != nil {
		return out, atFault, err
	}
	r = all[len(saved)]
	return Suggestion{Rule: r, Allergen: barsAllergen(r)}, nil, nil
}
