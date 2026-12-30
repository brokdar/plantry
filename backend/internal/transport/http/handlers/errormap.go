package handlers

import (
	"net/http"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// sentinelStatus is the HTTP status of each domain sentinel. The message keys
// come from domain.MessageKey and plate.MessageKey (the single source the
// agent shares).
var sentinelStatus = map[error]int{
	domain.ErrInvalidShopSection:        http.StatusBadRequest,
	domain.ErrInvalidDietClass:          http.StatusBadRequest,
	domain.ErrInvalidServing:            http.StatusBadRequest,
	domain.ErrServingLeafOnly:           http.StatusBadRequest,
	domain.ErrInvalidAllergen:           http.StatusBadRequest,
	domain.ErrAllergenLeafOnly:          http.StatusBadRequest,
	domain.ErrShopSectionLeafOnly:       http.StatusBadRequest,
	domain.ErrInvalidPortions:           http.StatusBadRequest,
	domain.ErrNotFound:                  http.StatusNotFound,
	domain.ErrDuplicateName:             http.StatusConflict,
	domain.ErrInUse:                     http.StatusConflict,
	domain.ErrSlotUnknown:               http.StatusUnprocessableEntity,
	domain.ErrInvalidDay:                http.StatusBadRequest,
	domain.ErrInvalidInput:              http.StatusBadRequest,
	domain.ErrLookupFailed:              http.StatusBadGateway,
	domain.ErrInvalidMacros:             http.StatusBadRequest,
	domain.ErrAIProviderMissing:         http.StatusServiceUnavailable,
	domain.ErrAIStreamInterrupted:       http.StatusBadGateway,
	domain.ErrAIProviderFailed:          http.StatusBadGateway,
	domain.ErrAIInvalidPlan:             http.StatusBadGateway,
	domain.ErrAIRefused:                 http.StatusBadGateway,
	domain.ErrAIRateLimited:             http.StatusBadGateway,
	domain.ErrAIKeyRejected:             http.StatusBadGateway,
	domain.ErrAIPastDate:                http.StatusBadRequest,
	domain.ErrAIUnlockNeedsUser:         http.StatusConflict,
	domain.ErrAIChangeStale:             http.StatusConflict,
	domain.ErrAIChangeUndone:            http.StatusConflict,
	domain.ErrAIChangeNotUndoable:       http.StatusConflict,
	domain.ErrAIChangeConfirmed:         http.StatusConflict,
	domain.ErrAIChangeCell:              http.StatusBadRequest,
	domain.ErrInvalidFeedbackStatus:     http.StatusBadRequest,
	domain.ErrImportBodyTooLarge:        http.StatusRequestEntityTooLarge,
	domain.ErrImportNotHTML:             http.StatusUnsupportedMediaType,
	domain.ErrImportNoRecipe:            http.StatusUnprocessableEntity,
	domain.ErrImportFetchFailed:         http.StatusBadGateway,
	domain.ErrImportInvalidURL:          http.StatusBadRequest,
	domain.ErrImportNotFound:            http.StatusBadGateway,
	domain.ErrImportBlocked:             http.StatusBadGateway,
	domain.ErrImportTimeout:             http.StatusGatewayTimeout,
	domain.ErrImportUnreachable:         http.StatusBadGateway,
	domain.ErrImportNoRecipeNoAI:        http.StatusUnprocessableEntity,
	domain.ErrImportPaywalled:           http.StatusUnprocessableEntity,
	domain.ErrImportLLMFailed:           http.StatusBadGateway,
	domain.ErrImportAIKeyRejected:       http.StatusBadGateway,
	domain.ErrImportInvalidResolution:   http.StatusUnprocessableEntity,
	domain.ErrImportUnmatchedLine:       http.StatusUnprocessableEntity,
	domain.ErrImportNoNutrition:         http.StatusUnprocessableEntity,
	domain.ErrInvalidDietType:           http.StatusBadRequest,
	domain.ErrInvalidMeatDays:           http.StatusBadRequest,
	domain.ErrInvalidHouseholdPortions:  http.StatusBadRequest,
	domain.ErrInvalidGoal:               http.StatusBadRequest,
	domain.ErrInvalidBodyData:           http.StatusBadRequest,
	domain.ErrNotesTooLong:              http.StatusBadRequest,
	domain.ErrRestrictionTooLong:        http.StatusBadRequest,
	domain.ErrTooManyRestrictions:       http.StatusBadRequest,
	domain.ErrInvalidKitchen:            http.StatusBadRequest,
	domain.ErrNoCookDay:                 http.StatusBadRequest,
	domain.ErrKcalBelowFloor:            http.StatusBadRequest,
	domain.ErrCellHasPlate:              http.StatusConflict,
	domain.ErrPresetRequired:            http.StatusBadRequest,
	domain.ErrPresetNotAllowed:          http.StatusBadRequest,
	domain.ErrSlotInactive:              http.StatusBadRequest,
	domain.ErrAvailabilitySlotUnknown:   http.StatusBadRequest,
	domain.ErrInvalidSlotBands:          http.StatusBadRequest,
	domain.ErrInvalidSameDish:           http.StatusBadRequest,
	domain.ErrTooManyFoodRules:          http.StatusBadRequest,
	domain.ErrInvalidFoodRuleDay:        http.StatusBadRequest,
	domain.ErrFoodRuleSlotUnknown:       http.StatusBadRequest,
	domain.ErrInvalidFoodRuleFood:       http.StatusBadRequest,
	domain.ErrDuplicateFoodRule:         http.StatusBadRequest,
	domain.ErrFoodRulesClash:            http.StatusBadRequest,
	domain.ErrNotesUnread:               http.StatusBadGateway,
	domain.ErrAvailabilityPresetUnknown: http.StatusBadRequest,
	domain.ErrCellUnavailable:           http.StatusConflict,
	domain.ErrCellOccupied:              http.StatusConflict,
	domain.ErrSessionBeforeCook:         http.StatusConflict,
	domain.ErrSessionPastKeepDays:       http.StatusConflict,
	domain.ErrSessionPastFreezerDays:    http.StatusConflict,
	domain.ErrSessionFoodMismatch:       http.StatusConflict,
	domain.ErrSessionFreezingDisabled:   http.StatusConflict,
	domain.ErrSessionNotFreezable:       http.StatusConflict,
	domain.ErrSessionNotFound:           http.StatusConflict,
	domain.ErrInvalidPlanStart:          http.StatusBadRequest,
	domain.ErrInstructionTooLong:        http.StatusBadRequest,
	domain.ErrStateMismatch:             http.StatusConflict,
	domain.ErrRowConfirmed:              http.StatusConflict,
	domain.ErrGenerationRunning:         http.StatusConflict,
	domain.ErrDiscoveryRunning:          http.StatusConflict,
	domain.ErrDiscoveryDecided:          http.StatusConflict,
	domain.ErrDiscoveryInvalidOutput:    http.StatusBadGateway,
	domain.ErrDiscoveryInvalidMode:      http.StatusBadRequest,
	domain.ErrDiscoveryCuisineRequired:  http.StatusBadRequest,
	domain.ErrScopeConfirmed:            http.StatusConflict,
	domain.ErrInvalidScope:              http.StatusBadRequest,
	domain.ErrNotEnoughRecipes:          http.StatusBadRequest,
	domain.ErrPlanChanged:               http.StatusConflict,
	domain.ErrConfirmedAffected:         http.StatusConflict,
	domain.ErrReplanPast:                http.StatusBadRequest,
	domain.ErrPastCell:                  http.StatusBadRequest,
	domain.ErrPlanChangeStale:           http.StatusConflict,
	domain.ErrThemeLimit:                http.StatusConflict,
}

func toHTTPWithResource(err error, resource string) (int, string) {
	// Plate quantity sentinels wrap ErrInvalidInput; check them first.
	if key, ok := plate.MessageKey(err); ok {
		return http.StatusBadRequest, key
	}
	key, sentinel := domain.MessageKey(err, resource)
	status, ok := sentinelStatus[sentinel]
	if !ok {
		return http.StatusInternalServerError, "error.server"
	}
	return status, key
}

// toHTTPFor is toHTTPWithResource for the request w answers: it notes err
// as the cause, so the live signal knows why the request failed.
func toHTTPFor(w http.ResponseWriter, err error, resource string) (int, string) {
	noteCause(w, err)
	return toHTTPWithResource(err, resource)
}

func toHTTP(w http.ResponseWriter, err error) (int, string) {
	return toHTTPFor(w, err, "food")
}
