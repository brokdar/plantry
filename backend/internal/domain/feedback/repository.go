package feedback

import (
	"context"
)

// Repository is the port adapters must implement for plate-feedback persistence.
type Repository interface {
	Upsert(ctx context.Context, f *PlateFeedback) error
	Get(ctx context.Context, plateID int64) (*PlateFeedback, error)
	Delete(ctx context.Context, plateID int64) error
}
