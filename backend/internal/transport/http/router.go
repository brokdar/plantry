package http

import (
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/imagestore"
	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
	"github.com/jaltszeimer/plantry/backend/internal/domain/transfer"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
	plantrymw "github.com/jaltszeimer/plantry/backend/internal/transport/http/middleware"
)

// Handlers groups all per-aggregate HTTP handlers for route registration.
type Handlers struct {
	Foods         *handlers.FoodHandler
	LabelChecks   *handlers.LabelCheckHandler
	Lookup        *handlers.LookupHandler
	ImageProxy    *handlers.ImageProxyHandler
	PhotoSearch   *handlers.PhotoSearchHandler
	ImageStore    *imagestore.Store
	Slots         *handlers.SlotHandler
	Plates        *handlers.PlateHandler
	CookSessions  *handlers.CookSessionHandler
	PlanWrite     *handlers.PlanWriteHandler
	PlanRead      *handlers.PlanReadHandler
	PlanAccept    *handlers.PlanAcceptHandler
	PlanGenerate  *handlers.PlanGenerateHandler
	Today         *handlers.TodayHandler
	Profile       *handlers.ProfileHandler
	Kitchen       *handlers.KitchenHandler
	FoodRules     *handlers.FoodRuleHandler
	Taste         *handlers.TasteHandler
	Themes        *handlers.ThemeHandler
	Finds         *handlers.FindsHandler
	Sites         *handlers.SitesHandler
	LibraryReview *handlers.LibraryReviewHandler
	ChefPlan      *handlers.ChefPlanHandler
	NotForMe      *handlers.NotForMeHandler
	Presets       *handlers.PresetHandler
	AI            *handlers.AIHandler
	AIRuns        *handlers.AIRunsHandler
	AIRateLimiter *plantrymw.RateLimiter
	Feedback      *handlers.FeedbackHandler
	Import        *handlers.ImportHandler
	Discovery     *handlers.DiscoveryHandler
	Chef          *handlers.ChefHandler
	Tips          *handlers.TipHandler
	Settings      *handlers.SettingsHandler
	Shopping      *handlers.ShoppingHandler
	Availability  *handlers.AvailabilityHandler
	FoodEvents    *handlers.FoodEventHandler
	Substitutions *handlers.SubstitutionHandler
	Help          *handlers.HelpHandler
	RecipeChanges *handlers.RecipeChangeHandler
	Attributes    *handlers.AttributeHandler
	Setup         *handlers.SetupHandler
	Data          *handlers.DataHandler
	Live          *handlers.LiveHandler
	Recorder      *live.Recorder       // the live signal; nil records nothing
	Version       string               // build version shown by /api/health
	DevMode       bool                 // gates dev-only debug endpoints
	Dev           *handlers.DevHandler // /api/dev/*; set only in dev mode

	// TrustedOrigins: PLANTRY_TRUSTED_ORIGINS, extra origins allowed to write.
	TrustedOrigins []string
}

// afterWrite calls fn after a request that may have changed data and did not
// fail: any method but GET, HEAD and OPTIONS, answered below 400, and no dry
// run. The plan has many write paths (hand edits, undo and restore, the
// assistant, a re-plan, settings that change a rule); what must hold after
// each of them runs here once.
func afterWrite(fn func(*http.Request)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			read := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
			if read || r.URL.Query().Get("dry_run") == "1" {
				next.ServeHTTP(w, r)
				return
			}
			ww, ok := w.(middleware.WrapResponseWriter)
			if !ok {
				ww = middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			}
			next.ServeHTTP(ww, r)
			if ww.Status() < http.StatusBadRequest {
				fn(r)
			}
		})
	}
}

