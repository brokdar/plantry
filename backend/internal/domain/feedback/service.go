package feedback

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// PlateReader loads a plate (with its components) by ID.
type PlateReader interface {
	Get(ctx context.Context, id int64) (*plate.Plate, error)
}

// Service records and deletes per-plate feedback. Feedback never touches
// foods: eating history is derived from plates (D16, D17).
type Service struct {
	tx     domain.Transactor
	repo   Repository
	plates PlateReader
	taste  Rater
	trials TrialArchiver
}

// TrialArchiver archives the recipes among ids that were on trial on the
// given day (food.Service.ArchiveDisliked, NEW-4).
type TrialArchiver interface {
	ArchiveDisliked(ctx context.Context, ids []int64, day time.Time) ([]food.ArchivedTrial, error)
}

// WithTrials sets the trial archiver and returns s.
func (s *Service) WithTrials(t TrialArchiver) *Service {
	s.trials = t
	return s
}

// Rater learns from a plate's rating (taste.Service.Rating); old is the
// previous status ("" when unrated).
type Rater interface {
	Rating(ctx context.Context, p *plate.Plate, old, status string) error
}

// WithTaste sets the taste learner and returns s.
func (s *Service) WithTaste(r Rater) *Service {
	s.taste = r
	return s
}

// NewService constructs a feedback service.
func NewService(tx domain.Transactor, repo Repository, plates PlateReader) *Service {
	return &Service{tx: tx, repo: repo, plates: plates}
}

// RecordFeedback upserts feedback for a plate. Loved and disliked teach the
// taste model (WithTaste); the writes share one transaction.
func (s *Service) RecordFeedback(ctx context.Context, plateID int64, status Status, note *string) (*PlateFeedback, error) {
	if !status.Valid() {
		return nil, fmt.Errorf("%w: %q", domain.ErrInvalidFeedbackStatus, status)
	}

	p, err := s.plates.Get(ctx, plateID)
	if err != nil {
		return nil, err
	}

	fb := &PlateFeedback{PlateID: plateID, Status: status, Note: note}
	err = s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repo.Upsert(ctx, fb); err != nil {
			return err
		}
		if s.taste != nil {
			old := ""
			if p.Feedback != nil {
				old = p.Feedback.Status
			}
			if err := s.taste.Rating(ctx, p, old, string(status)); err != nil {
				return err
			}
		}
		// A disliked first cooking archives a trial recipe: one still on trial
		// on the plate's day (NEW-4).
		if status == StatusDisliked && s.trials != nil {
			if fb.ArchivedTrials, err = s.trials.ArchiveDisliked(ctx, recipeIDs(p), p.Date); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return fb, nil
}

// recipeIDs lists the plate's recipes, each once.
func recipeIDs(p *plate.Plate) []int64 {
	var out []int64
	for _, c := range p.Components {
		if !c.IsLeaf() && !slices.Contains(out, c.FoodID) {
			out = append(out, c.FoodID)
		}
	}
	return out
}

// DeleteFeedback removes the feedback row for a plate.
func (s *Service) DeleteFeedback(ctx context.Context, plateID int64) error {
	return s.repo.Delete(ctx, plateID)
}
