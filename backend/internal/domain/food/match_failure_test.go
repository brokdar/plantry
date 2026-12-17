package food_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

type statusErr int

func (e statusErr) Error() string                     { return fmt.Sprintf("status %d", int(e)) }
func (e statusErr) ProviderStatus() int               { return int(e) }
func (statusErr) ProviderErrorType() string           { return "" }
func (statusErr) ProviderInfo() llm.ProviderErrorInfo { return llm.ProviderErrorInfo{} }

// failingClient answers every call with err.
type failingClient struct{ err error }

func (c failingClient) Stream(_ context.Context, _ llm.Request, out chan<- llm.Event) (*llm.Response, error) {
	close(out) // like the adapters: the stream ends before the error returns
	return nil, c.err
}

func (c failingClient) Complete(context.Context, llm.Request) (string, error) { return "", c.err }

type resolverErr struct{ err error }

func (r resolverErr) Current(context.Context) (llm.Client, string, error) { return nil, "", r.err }

// TestMatch_AIFailureSaysWhy: a failed provider call is reported on the
// result with its kind; a provider that is not configured is no failure and
// the ladder's matches stand either way.
func TestMatch_AIFailureSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		resolver llm.Resolver
		want     string
	}{
		"key rejected":     {llm.StaticResolver(failingClient{statusErr(401)}, "m"), "key_rejected"},
		"rate limited":     {llm.StaticResolver(failingClient{statusErr(429)}, "m"), "rate_limited"},
		"other":            {llm.StaticResolver(failingClient{fmt.Errorf("boom")}, "m"), "other"},
		"provider missing": {resolverErr{llm.ErrProviderMissing}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			db := testhelper.NewTestDB(t)
			repo := sqlite.NewFoodRepo(db)
			addLeaf(t, repo, "Light coconut milk", 74)
			fdc := stubFDC{cs: []food.Candidate{
				{Name: "Nuts, coconut milk, canned", Source: food.SourceFDC, FdcID: 170173, Kcal100g: kcal(197)},
			}}
			rec := airun.NewRecorder(sqlite.NewAIRunRepo(db), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
			m := food.NewMatcher(repo, fdc, nil).WithPicker(tc.resolver, rec,
				func(context.Context, bool) (food.MatchPermit, error) { return food.MatchPermit{Run: true}, nil })

			res, err := m.Match(context.Background(), food.MatchRequest{Lang: "en", Requested: true, Lines: []food.MatchLine{
				{Name: "Coconut milk", Amount: 400, Unit: "ml"},
			}})
			require.NoError(t, err)
			rec.Wait()
			assert.Equal(t, tc.want, res.AIFailure)
			require.Len(t, res.Lines, 1)
		})
	}
}
