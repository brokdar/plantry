package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/httpfetch"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/jsonld"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// noAI is the resolver main wires when no provider is configured.
type noAI struct{}

func (noAI) Current(context.Context) (llm.Client, string, error) {
	return nil, "", llm.ErrProviderMissing
}

// offlineFDC is an FDC provider without a key.
type offlineFDC struct{}

func (offlineFDC) SearchByName(context.Context, string, int) ([]food.Candidate, error) {
	return nil, nil
}
func (offlineFDC) Configured(context.Context) bool { return false }

// rejectedKey is the adapters' error for a provider that answers 401.
type rejectedKey struct{}

func (rejectedKey) Error() string                       { return "anthropic: 401 authentication_error" }
func (rejectedKey) ProviderStatus() int                 { return 401 }
func (rejectedKey) ProviderErrorType() string           { return "authentication_error" }
func (rejectedKey) ProviderInfo() llm.ProviderErrorInfo { return llm.ProviderErrorInfo{Status: 401} }

type rejectingClient struct{}

func (rejectingClient) Stream(_ context.Context, _ llm.Request, out chan<- llm.Event) (*llm.Response, error) {
	close(out)
	return nil, rejectedKey{}
}

func (rejectingClient) Complete(context.Context, llm.Request) (string, error) {
	return "", rejectedKey{}
}

// A rejected provider key is reported in the extract and the check response.
func TestImport_RejectedKeyIsReported(t *testing.T) {
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(db)
	rec := airun.NewRecorder(sqlite.NewAIRunRepo(db), slog.New(slog.DiscardHandler), time.Now)
	checker := importer.NewChecker(llm.StaticResolver(rejectingClient{}, "m"), rec,
		func(context.Context, bool) (importer.CheckPermit, error) { return importer.CheckPermit{Run: true}, nil })
	svc := importer.NewService(httpfetch.New(), jsonld.Extractor{}, noAI{}, food.NewResolver(repo, nil, offlineFDC{}, nil), food.NewService(repo)).
		WithChecker(checker)
	h := handlers.NewImportHandler(svc)
	r := chi.NewRouter()
	r.Post("/api/import/extract", h.Extract)
	r.Post("/api/import/check", h.Check)

	html := `<script type="application/ld+json">{"@type":"Recipe","name":"Salat","recipeIngredient":["100 g Salat"],"recipeInstructions":["Mischen."]}</script>`
	body, err := json.Marshal(map[string]string{"html": html})
	require.NoError(t, err)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/api/import/extract", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, out.Code)
	var res struct {
		Draft     json.RawMessage `json:"draft"`
		AIFailure string          `json:"ai_failure"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &res))
	assert.Equal(t, "key_rejected", res.AIFailure)

	again := httptest.NewRecorder()
	r.ServeHTTP(again, httptest.NewRequest(http.MethodPost, "/api/import/check",
		bytes.NewBufferString(`{"draft":`+string(res.Draft)+`,"lang":"en"}`)))
	require.Equal(t, http.StatusOK, again.Code)
	assert.Contains(t, again.Body.String(), `"ai_failure":"key_rejected"`)
}
