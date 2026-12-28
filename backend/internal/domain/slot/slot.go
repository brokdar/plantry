package slot

// Kind says what a slot's plates must hold: a full meal needs a main, a
// light meal (breakfast, snack) takes anything.
type Kind string

const (
	KindLight Kind = "light"
	KindMeal  Kind = "meal"
)

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool { return k == KindLight || k == KindMeal }

// TimeSlot is a named meal time (e.g. breakfast, lunch). Users define their own.
type TimeSlot struct {
	ID        int64
	NameKey   string
	Icon      string
	SortOrder int
	Active    bool
	// Kind defaults to KindMeal when empty on create and update.
	Kind Kind
	// BandMinPct and BandMaxPct are the slot's own energy band, in percent of
	// the day's target; both nil means the default band (see DefaultBand).
	BandMinPct, BandMaxPct *float64
	// TakesBatch says whether a batch of a lunch or dinner dish may feed this
	// meal. Without it a lunch or dinner is cooked for its own meal (or made
	// without heat) and a breakfast or snack is no lunch or dinner dish at all.
	// nil means yes on create and the stored value on update.
	TakesBatch *bool
}

// AllowsBatch reports TakesBatch, yes when it is not set.
func (s *TimeSlot) AllowsBatch() bool { return s.TakesBatch == nil || *s.TakesBatch }
