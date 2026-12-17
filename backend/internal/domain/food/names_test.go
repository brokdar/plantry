package food_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fdclocal"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func TestFood_SettleNewNames(t *testing.T) {
	onion := food.Names{"de": "Zwiebel", "en": "Onion", "source": "Onions, raw"}
	tests := []struct {
		name  string
		food  food.Food
		lang  string
		shown string
		want  food.Names
	}{
		{"made by hand", food.Food{Name: "Schmand"}, "de", "Schmand", food.Names{"de": "Schmand"}},
		{"displayed in the user's language", food.Food{Name: "Onion", Names: onion}, "de", "Zwiebel", onion},
		{"only known in the other language", food.Food{Name: "Cod", Names: food.Names{"en": "Cod"}}, "de", "Cod", food.Names{"en": "Cod"}},
		{"renamed before it was saved", food.Food{Name: "Omas Zwiebel", Names: onion}, "de", "Omas Zwiebel", food.Names{"de": "Omas Zwiebel", "en": "Onion", "source": "Onions, raw"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.food.SettleNewNames(tt.lang)
			assert.Equal(t, tt.shown, tt.food.Name)
			assert.Equal(t, tt.want, tt.food.Names)
		})
	}
}

func TestFood_SettleNames(t *testing.T) {
	both := food.Food{Name: "Zwiebel", Names: food.Names{"de": "Zwiebel", "en": "Onion"}}
	onlyEN := food.Food{Name: "Cod", Names: food.Names{"en": "Cod"}}
	legacy := food.Food{Name: "Schmand"}
	tests := []struct {
		name  string
		old   food.Food
		edit  food.Food
		shown string
		want  food.Names
	}{
		{"untouched", both, food.Food{Name: "Zwiebel"}, "Zwiebel", both.Names},
		{"renamed", both, food.Food{Name: "Küchenzwiebel"}, "Küchenzwiebel", food.Names{"de": "Küchenzwiebel", "en": "Onion"}},
		{"other language edited", both, food.Food{Name: "Zwiebel", Names: food.Names{"en": "Yellow onion"}}, "Zwiebel", food.Names{"de": "Zwiebel", "en": "Yellow onion"}},
		{"other language removed", both, food.Food{Name: "Zwiebel", Names: food.Names{"en": " "}}, "Zwiebel", food.Names{"de": "Zwiebel"}},
		{"named in the user's language", onlyEN, food.Food{Name: "Kabeljau"}, "Kabeljau", food.Names{"de": "Kabeljau", "en": "Cod"}},
		{"the shown other-language name edited", onlyEN, food.Food{Name: "Cod", Names: food.Names{"en": "Codfish"}}, "Codfish", food.Names{"en": "Codfish"}},
		{"an old leaf saved as it is", legacy, food.Food{Name: "Schmand"}, "Schmand", food.Names{}},
		{"an old leaf gets a translation", legacy, food.Food{Name: "Schmand", Names: food.Names{"en": "Sour cream"}}, "Schmand", food.Names{"de": "Schmand", "en": "Sour cream"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.edit.SettleNames(&tt.old, "de")
			assert.Equal(t, tt.shown, tt.edit.Name)
			assert.Equal(t, tt.want, tt.edit.Names)
		})
	}
}

// importLeaf matches one line of a recipe in lang and adds its food as an
// import does.
func importLeaf(t *testing.T, m *food.Matcher, repo *sqlite.FoodRepo, origins *sqlite.FoodOriginRepo, lang, line string) *food.Food {
	t.Helper()
	ctx := context.Background()
	res, err := m.Match(ctx, food.MatchRequest{Lang: lang, Lines: []food.MatchLine{{Name: line, Amount: 100, Unit: "g"}}})
	require.NoError(t, err)
	l := res.Lines[0]
	require.Equal(t, food.MatchMatched, l.Status, "%s: %s, tried %v", line, l.Reason, l.Tried)
	id, _, err := food.EnsureLeaf(ctx, repo, origins, l.Candidates[l.Pick], food.Origin{Kind: food.OriginImport, Ref: "https://example.org/" + lang})
	require.NoError(t, err)
	f, err := repo.Get(ctx, id)
	require.NoError(t, err)
	return f
}

// TestImport_OneLeafAcrossLanguages: the lines of a German and an English
// recipe that mean one food share one leaf, which knows both names and the
// database's; in the user's language it is displayed, whichever came first.
func TestImport_OneLeafAcrossLanguages(t *testing.T) {
	lines := [][2]string{{"de", "Zwiebel"}, {"en", "Onion"}, {"de", "Gemüsezwiebel"}, {"en", "onions"}}
	for _, first := range []int{0, 1} {
		t.Run(lines[first][1]+" first", func(t *testing.T) {
			db := testhelper.NewTestDB(t)
			setLocale(t, sqlite.NewProfileRepo(db), "de")
			repo, origins := sqlite.NewFoodRepo(db), sqlite.NewFoodOriginRepo(db)
			m := food.NewMatcher(repo, fdclocal.New(), nil)
			leaf := importLeaf(t, m, repo, origins, lines[first][0], lines[first][1])
			assert.Equal(t, "Zwiebel", leaf.Name)
			assert.Equal(t, food.Names{"de": "Zwiebel", "en": "Onion", "source": "Onions, raw"}, leaf.Names)
			for _, l := range lines {
				assert.Equal(t, leaf.ID, importLeaf(t, m, repo, origins, l[0], l[1]).ID, "%v", l)
			}
		})
	}
}

// TestImport_KindsOfOneEntryStayApart: Forelle and Zander use one database
// entry but are two fish.
func TestImport_KindsOfOneEntryStayApart(t *testing.T) {
	db := testhelper.NewTestDB(t)
	repo, origins := sqlite.NewFoodRepo(db), sqlite.NewFoodOriginRepo(db)
	m := food.NewMatcher(repo, fdclocal.New(), nil)
	trout := importLeaf(t, m, repo, origins, "de", "Forelle")
	zander := importLeaf(t, m, repo, origins, "de", "Zander")
	assert.NotEqual(t, trout.ID, zander.ID)
	assert.Equal(t, "Zander", zander.Name)
	assert.Equal(t, trout.Names[food.LangSource], zander.Names[food.LangSource])
	assert.Equal(t, trout.ID, importLeaf(t, m, repo, origins, "de", "Forelle").ID)
}

// TestImport_FalseFriends: "Paprika" is the vegetable in German and the
// spice in English, so the spice never becomes the vegetable.
func TestImport_FalseFriends(t *testing.T) {
	db := testhelper.NewTestDB(t)
	repo, origins := sqlite.NewFoodRepo(db), sqlite.NewFoodOriginRepo(db)
	m := food.NewMatcher(repo, fdclocal.New(), nil)
	vegetable := importLeaf(t, m, repo, origins, "en", "red pepper")
	assert.Equal(t, "Paprika", vegetable.Names[food.LangDE])
	for _, l := range [][2]string{{"de", "Paprikapulver"}, {"en", "smoked paprika"}} {
		assert.NotEqual(t, vegetable.ID, importLeaf(t, m, repo, origins, l[0], l[1]).ID, "%v", l)
	}
}

func setLocale(t *testing.T, repo *sqlite.ProfileRepo, locale string) {
	t.Helper()
	p, err := repo.Get(context.Background())
	require.NoError(t, err)
	p.Locale = locale
	_, err = profile.NewService(repo).Update(context.Background(), p)
	require.NoError(t, err)
}
