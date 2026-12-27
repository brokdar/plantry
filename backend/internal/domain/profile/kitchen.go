package profile

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
)

// Kitchen is what the household cooks with and how much time it has (KIT).
type Kitchen struct {
	// MinutesWeekday and MinutesWeekend are the active cooking time allowed
	// for one cook (KIT-1).
	MinutesWeekday int
	MinutesWeekend int
	// MinutesCount is which of a recipe's times the minutes count; "" reads
	// as CountPreparation.
	MinutesCount MinutesCount
	// CookDays are the days of the week the household cooks on, 0 = Monday
	// ... 6 = Sunday (as plan.shopping_day), ascending; at least one. nil in
	// UpdateKitchen keeps the stored days.
	CookDays []int
	// Skill is "" while unknown; an unknown skill counts as home cook (KIT-2).
	Skill Skill
	// Equipment is the tools present. Oven and stovetop are the default; a
	// tool not in the list counts as absent (KIT-3).
	Equipment []string
	// Heat is "" while unknown (KIT-5).
	Heat Heat
}

// MinutesCount says which of a recipe's times count against the kitchen
// minutes (KIT-1).
type MinutesCount string

const (
	// CountPreparation counts the preparation time only: the minutes somebody
	// has to do something. The default.
	CountPreparation MinutesCount = "preparation"
	// CountTotal counts preparation and cooking time together.
	CountTotal MinutesCount = "total"
)

// CookDays are the days of the week a household cooks on, one bit per day:
// bit 0 Monday ... bit 6 Sunday. 0 (a hand-built state) reads as every day.
type CookDays uint8

// EveryDay is the default: the household cooks on any day.
const EveryDay CookDays = 1<<7 - 1

// CookDaysOf is the set of days (0 = Monday ... 6 = Sunday); days outside
// the week are ignored (validate refuses them).
func CookDaysOf(days []int) CookDays {
	var c CookDays
	for _, d := range days {
		if d >= 0 && d < 7 {
			c |= 1 << d
		}
	}
	return c
}

// Days lists the set, Monday first; 0 lists every day.
func (c CookDays) Days() []int {
	if c == 0 {
		c = EveryDay
	}
	out := []int{}
	for d := range 7 {
		if c&(1<<d) != 0 {
			out = append(out, d)
		}
	}
	return out
}

// Cooks reports whether the household cooks on weekday d.
func (c CookDays) Cooks(d time.Weekday) bool {
	return c == 0 || c&(1<<((int(d)+6)%7)) != 0
}

// Skill is the household's cooking skill.
type Skill string

const (
	SkillBeginner  Skill = "beginner"
	SkillHomeCook  Skill = "home_cook"
	SkillConfident Skill = "confident"
)

// Heat is the household's tolerance for spicy food.
type Heat string

const (
	HeatNone   Heat = "none"
	HeatMild   Heat = "mild"
	HeatMedium Heat = "medium"
	HeatHot    Heat = "hot"
)

// Defaults of the time allowances (KIT-1).
const (
	DefaultMinutesWeekday = 30
	DefaultMinutesWeekend = 60
)

// Bounds of the kitchen data.
const (
	MinAllowanceMinutes = 5
	MaxAllowanceMinutes = 480
)

// EquipmentTools are the tools of the checklist (KIT-3).
var EquipmentTools = []string{
	"oven", "stovetop", "microwave", "air_fryer", "pressure_cooker", "slow_cooker",
	"blender", "food_processor", "stand_mixer", "wok", "grill",
}

// Allowance is the active minutes a cook may spend on a weekend day or on a
// batch cook day (KIT-1), else on a weekday.
func (k Kitchen) Allowance(weekend bool) int {
	if weekend {
		return k.MinutesWeekend
	}
	return k.MinutesWeekday
}

func (k Kitchen) validate() error {
	bad := func(msg string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidKitchen, msg) }
	for _, m := range []int{k.MinutesWeekday, k.MinutesWeekend} {
		if m < MinAllowanceMinutes || m > MaxAllowanceMinutes {
			return bad(fmt.Sprintf("minutes must be between %d and %d", MinAllowanceMinutes, MaxAllowanceMinutes))
		}
	}
	switch k.MinutesCount {
	case CountPreparation, CountTotal:
	default:
		return bad("unknown minutes count")
	}
	if len(k.CookDays) == 0 {
		return fmt.Errorf("%w: %w", domain.ErrInvalidKitchen, domain.ErrNoCookDay)
	}
	for i, d := range k.CookDays {
		if d < 0 || d > 6 || slices.Contains(k.CookDays[:i], d) {
			return bad(fmt.Sprintf("unknown or repeated cooking day %d (0 = Monday ... 6 = Sunday)", d))
		}
	}
	switch k.Skill {
	case "", SkillBeginner, SkillHomeCook, SkillConfident:
	default:
		return bad("unknown skill")
	}
	switch k.Heat {
	case "", HeatNone, HeatMild, HeatMedium, HeatHot:
	default:
		return bad("unknown heat")
	}
	for i, t := range k.Equipment {
		if !slices.Contains(EquipmentTools, t) || slices.Contains(k.Equipment[:i], t) {
			return bad("unknown or repeated equipment " + t)
		}
	}
	return nil
}

// normalised turns a nil equipment list into an empty one and a missing
// minutes count into the default.
func (k Kitchen) normalised() Kitchen {
	if k.MinutesCount == "" {
		k.MinutesCount = CountPreparation
	}
	if k.Equipment == nil {
		k.Equipment = []string{}
	}
	return k
}

// UpdateKitchen validates and persists the kitchen data. A missing minutes
// count or cooking-day list (nil) keeps the stored one: a client that does not
// know the setting (a tab opened before an update) must not reset the
// household's choice. An empty list is refused: one cooking day stays.
func (s *Service) UpdateKitchen(ctx context.Context, k Kitchen) (*Profile, error) {
	if k.MinutesCount == "" || k.CookDays == nil {
		cur, err := s.Get(ctx)
		if err != nil {
			return nil, err
		}
		if k.MinutesCount == "" {
			k.MinutesCount = cur.Kitchen.MinutesCount
		}
		if k.CookDays == nil {
			k.CookDays = cur.Kitchen.CookDays
		}
	}
	k = k.normalised()
	if err := k.validate(); err != nil {
		return nil, err
	}
	return s.repo.UpdateKitchen(ctx, k)
}