func NewRouter(logger *slog.Logger, staticHandler http.Handler, h Handlers) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	// No middleware.RealIP: it rewrites RemoteAddr from a client-supplied
	// X-Forwarded-For, which would let a caller dodge the per-IP rate limits.
	r.Use(plantrymw.SecurityHeaders())
	r.Use(plantrymw.Actor())
	r.Use(requestLogger(logger, h.Recorder))
	// Inside the request logger, so a panic still gets its 500 request line.
	r.Use(recoverer(logger))

	r.Route("/api", func(api chi.Router) {
		api.Use(plantrymw.MaxBodySize(bodyLimit))
		// No other site may change data: a cross-site browser request is
		// refused, and a write must carry JSON (or multipart on an upload),
		// which a browser sends across sites only after a CORS preflight that
		// this server never grants.
		api.Use(plantrymw.CrossSiteGuard(logger, h.TrustedOrigins))
		api.Use(plantrymw.RequireBodyType(logger, bodyType))
		if h.PlanAccept != nil {
			api.Use(afterWrite(h.PlanAccept.AfterWrite))
		}
		api.Get("/health", handlers.Health(h.Version))
		api.Get("/units", handlers.Units)

		if h.Live != nil {
			api.Get("/diagnostics", h.Live.Diagnostics)
			api.Post("/client-events", h.Live.ClientEvent)
			api.Post("/problem-reports", h.Live.Report)
		}

		if h.Foods != nil {
			api.Route("/foods", func(r chi.Router) {
				r.Get("/", h.Foods.List)
				r.Post("/", h.Foods.Create)
				r.Get("/macros", h.Foods.BatchMacros)
				r.Get("/needs-check", h.Foods.NeedsCheck)
				if h.LabelChecks != nil {
					r.Get("/label-checks", h.LabelChecks.List)
				}

				if h.Lookup != nil {
					r.Get("/lookup", h.Lookup.Lookup)
					r.Post("/resolve", h.Lookup.Resolve)
				}

				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", h.Foods.Get)
					r.Put("/", h.Foods.Update)
					r.Delete("/", h.Foods.Delete)
					if h.RecipeChanges != nil {
						r.Post("/ask", h.RecipeChanges.Ask)
						r.Post("/edit", h.RecipeChanges.Edit)
						r.Get("/check", h.RecipeChanges.Check)
						r.Get("/changes", h.RecipeChanges.Changes)
					}
					r.Get("/nutrition", h.Foods.Nutrition)
					r.Get("/scaled", h.Foods.Scaled)
					r.Post("/favorite", h.Foods.SetFavorite)
					r.Post("/fix-nutrition", h.Foods.FixNutrition)
					r.Post("/archive", h.Foods.Archive)
					r.Post("/restore", h.Foods.Unarchive)
					r.Put("/shop-section", h.Foods.SetShopSection)
					r.Put("/diet-class", h.Foods.SetDietClass)
					r.Put("/no-cook", h.Foods.SetNoCook)
					r.Put("/allergens", h.Foods.SetAllergens)
					if h.Attributes != nil {
						r.Get("/attributes", h.Attributes.Get)
						r.Put("/attributes", h.Attributes.Put)
					}
					r.Post("/variant", h.Foods.CreateVariant)
					r.Get("/variants", h.Foods.ListVariants)
					r.Get("/portions", h.Foods.ListPortions)
					r.Post("/portions", h.Foods.UpsertPortion)
					r.Delete("/portions/{unit}", h.Foods.DeletePortion)
					r.Post("/sync-portions", h.Foods.SyncPortions)
					if h.Lookup != nil {
						r.Post("/refetch", h.Lookup.Refetch)
					}
					if h.Foods.HasImageStore() {
						r.Post("/image", h.Foods.Upload)
						r.Delete("/image", h.Foods.DeleteImage)
					}
				})
			})
		}

		if h.Slots != nil {
			api.Route("/settings/slots", func(r chi.Router) {
				r.Get("/", h.Slots.List)
				r.Get("/bands", h.Slots.Bands)
				r.Put("/bands", h.Slots.SetBands)
				r.Post("/bands/preset", h.Slots.ApplyPreset)
				r.Post("/", h.Slots.Create)
				r.Put("/{id}", h.Slots.Update)
				r.Delete("/{id}", h.Slots.Delete)
			})
		}

		if h.Plates != nil {
			api.Route("/plates", func(r chi.Router) {
				r.Post("/", h.Plates.Create)
				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", h.Plates.Get)
					r.Put("/", h.Plates.Update)
					r.Delete("/", h.Plates.Delete)
					r.Post("/components", h.Plates.AddComponent)
					r.Put("/components/{pcId}", h.Plates.UpdateComponent)
					r.Delete("/components/{pcId}", h.Plates.DeleteComponent)
					r.Post("/move", h.Plates.Move)
					r.Post("/replace", h.Plates.Replace)
					r.Post("/copy", h.Plates.Copy)
					r.Post("/confirm", h.Plates.Confirm)
					r.Post("/unlock", h.Plates.Unlock)
					if h.Feedback != nil {
						r.Put("/feedback", h.Feedback.Put)
						r.Delete("/feedback", h.Feedback.Delete)
					}
				})
			})
		}

		if h.CookSessions != nil {
			api.Route("/cook-sessions/{id}", func(r chi.Router) {
				r.Get("/", h.CookSessions.Get)
				r.Put("/", h.CookSessions.Update)
				r.Delete("/", h.CookSessions.Delete)
				r.Get("/leftover-cells", h.CookSessions.LeftoverCells)
				r.Post("/leftovers", h.CookSessions.Leftovers)
				r.Post("/move-cook", h.CookSessions.MoveCook)
				r.Post("/confirm", h.CookSessions.Confirm)
				r.Post("/unlock", h.CookSessions.Unlock)
				if h.Substitutions != nil {
					r.Post("/overrides", h.Substitutions.Apply)
					r.Delete("/overrides", h.Substitutions.Remove)
					r.Post("/overrides/keep", h.Substitutions.Keep)
				}
			})
		}

		if h.Substitutions != nil {
			api.Get("/substitutes", h.Substitutions.Options)
		}
		if h.Help != nil {
			api.Post("/help", h.Help.Help)
			api.Put("/chef/help/{runId}/verdict", h.Help.Verdict)
		}

		if h.PlanWrite != nil || h.PlanRead != nil || h.PlanGenerate != nil || h.PlanAccept != nil {
			api.Route("/plan", func(r chi.Router) {
				if h.PlanRead != nil {
					r.Get("/", h.PlanRead.Get)
				}
				if h.PlanWrite != nil {
					r.Delete("/", h.PlanWrite.Clear)
					r.Post("/restore", h.PlanWrite.Restore)
					if h.Availability != nil {
						r.Post("/revert", h.Availability.Revert)
					}
				}
				if h.PlanAccept != nil {
					r.Post("/issues/accept", h.PlanAccept.Accept)
					r.Post("/issues/unaccept", h.PlanAccept.Unaccept)
				}
				if h.PlanGenerate != nil {
					r.Post("/generate", h.PlanGenerate.Generate)
					r.Post("/regenerate", h.PlanGenerate.Regenerate)
					r.Get("/regenerate/preview", h.PlanGenerate.RegeneratePreview)
					r.Get("/runs/{id}", h.PlanGenerate.Run)
					r.Get("/replan/preview", h.PlanGenerate.ReplanPreview)
					r.Post("/replan", h.PlanGenerate.Replan)
					r.Post("/alternatives", h.PlanGenerate.Alternatives)
					r.Post("/ways", h.PlanGenerate.Ways)
				}
				if h.ChefPlan != nil {
					r.Post("/opened", h.ChefPlan.Opened)
					r.Get("/assistant", h.ChefPlan.Assistant)
					r.Post("/assistant/finds/{id}/undo", h.ChefPlan.UndoPlaced)
				}
			})
		}

		if h.DevMode && h.Dev != nil {
			api.Get("/dev/clock", h.Dev.GetClock)
			api.Put("/dev/clock", h.Dev.SetClock)
		}

		if h.Today != nil {
			api.Get("/today", h.Today.Get)
		}

		if h.Profile != nil {
			api.Route("/profile", func(r chi.Router) {
				r.Get("/", h.Profile.Get)
				r.Put("/", h.Profile.Update)
				r.Get("/restriction-allergens", h.Profile.RestrictionAllergens)
			})
		}

		if h.NotForMe != nil {
			api.Post("/foods/{id}/not-for-me", h.NotForMe.Post)
			api.Post("/foods/{id}/trial-seen", h.NotForMe.TrialSeen)
		}
		if h.Finds != nil {
			api.Get("/finds", h.Finds.List)
			api.Post("/finds", h.Finds.Create)
			api.Get("/finds/{id}", h.Finds.Get)
			api.Post("/chef/fill-library", h.Finds.FillLibrary)
			api.Post("/finds/{id}/keep", h.Finds.Keep)
			api.Post("/finds/{id}/discard", h.Finds.Discard)
		}
		if h.Sites != nil {
			api.Get("/chef/sites", h.Sites.List)
			api.Post("/chef/sites", h.Sites.Add)
			api.Put("/chef/sites/{domain}", h.Sites.SetEnabled)
			api.Delete("/chef/sites/{domain}", h.Sites.Remove)
			api.Post("/chef/sites/{domain}/retry", h.Sites.Retry)
		}
		if h.LibraryReview != nil {
			api.Get("/library-review", h.LibraryReview.Get)
			api.Post("/library-review/dismiss", h.LibraryReview.Dismiss)
			api.Post("/library-review/variants", h.LibraryReview.MakeVariants)
		}
		if h.Themes != nil {
			api.Route("/windows/{start}/themes", func(r chi.Router) {
				r.Get("/", h.Themes.Get)
				r.Post("/", h.Themes.Post)
				r.Delete("/{id}", h.Themes.Delete)
				r.Post("/suggestion/accept", h.Themes.Accept)
				r.Post("/suggestion/decline", h.Themes.Decline)
			})
		}
		if h.Taste != nil {
			api.Get("/taste", h.Taste.Get)
			api.Delete("/taste/items/{id}", h.Taste.Delete)
			api.Put("/taste/items/{id}", h.Taste.Put)
			api.Post("/taste/cuisines", h.Taste.PutCuisine)
			api.Post("/taste/items/{id}/never", h.Taste.MakeNever)
			api.Post("/taste/statements/confirm", h.Taste.Confirm)
			api.Post("/taste/propose", h.Taste.Propose)
			api.Put("/taste/never/{id}", h.Taste.AddNever)
			api.Delete("/taste/never/{id}", h.Taste.RemoveNever)
		}
		if h.FoodRules != nil {
			api.Get("/food-rules", h.FoodRules.List)
			api.Put("/food-rules", h.FoodRules.Replace)
			api.Post("/food-rules/suggest", h.FoodRules.Suggest)
		}
		if h.Kitchen != nil {
			api.Route("/kitchen", func(r chi.Router) {
				r.Get("/", h.Kitchen.Get)
				r.Put("/", h.Kitchen.Update)
				r.Put("/basics/{id}", h.Kitchen.AddBasic)
				r.Delete("/basics/{id}", h.Kitchen.RemoveBasic)
			})
		}

		if h.Presets != nil {
			api.Route("/presets", func(r chi.Router) {
				r.Get("/", h.Presets.List)
				r.Get("/known-tags", h.Presets.KnownTags)
				r.Post("/", h.Presets.Create)
				r.Post("/copy-week", h.Presets.CopyWeek)
				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", h.Presets.Get)
					r.Put("/", h.Presets.Update)
					r.Patch("/", h.Presets.Patch)
					r.Delete("/", h.Presets.Delete)
					r.Post("/duplicate", h.Presets.Duplicate)
					r.Post("/apply", h.Presets.Apply)
				})
			})
		}

		if h.AI != nil || h.AIRuns != nil {
			api.Route("/ai", func(r chi.Router) {
				if h.AI != nil {
					limiter := h.AIRateLimiter
					if limiter == nil {
						limiter = plantrymw.NewRateLimiter(0)
					}
					r.With(limiter.Middleware("error.ai.rate_limit_exceeded")).
						Post("/chat", h.AI.Chat)
					r.Get("/conversations", h.AI.ListConversations)
					r.Route("/conversations/{id}", func(r chi.Router) {
						r.Get("/", h.AI.GetConversation)
						r.Delete("/", h.AI.DeleteConversation)
					})
					r.Post("/changes/{id}/undo", h.AI.UndoChange)
					if h.DevMode {
						r.Get("/debug/system-prompt", h.AI.DebugSystemPrompt)
					}
				}
				if h.AIRuns != nil {
					r.Get("/runs", h.AIRuns.List)
					r.Get("/runs/{id}", h.AIRuns.Get)
					r.Get("/insights", h.AIRuns.Insights)
					r.Get("/prices", h.AIRuns.Prices)
				}
			})
		}

		if h.Settings != nil {
			api.Route("/settings", func(r chi.Router) {
				r.Get("/", h.Settings.List)
				r.Put("/{key}", h.Settings.Set)
				r.Delete("/{key}", h.Settings.Delete)
				r.Get("/system", h.Settings.System)
				r.Get("/ai", h.Settings.AISummary)
				r.Post("/ai/models", h.Settings.Models)
			})
		}

		if h.PhotoSearch != nil {
			api.Get("/photos/search", h.PhotoSearch.Search)
		}
		if h.ImageProxy != nil {
			api.Post("/image/fetch-url", h.ImageProxy.Fetch)
		}

		if h.Import != nil {
			api.Route("/import", func(r chi.Router) {
				r.Post("/extract", h.Import.Extract)
				r.Post("/check", h.Import.Check)
				r.Post("/check/outcome", h.Import.CheckOutcome)
				r.Post("/resolve", h.Import.Resolve)
				r.Get("/lookup", h.Import.LookupLine)
			})
		}

		if h.Discovery != nil {
			api.Route("/discovery", func(r chi.Router) {
				r.Post("/", h.Discovery.Start)
				r.Get("/runs/{id}", h.Discovery.Run)
				r.Get("/daily", h.Discovery.Daily)
				r.Post("/daily/another", h.Discovery.Another)
				r.Get("/suggestions", h.Discovery.List)
				r.Post("/suggestions/{id}/accept", h.Discovery.Accept)
				r.Post("/suggestions/{id}/reject", h.Discovery.Reject)
			})
		}

		if h.Chef != nil {
			api.Get("/chef/spend", h.Chef.Spend)
			api.Get("/chef/labelling", h.Chef.LabellingEstimate)
			api.Post("/chef/labelling", h.Chef.LabelLibrary)
		}

		if h.Tips != nil {
			api.Get("/tips", h.Tips.List)
			api.Post("/tips/{id}/apply", h.Tips.Apply)
			api.Post("/tips/{id}/dismiss", h.Tips.Dismiss)
			api.Get("/chef/insights", h.Tips.Insights)
			api.Get("/chef/trial-export", h.Tips.TrialExport)
		}

		if h.Shopping != nil {
			api.Get("/shopping-list", h.Shopping.List)
		}

		if h.FoodEvents != nil {
			api.Post("/food-events/revert", h.FoodEvents.Revert)
		}

		if h.Availability != nil {
			api.Route("/availability", func(r chi.Router) {
				r.Get("/", h.Availability.List)
				r.Get("/defaults", h.Availability.GetDefaults)
				r.Put("/defaults", h.Availability.PutDefaults)
				r.Post("/away", h.Availability.PostAway)
				r.Put("/{date}/{slotId}", h.Availability.PutOverride)
				r.Delete("/{date}/{slotId}", h.Availability.DeleteOverride)
			})
		}

		if h.Data != nil {
			api.Get("/data/export", h.Data.Export)
			api.Post("/data/import", h.Data.Import)
			api.Get("/data/import/{id}", h.Data.ImportStatus)
		}

		if h.Setup != nil {
			api.Get("/setup", h.Setup.Get)
			api.Post("/setup/complete", h.Setup.Complete)
		}
	})

	// Stored images; ?w= picks a smaller copy.
	if h.ImageStore != nil {
		r.Handle("/images/*", http.StripPrefix("/images/", h.ImageStore))
	}

	if staticHandler != nil {
		r.Handle("/*", staticHandler)
	}

	return r
}

