package importer_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

type statusErr int

func (e statusErr) Error() string                     { return fmt.Sprintf("status %d", int(e)) }
func (e statusErr) ProviderStatus() int               { return int(e) }
func (statusErr) ProviderErrorType() string           { return "" }
func (statusErr) ProviderInfo() llm.ProviderErrorInfo { return llm.ProviderErrorInfo{} }

type failingClient struct{ err error }

func (c failingClient) Stream(_ context.Context, _ llm.Request, out chan<- llm.Event) (*llm.Response, error) {
	close(out) // like the adapters: the stream ends before the error returns
	return nil, c.err
}

func (c failingClient) Complete(context.Context, llm.Request) (string, error) { return "", c.err }

// A rejected key in the LLM fallback is its own error; any other failed call
// stays the general extraction failure.
func TestService_Extract_LLMFallbackKeyRejected(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want error
		key  string
	}{
		"key rejected": {statusErr(401), domain.ErrImportAIKeyRejected, "error.import.ai_key_rejected"},
		"rate limited": {statusErr(429), domain.ErrImportLLMFailed, "error.import.llm_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			db := testhelper.NewTestDB(t)
			rec := airun.NewRecorder(sqlite.NewAIRunRepo(db), slog.New(slog.DiscardHandler), time.Now)
			svc := importer.NewService(nil, stubExtractor{rec: &importer.RawRecipe{}}, llm.StaticResolver(rec.Meter(failingClient{tc.err}, "fake"), importModel), nil, nil).
				WithRecorder(rec)
			_, err := svc.Extract(context.Background(), importer.ExtractInput{HTML: "<html></html>"})
			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.key, onlyImportRun(t, db).errorKey.String)
		})
	}
}

// The import check reports why its provider call failed.
func TestCheck_ProviderFailureIsReported(t *testing.T) {
	db := testhelper.NewTestDB(t)
	rec := airun.NewRecorder(sqlite.NewAIRunRepo(db), slog.New(slog.DiscardHandler), time.Now)
	checker := importer.NewChecker(llm.StaticResolver(failingClient{statusErr(401)}, "m"), rec,
		func(context.Context, bool) (importer.CheckPermit, error) { return importer.CheckPermit{Run: true}, nil })
	svc := importer.NewService(nil, stubExtractor{rec: plantedRecipes["missing_times_raw_chicken"]}, nil, nil, nil).WithChecker(checker)
	d, err := svc.Extract(context.Background(), importer.ExtractInput{HTML: "<html></html>"})
	require.NoError(t, err)

	check, err := svc.Check(context.Background(), d, "de")
	require.Error(t, err)
	require.NotNil(t, check)
	assert.False(t, check.Ran)
	assert.Equal(t, "key_rejected", check.AIFailure)
}
