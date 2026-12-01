package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

const (
	runTimeout = 3 * time.Minute
	// maxStored is how many suggestions one run stores (D12).
	maxStored = 3
	// staleAfter is the age of pending suggestions deleted by a run (D12).
	staleAfter = 30 * 24 * time.Hour
)

// Request starts a discovery run (D7). Cuisine is the daily cuisine (see
// DailyCuisine; empty = one the user has not cooked) or the explore
// cuisine; Focus is the known-mode ingredient. Day (YYYY-MM-DD, daily runs)
// is the day the run is for: its first suggestion is shown that day when
// none is (D12), and a failed run silences that day.
type Request struct {
	Mode    Mode
	Cuisine string
	Focus   string
	Day     string
	// replaceShown (Another): the first suggestion takes Day from the one
	// shown, which keeps it until the run has a suggestion to store.
	replaceShown bool
}

// ProfileReader reads the household profile (profile.Service).
type ProfileReader interface {
	Get(ctx context.Context) (*profile.Profile, error)
}

// Catalogue names the user's recipes and their ingredients (FoodRepo).
type Catalogue interface {
	RecipeNames(ctx context.Context, limit int) ([]string, error)
	LeafNamesByRecipeUse(ctx context.Context, limit int) ([]string, error)
}

// CandidateVerifier is Verifier.
type CandidateVerifier interface {
	Verify(ctx context.Context, candidates []Candidate) ([]Verified, []Discarded, error)
}

// DraftAnnotator is Annotator.
type DraftAnnotator interface {
	Annotate(ctx context.Context, d *importer.Draft) (*Annotations, error)
}

// Preferences are the discovery settings.
type Preferences interface {
	DiscoveryDailyEnabled(ctx context.Context) (bool, error)
}

// Taste is what the household's taste model tells discovery: the cuisines
// to try (the daily rotation, oldest first) and what to avoid (rather-not
// items and never foods, as words).
type Taste struct {
	Try   []string
	Avoid []string
}

// Foods reads saved foods (FoodRepo).
type Foods interface {
	Get(ctx context.Context, id int64) (*food.Food, error)
}

// Deps wires a Service.
type Deps struct {
	LLM   llm.Resolver
	Prefs Preferences
	// Taste reads the taste model (cuisines to try, what to avoid); nil:
	// none.
	Taste func(ctx context.Context) (Taste, error)
	// ChefOn (chef.enabled): with the Chef on the daily idea shows ready
	// finds only and never starts a run (FIND-2). nil is off.
	ChefOn    func(ctx context.Context) (bool, error)
	Foods     Foods
	Recorder  *airun.Recorder
	Profile   ProfileReader
	Catalogue Catalogue
	Verifier  CandidateVerifier
	Annotator DraftAnnotator
	Store     *Store
	Logger    *slog.Logger
	// Now and Timeout default to time.Now and three minutes.
	Now     func() time.Time
	Timeout time.Duration
}

// Service runs discovery: research → verify → annotate → store, recorded as
// one ai_runs row of kind discovery (D7). Runs are asynchronous and one at
// a time.
type Service struct {
	d      Deps
	runner *runner
}

// NewService returns a discovery service.
func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Timeout == 0 {
		d.Timeout = runTimeout
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d, runner: newRunner()}
}

// Run validates req, starts the run in the background and returns its
// ai_runs id. It fails with domain.ErrDiscoveryInvalidMode for an unknown
// mode, domain.ErrDiscoveryCuisineRequired for an explore run without one,
// domain.ErrInvalidInput for a cuisine or focus over 80 runes,
// domain.ErrAIProviderMissing/ErrAIProviderFailed when no client resolves,
// and domain.ErrDiscoveryRunning while another run is running. The run
// outlives ctx.
func (s *Service) Run(ctx context.Context, req Request) (int64, error) {
	req.Cuisine, req.Focus = strings.ToLower(strings.TrimSpace(req.Cuisine)), strings.TrimSpace(req.Focus)
	if utf8.RuneCountInString(req.Cuisine) > maxNameRunes || utf8.RuneCountInString(req.Focus) > maxNameRunes {
		return 0, fmt.Errorf("%w: cuisine and focus are limited to %d characters", domain.ErrInvalidInput, maxNameRunes)
	}
	switch req.Mode {
	case ModeDaily, ModeKnown:
	case ModeExplore:
		if req.Cuisine == "" {
			return 0, domain.ErrDiscoveryCuisineRequired
		}
	default:
		return 0, fmt.Errorf("%w: %q", domain.ErrDiscoveryInvalidMode, req.Mode)
	}
	client, model, err := s.d.LLM.Current(ctx)
	switch {
	case errors.Is(err, llm.ErrProviderMissing):
		return 0, fmt.Errorf("%w: %w", domain.ErrAIProviderMissing, err)
	case err != nil:
		return 0, fmt.Errorf("%w: %w", domain.ErrAIProviderFailed, err)
	}
	if err := s.runner.acquire(); err != nil {
		return 0, err
	}
	scope, err := json.Marshal(struct {
		Mode    Mode   `json:"mode"`
		Cuisine string `json:"cuisine,omitempty"`
		Focus   string `json:"focus,omitempty"`
		Day     string `json:"day,omitempty"`
	}{req.Mode, req.Cuisine, req.Focus, req.Day})
	if err != nil {
		s.runner.release()
		return 0, err
	}
	runCtx, run := s.d.Recorder.Start(ctx, airun.Start{
		Kind: airun.KindDiscovery, PromptVersion: PromptVersion,
		Instruction: query(req), ScopeJSON: string(scope),
	})
	s.runner.start(runCtx, run.ID(), s.d.Timeout, func(ctx context.Context) {
		s.execute(ctx, run, client, model, req)
	})
	return run.ID(), nil
}