// uploadPath matches the routes that take a multipart/form-data body.
var uploadPath = regexp.MustCompile(`^/api/foods/[^/]+/image$`)

// importPath takes an export zip as an application/zip body.
const importPath = "/api/data/import"

// bodyType is the media type a write to r's route must carry.
func bodyType(r *http.Request) string {
	switch {
	case uploadPath.MatchString(r.URL.Path):
		return "multipart/form-data"
	case r.URL.Path == importPath:
		return "application/zip"
	}
	return "application/json"
}

// bodyLimit caps a request body: 10 MB (an image upload fits), an import
// transfer.UploadMax.
func bodyLimit(r *http.Request) int64 {
	if r.URL.Path == importPath {
		return transfer.UploadMax
	}
	return 10 << 20
}

// requestLogger logs each request, records it for the live signal and names
// it to the client in X-Request-Id.
func requestLogger(logger *slog.Logger, rec *live.Recorder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			w.Header().Set("X-Request-Id", middleware.GetReqID(r.Context()))
			ww := &observedWriter{WrapResponseWriter: middleware.NewWrapResponseWriter(w, r.ProtoMajor)}
			next.ServeHTTP(ww, r)
			took := time.Since(start)
			level := slog.LevelInfo
			if ww.Status() >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			logger.Log(r.Context(), level, "http.request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", took.Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
			observe(rec, r, ww, took)
		})
	}
}

