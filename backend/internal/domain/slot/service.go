package slot

import (
	"context"
	"fmt"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
)

// Service holds business logic for time slots.
type Service struct {
	repo Repository
	tx   domain.Transactor
}

// WithTx makes SetBands one unit of work.
func (s *Service) WithTx(tx domain.Transactor) *Service {
	s.tx = tx
	return s
}

// NewService creates a slot service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) validate(t *TimeSlot) error {
	if t.NameKey == "" {
		return fmt.Errorf("%w: name_key required", domain.ErrInvalidInput)
	}
	if t.Icon == "" {
		return fmt.Errorf("%w: icon required", domain.ErrInvalidInput)
	}
	if t.Kind == "" {
		t.Kind = KindMeal
	}
	if !t.Kind.Valid() {
		return fmt.Errorf("%w: kind must be light or meal", domain.ErrInvalidInput)
	}
	return nil
}

// checkSameDish refuses a run of days the slot cannot have: one day is no run,
// and only a lunch or dinner that takes leftovers can eat one batch for days.
func checkSameDish(t *TimeSlot) error {
	n := t.SameDish()
	switch {
	case n == 0:
		return nil
	case n < 2 || n > MaxSameDishDays:
		return fmt.Errorf("%w: %d days, must be 0 or 2 to %d", domain.ErrInvalidSameDish, n, MaxSameDishDays)
	case t.Kind == KindLight:
		return fmt.Errorf("%w: only a lunch or dinner eats a batch for days", domain.ErrInvalidSameDish)
	case !t.AllowsBatch():
		return fmt.Errorf("%w: the meal takes no leftovers", domain.ErrInvalidSameDish)
	}
	return nil
}

// Create validates and persists a new time slot.
func (s *Service) Create(ctx context.Context, t *TimeSlot) error {
	if err := s.validate(t); err != nil {
		return err
	}
	if err := checkSameDish(t); err != nil {
		return err
	}
	return s.repo.Create(ctx, t)
}

// Get retrieves a time slot by ID.
func (s *Service) Get(ctx context.Context, id int64) (*TimeSlot, error) {
	return s.repo.Get(ctx, id)
}

// Update validates and persists changes.
func (s *Service) Update(ctx context.Context, t *TimeSlot) error {
	if err := s.validate(t); err != nil {
		return err
	}
	// The band is changed only through SetBands and ApplyPreset: an update of
	// the slot keeps it.
	old, err := s.repo.Get(ctx, t.ID)
	if err != nil {
		return err
	}
	t.BandMinPct, t.BandMaxPct = old.BandMinPct, old.BandMaxPct
	if t.TakesBatch == nil {
		t.TakesBatch = old.TakesBatch
	}
	if t.SameDishDays == nil {
		t.SameDishDays = old.SameDishDays
	}
	if err := checkSameDish(t); err != nil {
		return err
	}
	return s.repo.Update(ctx, t)
}

// Delete removes a time slot by ID. Returns ErrInUse if any plate references it.
func (s *Service) Delete(ctx context.Context, id int64) error {
	count, err := s.repo.CountPlatesUsing(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: time slot %d is used by %d plates", domain.ErrInUse, id, count)
	}
	return s.repo.Delete(ctx, id)
}

// List returns time slots, ordered by sort_order then id.
func (s *Service) List(ctx context.Context, activeOnly bool) ([]TimeSlot, error) {
	return s.repo.List(ctx, activeOnly)
}