// Wait blocks until no run is running.
func (s *Service) Wait() { s.runner.wait() }

// Shutdown refuses new runs and waits for the running one; when ctx ends
// first the run is cancelled (it ends as an error) and ctx's error returned.
func (s *Service) Shutdown(ctx context.Context) error { return s.runner.shutdown(ctx) }

// execute runs the pipeline and finishes the run.
func (s *Service) execute(ctx context.Context, run *airun.Run, client llm.Client, model string, req Request) {
	status, errKey, res := airun.StatusError, "error.server", airun.Result{}
	defer func() {
		if p := recover(); p != nil {
			s.d.Logger.ErrorContext(ctx, "discovery.run panic", "run_id", run.ID(), "panic", p, "stack", string(debug.Stack()))
			status, errKey = airun.StatusError, "error.server"
		}
		run.FinishWith(ctx, status, errKey, res)
	}()
	var err error
	status, res, err = s.pipeline(ctx, run.ID(), client, model, req)
	if err != nil {
		key, _ := domain.MessageKey(err, "discovery")
		if ctx.Err() != nil {
			key = "error.server"
		}
		status, errKey = airun.StatusError, key
		s.d.Logger.WarnContext(ctx, "discovery.run failed", "run_id", run.ID(), "error", err)
		return
	}
	errKey = ""
}

func (s *Service) pipeline(ctx context.Context, runID int64, client llm.Client, model string, req Request) (airun.Status, airun.Result, error) {
	var res airun.Result
	started := s.d.Now()
	stage := func(name string, extra ...any) {
		attrs := append(airun.FromContext(ctx).LogAttrs(), "stage", name, "elapsed_ms", s.d.Now().Sub(started).Milliseconds())
		s.d.Logger.InfoContext(ctx, "discovery.run.stage", append(attrs, extra...)...)
	}
	if n, err := s.d.Store.DeleteStale(ctx, s.d.Now().Add(-staleAfter)); err != nil {
		// Cleanup is housekeeping; it must not fail the run.
		s.d.Logger.WarnContext(ctx, "discovery.stale_cleanup failed", "run_id", runID, "error", err)
	} else if n > 0 {
		s.d.Logger.InfoContext(ctx, "discovery.stale_deleted", "count", n)
	}
	in, err := s.promptInput(ctx, req)
	if err != nil {
		return "", res, err
	}
	found, err := research(ctx, s.d.Logger, client, model, s.webSearch(ctx, client, model), RenderPrompt(in), req)
	if found.Repaired {
		res.RepairAttempts = 1
	}
	if err != nil {
		return "", res, err
	}
	stage("research", "candidates", len(found.Candidates), "searches", found.Searches, "repaired", found.Repaired)
	verified, discarded, err := s.d.Verifier.Verify(ctx, found.Candidates)
	if err != nil {
		return "", res, err
	}
	stage("verify", "verified", len(verified), "discarded", len(discarded))
	verified = verified[:min(len(verified), maxStored)]
	// A candidate that cannot be annotated (e.g. a transient DB error) is
	// discarded; the others keep the paid run.
	var kept []Verified
	var anns []*Annotations
	for _, v := range verified {
		a, err := s.d.Annotator.Annotate(ctx, v.Draft)
		if err != nil {
			if ctx.Err() != nil {
				return "", res, ctx.Err()
			}
			s.d.Logger.WarnContext(ctx, "discovery.annotate failed", "run_id", runID, "host", host(v.Candidate.URL), "error", err)
			discarded = append(discarded, Discarded{URL: v.Candidate.URL, Reason: ReasonAnnotate})
			continue
		}
		a.Why, a.Cuisine = v.Candidate.Why, v.Candidate.Cuisine
		kept, anns = append(kept, v), append(anns, a)
	}
	verified = kept
	stage("annotate", "kept", len(kept))
	res.Notes = notes(len(verified), len(found.Candidates), discarded)
	if len(verified) == 0 {
		s.d.Logger.WarnContext(ctx, "discovery.run no_results", "run_id", runID,
			"candidates", len(found.Candidates), "notes", res.Notes)
		return airun.StatusPartial, res, nil
	}
	shownOn, err := s.firstShownOn(ctx, req)
	if err != nil {
		return "", res, err
	}
	for i, v := range verified {
		in := NewSuggestion{
			Mode: req.Mode, Query: query(req), Draft: v.Draft, Annotations: *anns[i],
			Grounded: found.Searches > 0, RunID: &runID, ShownOn: shownOn,
		}
		_, err := s.d.Store.Save(ctx, in)
		if errors.Is(err, ErrDayTaken) {
			// A concurrent request took the day meanwhile: keep the paid result.
			in.ShownOn = nil
			_, err = s.d.Store.Save(ctx, in)
		}
		if err != nil {
			return "", res, err
		}
		shownOn = nil
	}
	stage("save", "saved", len(verified))
	return airun.StatusOK, res, nil
}