// panicFrame is the app's function that panicked: the first one below the
// runtime's panic machinery, called from the deferred recover.
func panicFrame() string {
	var pcs [32]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(1, pcs[:])])
	panicked := false
	for more := true; more; {
		var f runtime.Frame
		f, more = frames.Next()
		switch {
		case f.Function == "runtime.gopanic":
			panicked = true
		case panicked && strings.Contains(f.Function, "/plantry/backend/"):
			return live.FuncName(f.Function)
		}
	}
	return ""
}

// recoverer turns a panic into a 500 and one JSON error line (request id,
// route, panic value, stack): the log is all the operator has.
func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler {
					panic(v)
				}
				if o, ok := w.(*observedWriter); ok {
					o.outcome = handlers.Outcome{Cause: fmt.Errorf("panic: %v", v), Frame: panicFrame(), Panicked: true}
				}
				logger.ErrorContext(r.Context(), "http.panic",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", fmt.Sprint(v),
					"stack", string(debug.Stack()),
					"request_id", middleware.GetReqID(r.Context()),
				)
				// Only before the reply started: a second header makes net/http
				// print a plain-text line into the JSON log.
				if ww, ok := w.(middleware.WrapResponseWriter); !ok || ww.Status() == 0 {
					w.WriteHeader(http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
