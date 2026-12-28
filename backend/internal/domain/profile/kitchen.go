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
	// MinutesByDay are the minutes of each day of the week, Monday first (as
	// CookDays), in place of the two above; empty when the household gave none.
	// nil in UpdateKitchen keeps the stored ones, an empty list clears them.
	MinutesByDay []int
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
	return c == 0 || c&(1<<mondayFirst(d)) != 0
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

// Allowance is the active minutes of weekday d (KIT-1), the one place that
// decides them: the day's own when the household gave minutes per day, else
// the weekend ones on Saturday, Sunday and a batch cook day (batch), else the
// weekday ones.
func (k Kitchen) Allowance(d time.Weekday, batch bool) int {
	switch {
	case len(k.MinutesByDay) == 7:
		return k.MinutesByDay[mondayFirst(d)]
	case d == time.Saturday || d == time.Sunday || batch:
		return k.MinutesWeekend
	}
	return k.MinutesWeekday
}

// LongestAllowance is the most active minutes any cook may take: of the days
// the household cooks on when it gave minutes per day.
func (k Kitchen) LongestAllowance() int {
	if len(k.MinutesByDay) == 0 {
		return max(k.MinutesWeekday, k.MinutesWeekend)
	}
	out := 0
	for d := range time.Weekday(7) {
		if CookDaysOf(k.CookDays).Cooks(d) {
			out = max(out, k.Allowance(d, false))
		}
	}
	return out
}

// mondayFirst is weekday d counted from Monday (0) to Sunday (6).
func mondayFirst(d time.Weekday) int { return (int(d) + 6) % 7 }

func (k Kitchen) validate() error {
	bad := func(msg string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidKitchen, msg) }
	if n := len(k.MinutesByDay); n != 0 && n != 7 {
		return bad(fmt.Sprintf("minutes for %d days: 7 are needed (Monday first), or none", n))
	}
	for _, m := range append([]int{k.MinutesWeekday, k.MinutesWeekend}, k.MinutesByDay...) {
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
// count, cooking-day list or list of minutes per day (nil) keeps the stored
// one: a client that does not know the setting (a tab opened before an update)
// must not reset the household's choice. An empty list of cooking days is
// refused (one stays); an empty list of minutes per day clears them.
func (s *Service) UpdateKitchen(ctx context.Context, k Kitchen) (*Profile, error) {
	if k.MinutesCount == "" || k.CookDays == nil || k.MinutesByDay == nil {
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
		if k.MinutesByDay == nil {
			k.MinutesByDay = cur.Kitchen.MinutesByDay
		}
	}
	k = k.normalised()
	if err := k.validate(); err != nil {
		return nil, err
	}
	return s.repo.UpdateKitchen(ctx, k)
}
