//go:build spectest

package spectest

import (
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// chipFor is a restriction chip naming each allergen group, English and
// German mixed.
var chipFor = map[string]string{
	"nuts": "Nüsse", "peanut": "peanuts", "dairy": "Milch", "lactose": "Laktoseintoleranz", "egg": "eggs", "gluten": "Zöliakie", "fish": "Fisch",
	"shellfish": "shellfish", "soy": "Soja", "celery": "Sellerie", "mustard": "Senf", "sesame": "sesame", "lupin": "Lupine",
}

// NU2b: an allergen group a restriction chip names is a hard rule like the
// diet: the dish holding it is kept out of every automatic choice, and the
// assistant's apply_changes placing it is refused with the reason.
func TestNU2b_ListedAllergenIsAHardRule(t *testing.T) {
	for _, h := range households {
		t.Run(h, func(t *testing.T) {
			e := newEnv(t, "chat-"+h, chatWeek)
			s := e.st()
			var dish planning.FoodFacts
			code := ""
			for _, f := range s.Foods {
				if f.Kind != food.KindComposed || f.Role != food.RoleMain || f.Archived || len(f.Allergens) == 0 || (dish.ID != 0 && f.ID > dish.ID) {
					continue
				}
				for _, c := range gates.AllergenCodes {
					if _, ok := f.Allergens[c]; ok {
						dish, code = f, c
						break
					}
				}
			}
			if dish.ID == 0 {
				t.Skip("no main of this household holds an allergen by name")
			}
			_, err := e.db.Exec(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, `["`+chipFor[code]+`"]`)
			require.NoError(t, err)
			s = e.st()
			require.True(t, s.Foods[dish.ID].Never, "%s holds %s, %q names it", dish.Name, code, chipFor[code])

			// A main cooked for its own meal only: a fresh dish there moves no
			// cooking time, so the allergen is the one rule at stake.
			uses := map[int64]int{}
			for _, p := range s.Plates {
				for _, c := range p.Components {
					if c.SessionID != 0 {
						uses[c.SessionID]++
					}
				}
			}
			sess := map[int64]planning.Session{}
			for _, x := range s.Sessions {
				sess[x.ID] = x
			}
			lunch, dinner := mealPlates(s)
			for _, p := range append(dinner, lunch...) {
				for _, c := range p.Components {
					f, x := s.Foods[c.FoodID], sess[c.SessionID]
					if f.Role != food.RoleMain || slices.Contains(mapKeys(f.Allergens), code) || c.FoodID == dish.ID ||
						uses[c.SessionID] != 1 || x.CookDate != p.Date || x.CookSlotID != p.SlotID {
						continue
					}
					rs, chs := e.turn("Put "+dish.Name+" on that dinner", tc{"apply_changes", map[string]any{"ops": []any{
						map[string]any{"op": "replace", "plate_component_id": c.ID, "food_id": dish.ID, "portions": 1.0},
					}}})
					require.Len(t, rs, 1)
					assert.Empty(t, chs, "placed: %.300s", rs[0].Raw)
					assert.Regexp(t, regexp.MustCompile(`allergy|Allergien`), rs[0].Raw)
					return
				}
			}
			t.Skip("no dinner main to replace")
		})
	}
}

func mapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
