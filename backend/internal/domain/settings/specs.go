package settings

import "github.com/jaltszeimer/plantry/backend/internal/domain/airun"

// registry defines every setting the app knows about. Unknown keys are
// rejected by the service. Order matters only for List.
var registry = []Spec{
	{
		Key:        KeyAIProvider,
		Kind:       KindEnum,
		EnvVar:     "PLANTRY_AI_PROVIDER",
		AllowEmpty: true,
		Enum:       []string{"", "openai", "anthropic", "fake"},
	},
	{
		Key:        KeyAIModel,
		Kind:       KindString,
		EnvVar:     "PLANTRY_AI_MODEL",
		AllowEmpty: true,
	},
	{
		Key:        KeyAIAPIKey,
		Kind:       KindString,
		Encrypted:  true,
		EnvVar:     "PLANTRY_AI_API_KEY",
		AllowEmpty: true,
	},
	{
		Key:     KeyAIRateLimit,
		Kind:    KindInt,
		EnvVar:  "PLANTRY_AI_RATE_LIMIT_PER_MIN",
		Default: "10",
	},
	{
		Key:        KeyAIFakeScript,
		Kind:       KindString,
		EnvVar:     "PLANTRY_AI_FAKE_SCRIPT",
		AllowEmpty: true,
	},
	{
		Key:        KeyFDCAPIKey,
		Kind:       KindString,
		Encrypted:  true,
		EnvVar:     "PLANTRY_FDC_API_KEY",
		AllowEmpty: true,
	},
	{
		Key:     KeyPlanAnchor,
		Kind:    KindEnum,
		Enum:    []string{"today", "next_shopping_day"},
		Default: "next_shopping_day",
	},
	{
		Key:      KeyPlanShoppingDay,
		Kind:     KindInt,
		Default:  "0",
		HasRange: true,
		Min:      0,
		Max:      6,
	},
	{
		Key:     KeySetupCompleted,
		Kind:    KindBool,
		Default: "false",
	},
	{
		Key:      KeyPlanMaxCookOccasionsPerDay,
		Kind:     KindInt,
		Default:  "1",
		HasRange: true,
		Min:      1,
		Max:      3,
	},
	{
		// 7 is no limit.
		Key:      KeyPlanMaxCookDaysPerWeek,
		Kind:     KindInt,
		Default:  "7",
		HasRange: true,
		Min:      1,
		Max:      7,
	},
	{
		Key:     KeyPlanBatchCooking,
		Kind:    KindBool,
		Default: "true",
	},
	{
		Key:      KeyPlanDefaultKeepDays,
		Kind:     KindInt,
		Default:  "3",
		HasRange: true,
		Min:      1,
		Max:      7,
	},
	{
		Key:     KeyPlanFreezingEnabled,
		Kind:    KindBool,
		Default: "false",
	},
	{
		Key:      KeyPlanFreezerKeepDays,
		Kind:     KindInt,
		Default:  "90",
		HasRange: true,
		Min:      1,
		Max:      365,
	},
	{
		Key:      KeyPlanVarietyWeeks,
		Kind:     KindInt,
		Default:  "3",
		HasRange: true,
		Min:      0,
		Max:      8,
	},
	{
		// S8: a dish is the main of at most this many lunches or dinners a
		// week (soft).
		Key:      KeyPlanMaxDishMealsPerWeek,
		Kind:     KindInt,
		Default:  "3",
		HasRange: true,
		Min:      1,
		Max:      14,
	},
	{
		// S12: a dish is on at most this many meals of one day (soft); 3 is
		// no limit. Breakfast and snack recipes may come round sooner than the
		// variety weeks for it, nothing else gives way.
		Key:      KeyPlanMaxDishMealsPerDay,
		Kind:     KindInt,
		Default:  "3",
		HasRange: true,
		Min:      1,
		Max:      3,
	},
	{
		// THEME-6: New dishes per week, replacing plan.explore_per_week
		// (00072 moved its value). The default applies with the Chef on;
		// with it off an unset value means 0 (NewDishesPerWeek).
		Key:      KeyChefNewDishesPerWeek,
		Kind:     KindInt,
		Default:  "1",
		HasRange: true,
		Min:      0,
		Max:      3,
	},
	{
		Key:     KeyDiscoveryDailyEnabled,
		Kind:    KindBool,
		Default: "true",
	},
	{
		// Reasoning effort of the chat agent and of plan generation, sent
		// to models that support it.
		Key:     KeyAIReasoningEffortChat,
		Kind:    KindEnum,
		Enum:    []string{"low", "medium", "high"},
		Default: "low",
	},
	{
		Key:     KeyAIReasoningEffortGenerate,
		Kind:    KindEnum,
		Enum:    []string{"low", "medium", "high"},
		Default: "low",
	},
	{
		// Let the model script its read and dry-run tool calls (Anthropic
		// programmatic tool calling). Providers without it ignore it.
		Key:     KeyAIProgrammaticTools,
		Kind:    KindBool,
		Default: "true",
	},
	{
		Key:      KeyAIRunRetentionDays,
		Kind:     KindInt,
		Default:  "180",
		HasRange: true,
		Min:      7,
		Max:      3650,
	},
	{
		// JSON map model id → {in, out, cache_read?, cache_write?} in USD
		// per 1M tokens; overrides or extends the built-in price table.
		Key:     KeyAIPriceOverrides,
		Kind:    KindString,
		Default: "{}",
		Validate: func(raw string) error {
			_, err := airun.ParsePriceOverrides(raw)
			return err
		},
	},
	{
		// ON-1: gates all autonomous Chef work and the Chef UI.
		Key:     KeyChefEnabled,
		Kind:    KindBool,
		Default: "false",
	},
	{
		// COST-1: monthly cap for capped work, USD like the run log.
		Key:     KeyChefMonthlyCap,
		Kind:    KindString,
		Default: "5",
		Validate: func(raw string) error {
			_, err := ParseMonthlyCap(raw)
			return err
		},
	},
	{
		// LIB-1: opt-in monthly library review card on Recipes.
		Key:     KeyChefLibraryReview,
		Kind:    KindBool,
		Default: "false",
	},
	{
		// FIND-7: the sites finds search.
		Key:     KeyChefSites,
		Kind:    KindString,
		Default: defaultChefSites,
		Validate: func(raw string) error {
			_, err := ParseChefSites(raw)
			return err
		},
	},
	{
		// Rule-based plate fit in planning; not shown in Settings.
		Key:     KeyPlanPlateFit,
		Kind:    KindBool,
		Default: "true",
	},
	{
		// PLATE-6: the plates of one batch vary their side.
		Key:     KeyChefBatchVariation,
		Kind:    KindBool,
		Default: "true",
	},
}

// SpecFor returns the spec for a given key, or (Spec{}, false) if unknown.
func SpecFor(key string) (Spec, bool) {
	for _, s := range registry {
		if s.Key == key {
			return s, true
		}
	}
	return Spec{}, false
}
