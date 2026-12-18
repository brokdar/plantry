package agent

import (
	"fmt"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// focusLine tells the model which meal or day the user opened the assistant
// from (plan redesign D18), in the plan summary's cell format, so "this" and
// a meal the user does not name resolve to it. It names no dish: names reach
// the model only in their own fields (E026).
func focusLine(st planning.State, f Focus) (string, error) {
	day := f.Date.Weekday().String() + " " + f.Date.Format(time.DateOnly)
	if f.SlotID == 0 {
		return fmt.Sprintf("\nThe user opened the assistant from the day %s: \"this day\", \"here\" or a meal they name without a day means that day.\n", day), nil
	}
	name, ok := st.SlotNames[f.SlotID]
	if _, active := st.SlotBand[f.SlotID]; !ok || !active {
		return "", fmt.Errorf("%w: focus slot %d is not an active slot", domain.ErrInvalidInput, f.SlotID)
	}
	cell := fmt.Sprintf("%s | %d %s", day, f.SlotID, strings.TrimPrefix(name, "slot."))
	for _, p := range st.Plates {
		if p.Date.Equal(f.Date) && p.SlotID == f.SlotID {
			cell += fmt.Sprintf(" (plate_id %d)", p.ID)
			break
		}
	}
	return fmt.Sprintf("\nThe user opened the assistant from the meal %s: \"this\", \"here\" or a meal they do not name means that meal.\n", cell), nil
}