// firstShownOn is the shown_on of a daily run's first suggestion: its day,
// unless a suggestion is shown that day already (D12). A run started by
// Another takes the day from the shown suggestion.
func (s *Service) firstShownOn(ctx context.Context, req Request) (*string, error) {
	if req.Day == "" {
		return nil, nil
	}
	if req.replaceShown {
		if err := s.d.Store.Repo.ClearShown(ctx, req.Day); err != nil {
			return nil, err
		}
		return &req.Day, nil
	}
	cur, err := s.d.Store.Repo.ShownOn(ctx, req.Day)
	if err != nil || cur != nil {
		return nil, err
	}
	return &req.Day, nil
}

func (s *Service) promptInput(ctx context.Context, req Request) (PromptInput, error) {
	in := PromptInput{Request: req}
	var err error
	if in.Profile, err = s.d.Profile.Get(ctx); err != nil {
		return in, fmt.Errorf("profile: %w", err)
	}
	t, err := s.taste(ctx)
	if err != nil {
		return in, err
	}
	in.Avoid = t.Avoid
	if in.Rejected, err = s.d.Store.Rejected(ctx, rejectedInPrompt); err != nil {
		return in, fmt.Errorf("rejected suggestions: %w", err)
	}
	if in.RecipeNames, err = s.d.Catalogue.RecipeNames(ctx, recipesInPrompt); err != nil {
		return in, fmt.Errorf("recipe names: %w", err)
	}
	if req.Mode == ModeKnown {
		if in.LeafNames, err = s.d.Catalogue.LeafNamesByRecipeUse(ctx, leavesInPrompt); err != nil {
			return in, fmt.Errorf("leaf names: %w", err)
		}
	}
	return in, nil
}

// taste reads the taste model; without one it is empty.
func (s *Service) taste(ctx context.Context) (Taste, error) {
	if s.d.Taste == nil {
		return Taste{}, nil
	}
	t, err := s.d.Taste(ctx)
	if err != nil {
		return Taste{}, fmt.Errorf("taste: %w", err)
	}
	return t, nil
}

// dailyCuisines are the cuisines the daily idea rotates through: the ones
// to try, less any the household would rather not have or never eats.
func (s *Service) dailyCuisines(ctx context.Context) ([]string, error) {
	t, err := s.taste(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(t.Try), func(c string) bool {
		return slices.ContainsFunc(t.Avoid, func(a string) bool { return strings.EqualFold(a, c) })
	}), nil
}

// webSearch reports whether the provider can search for model (D3); a
// client without the capability port, or a failed check, means knowledge
// mode.
func (s *Service) webSearch(ctx context.Context, client llm.Client, model string) bool {
	caps, ok := client.(llm.Capabilities)
	if !ok {
		return false
	}
	on, err := caps.WebSearch(ctx, model)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "discovery.capability check failed", "model", model, "error", err)
		return false
	}
	return on
}

// notes is the run's notes: "<kept> of <total> verified" and the discard
// reasons with their counts.
func notes(kept, total int, discarded []Discarded) string {
	s := fmt.Sprintf("%d of %d verified", kept, total)
	if len(discarded) == 0 {
		return s
	}
	counts := map[string]int{}
	for _, d := range discarded {
		counts[d.Reason]++
	}
	var parts []string
	for _, r := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%s %d", r, counts[r]))
	}
	return s + "; discarded: " + strings.Join(parts, ", ")
}

// query is the run's cuisine or focus text, nil when there is none.
func query(req Request) *string {
	q := req.Cuisine
	if req.Mode == ModeKnown {
		q = req.Focus
	}
	if q == "" {
		return nil
	}
	return &q
}
