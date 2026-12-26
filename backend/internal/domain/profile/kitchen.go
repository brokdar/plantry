package profile

import (
	"context"
	"fmt"
	"slices"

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
// count keeps the stored one: a client that does not know the setting (a tab
// opened before an update) must not reset the household's choice.
func (s *Service) UpdateKitchen(ctx context.Context, k Kitchen) (*Profile, error) {
	if k.MinutesCount == "" {
		cur, err := s.Get(ctx)
		if err != nil {
			return nil, err
		}
		k.MinutesCount = cur.Kitchen.MinutesCount
	}
	k = k.normalised()
	if err := k.validate(); err != nil {
		return nil, err
	}
	return s.repo.UpdateKitchen(ctx, k)
}
