package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/preset"
)

// presetTools returns the preset tools: list, get, create from plates,
// update, delete and apply (Presets spec §6.8). Copying a week is the
// user's (HTTP) action, not the agent's (Phase 4 D4).
func presetTools(svc Services) []Tool {
	return []Tool{
		toolListPresets(svc),
		toolGetPreset(svc),
		toolCreatePresetFromPlates(svc),
		toolUpdatePreset(svc),
		toolDeletePreset(svc),
		toolApplyPreset(svc),
	}
}

// PresetService abstracts the preset.Service surface used by agent tools so
// tests can stub it.
type PresetService interface {
	List(ctx context.Context, filter preset.ListFilter) (*preset.ListResult, error)
	Get(ctx context.Context, id int64) (*preset.Preset, error)
	CreateFromPlates(ctx context.Context, in preset.CreateFromPlatesInput) (*preset.Preset, error)
	Patch(ctx context.Context, id int64, in preset.PatchInput) (*preset.Preset, error)
	Delete(ctx context.Context, id int64) error
	Apply(ctx context.Context, id int64, req preset.ApplyRequest) (*preset.ApplyResult, error)
	KnownTags(ctx context.Context, limit int) ([]preset.TagUsage, error)
}

func toolListPresets(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "properties":{
        "search":{"type":"string"},
        "slot_id":{"type":"integer","minimum":1},
        "tag":{"type":"string"},
        "limit":{"type":"integer","minimum":1,"maximum":100},
        "offset":{"type":"integer","minimum":0}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "list_presets",
		Description: "List the user's saved presets, optionally filtered by name, slot_id, or tag. Returns id, name, plate count, slot_ids, tags, last_used_at, plus the top tags by frequency so you can prefer existing tags over coining duplicates. Returns JSON {presets:[{id, name, plate_count, slot_ids, tags, last_used_at?}], total, known_tags:[{tag, count}]}.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				Search string `json:"search"`
				SlotID int64  `json:"slot_id"`
				Tag    string `json:"tag"`
				Limit  int    `json:"limit"`
				Offset int    `json:"offset"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			filter := preset.ListFilter{
				Search: in.Search,
				Limit:  in.Limit,
				Offset: in.Offset,
				Sort:   preset.SortName,
			}
			if in.SlotID > 0 {
				filter.SlotIDs = []int64{in.SlotID}
			}
			if in.Tag != "" {
				filter.Tags = []string{in.Tag}
			}
			res, err := svc.Presets.List(ctx, filter)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			known, err := svc.Presets.KnownTags(ctx, 20)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			items := make([]map[string]any, len(res.Items))
			for i, p := range res.Items {
				items[i] = presetSummary(&p)
			}
			knownOut := make([]map[string]any, 0, len(known))
			for _, kt := range known {
				if !food.IsLabel(kt.Tag) {
					continue
				}
				knownOut = append(knownOut, map[string]any{"tag": kt.Tag, "count": kt.Count})
			}
			return mustJSON(map[string]any{
				"presets":    items,
				"total":      res.Total,
				"known_tags": knownOut,
			}), ToolEffectNone, nil
		},
	}
}

func toolGetPreset(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["preset_id"],
      "properties":{
        "preset_id":{"type":"integer","minimum":1}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "get_preset",
		Description: "Return a single preset with its plates and components fully expanded. Call this before apply_preset when you need to know which slots the preset covers or which foods it contains. Returns JSON {id, name, tags, plates:[{slot_id, components:[{food_id, sort_order, portions?, amount?, unit?, grams?, grams_source?, note?}]}]}.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				PresetID int64 `json:"preset_id"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			p, err := svc.Presets.Get(ctx, in.PresetID)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			return mustJSON(presetDetail(p)), ToolEffectNone, nil
		},
	}
}

func toolCreatePresetFromPlates(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["name","plate_ids"],
      "properties":{
        "name":{"type":"string","minLength":1},
        "plate_ids":{"type":"array","items":{"type":"integer","minimum":1},"minItems":1},
        "tags":{"type":"array","items":{"type":"string","minLength":1}}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "create_preset_from_plates",
		Description: "Create a new preset from one or more existing planner plates. Each plate becomes a PresetPlate bound to its slot, with components copied verbatim. Prefer tags already returned by list_presets' known_tags over coining near-duplicates. Returns the preset summary JSON {id, name, plate_count, slot_ids, tags}.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in preset.CreateFromPlatesInput
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			p, err := svc.Presets.CreateFromPlates(ctx, in)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			return mustJSON(presetSummary(p)), ToolEffectNone, nil
		},
	}
}

func toolUpdatePreset(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["preset_id"],
      "properties":{
        "preset_id":{"type":"integer","minimum":1},
        "name":{"type":"string","minLength":1},
        "add_tags":{"type":"array","items":{"type":"string","minLength":1}},
        "remove_tags":{"type":"array","items":{"type":"string","minLength":1}}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "update_preset",
		Description: "Rename a preset and/or add/remove tags. Plate and component edits inside a preset are not exposed to the agent in v1 — use create_preset_from_plates to capture a new variant instead. Returns the preset summary JSON {id, name, plate_count, slot_ids, tags}.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				PresetID   int64    `json:"preset_id"`
				Name       *string  `json:"name,omitempty"`
				AddTags    []string `json:"add_tags,omitempty"`
				RemoveTags []string `json:"remove_tags,omitempty"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			p, err := svc.Presets.Patch(ctx, in.PresetID, preset.PatchInput{
				Name: in.Name, AddTags: in.AddTags, RemoveTags: in.RemoveTags,
			})
			if err != nil {
				return nil, ToolEffectNone, err
			}
			return mustJSON(presetSummary(p)), ToolEffectNone, nil
		},
	}
}

func toolDeletePreset(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["preset_id"],
      "properties":{
        "preset_id":{"type":"integer","minimum":1}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "delete_preset",
		Description: "Delete a preset by id. Already-applied plates on the planner are not affected. Returns JSON {deleted:true}.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				PresetID int64 `json:"preset_id"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			if err := svc.Presets.Delete(ctx, in.PresetID); err != nil {
				return nil, ToolEffectNone, err
			}
			return mustJSON(map[string]any{"deleted": true}), ToolEffectNone, nil
		},
	}
}

func toolApplyPreset(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["preset_id","target_date"],
      "properties":{
        "preset_id":{"type":"integer","minimum":1},
        "target_date":{"type":"string","pattern":"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
        "on_conflict":{"type":"string","enum":["skip","overwrite"]},
        "slot_ids_filter":{"type":"array","items":{"type":"integer","minimum":1}}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "apply_preset",
		Description: "Apply a preset's plates onto target_date. Default on_conflict is 'skip' — leaves existing plates untouched. Use 'overwrite' only when the user explicitly asks to replace / rebuild / wipe. If the user's request targets a specific slot, set slot_ids_filter so multi-plate presets only land the relevant plate. The result enumerates created_plate_ids, replaced, skipped_occupied, skipped_unavailable (No-plate cells), and skipped_no_slot. Each list is [{date, slot_id}] except replaced; the result also has the `after` block (plates, sessions, issues). A routine that would break a must is not applied: the result is then {saved:false, refused, skipped:[{what, why}], next}, like a refused apply_changes.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				PresetID      int64   `json:"preset_id"`
				TargetDate    string  `json:"target_date"`
				OnConflict    string  `json:"on_conflict"`
				SlotIDsFilter []int64 `json:"slot_ids_filter"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			date, err := time.Parse("2006-01-02", in.TargetDate)
			if err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: target_date: %v", domain.ErrInvalidInput, err)
			}
			if err := guardDate(ctx, date); err != nil {
				return nil, ToolEffectNone, err
			}
			p, err := svc.Presets.Get(ctx, in.PresetID)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			result, refused, err := applyPresetGuarded(ctx, svc, p, preset.ApplyRequest{
				TargetDate:    date,
				OnConflict:    preset.ConflictMode(in.OnConflict),
				SlotIDsFilter: in.SlotIDsFilter,
			})
			if err != nil {
				return nil, ToolEffectNone, err
			}
			if refused != nil {
				return mustJSON(refused), ToolEffectNone, nil
			}
			// A routine whose cells were all skipped changed nothing: no change
			// line, and the reply says it was not applied (savedBlock).
			if len(result.CreatedPlateIDs)+len(result.Removed.Plates)+len(result.CreatedOverrides) > 0 {
				noteChange(ctx, "apply_preset", map[string]any{"name": food.Data(p.Name), "date": in.TargetDate})
			}
			return withEffect(ctx, svc, applyResultSummary(result), affected{Plates: result.CreatedPlateIDs, Dates: []string{in.TargetDate}}), ToolEffectNone, nil
		},
	}
}

// applyPresetGuarded applies a preset under the guard of apply_changes
// (runGuarded; brokenHard): a routine whose plates would open a hard issue,
// or make one worse (than the user keeps it), is not saved. The preset is applied
// and judged inside one unit of work that is rolled back on a refusal;
// refused is then the result, in the shape of a refused apply_changes call
// (saved false, refused, skipped with the reason in English and German,
// next). A break the user keeps that the routine leaves as it is refuses
// nothing. There is no part to save instead and no offer: a routine is one
// change, and no checked alternative to it exists.
func applyPresetGuarded(ctx context.Context, svc Services, p *preset.Preset, req preset.ApplyRequest) (result *preset.ApplyResult, refused map[string]any, err error) {
	w, ok := windowFrom(ctx)
	if !ok || svc.Tx == nil || svc.State == nil {
		return nil, nil, fmt.Errorf("%w: apply_preset is not available (no plan window, unit of work or plan reader)", domain.ErrInvalidInput)
	}
	ws := windowsFor(w, []string{req.TargetDate.Format(time.DateOnly)})
	before, err := evalWindows(ctx, svc, ws, false, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("read the plan before the change: %w", err)
	}
	acc := acceptedIn(ctx, svc, ws...)
	var hard []planning.Issue
	err = svc.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if result, err = svc.Presets.Apply(ctx, p.ID, req); err != nil {
			return err
		}
		after, err := evalWindows(ctx, svc, ws, false, nil)
		if err != nil {
			return fmt.Errorf("read the plan after the change: %w", err)
		}
		if hard = brokenHard(before, after, acc); len(hard) > 0 {
			return errDryRun // roll the routine back
		}
		return nil
	})
	if len(hard) == 0 {
		return result, nil, err
	}
	if !errors.Is(err, errDryRun) {
		return nil, nil, err
	}
	day := dayLabel(req.TargetDate)
	whatEN := "applying the routine " + food.Quote(p.Name) + " on " + day
	whatDE := "die Routine " + deQuote(p.Name) + " am " + deDay(day) + " anwenden"
	why, whyDE := hardWhyIn(ctx, svc, w, hard[0], before, acc)
	return nil, refusedWhole(whatEN, whatDE, why, whyDE, hard[0].Code), nil
}

// refusedWhole is the result of a call that is one change and was refused, in the
// shape of a refused apply_changes call; code is the issue it was refused for.
func refusedWhole(whatEN, whatDE, why, whyDE, code string) map[string]any {
	entry := map[string]any{"op": 1, "what": whatEN, "why": why, "why_de": whyDE}
	for k, v := range refusedFact(whatEN, whatDE, why, whyDE) {
		entry[k] = v
	}
	refused := map[string]any{
		"dry_run": false, "saved": false, "applied": []any{}, "refused": why,
		"skipped": []map[string]any{entry},
		"next":    "nothing was saved (left out: " + whatEN + " (" + why + ")); the program tells what was left out and why, and that no checked alternative exists: name none, promise none; apply nothing more unasked",
	}
	if code == planning.CodeFoodRule {
		refused["next"] = fmt.Sprint(refused["next"], "; ", planning.FoodRuleLimit)
	}
	refused["saved"], refused["status"] = saveStatus(refused)
	return refused
}

func presetSummary(p *preset.Preset) map[string]any {
	slotIDs := make([]int64, 0, len(p.Plates))
	seen := map[int64]struct{}{}
	for _, pp := range p.Plates {
		if _, ok := seen[pp.SlotID]; ok {
			continue
		}
		seen[pp.SlotID] = struct{}{}
		slotIDs = append(slotIDs, pp.SlotID)
	}
	out := map[string]any{
		"id":          p.ID,
		"name":        food.Data(p.Name),
		"plate_count": len(p.Plates),
		"slot_ids":    slotIDs,
		"tags":        food.Labels(p.Tags),
	}
	if p.LastUsedAt != nil {
		out["last_used_at"] = p.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func presetDetail(p *preset.Preset) map[string]any {
	plates := make([]map[string]any, len(p.Plates))
	for i, pp := range p.Plates {
		comps := make([]map[string]any, len(pp.Components))
		for j, c := range pp.Components {
			cm := map[string]any{
				"food_id":    c.FoodID,
				"sort_order": c.SortOrder,
			}
			if c.Portions != nil {
				cm["portions"] = *c.Portions
			}
			if c.Amount != nil {
				cm["amount"] = *c.Amount
			}
			if c.Unit != nil {
				cm["unit"] = *c.Unit
			}
			if c.Grams != nil {
				cm["grams"] = *c.Grams
			}
			if c.GramsSource != nil {
				cm["grams_source"] = *c.GramsSource
			}
			if c.Note != nil {
				cm["note"] = food.Data(*c.Note)
			}
			comps[j] = cm
		}
		plates[i] = map[string]any{
			"slot_id":    pp.SlotID,
			"sort_order": pp.SortOrder,
			"components": comps,
		}
	}
	out := presetSummary(p)
	out["plates"] = plates
	return out
}

func applyResultSummary(r *preset.ApplyResult) map[string]any {
	// Snapshot plate dates are already YYYY-MM-DD strings; pass them through.
	replaced := make([]map[string]any, len(r.Removed.Plates))
	for i, p := range r.Removed.Plates {
		replaced[i] = map[string]any{"date": p.Date, "slot_id": p.SlotID}
	}
	createdIDs := r.CreatedPlateIDs
	if createdIDs == nil {
		createdIDs = []int64{}
	}
	return map[string]any{
		"created_plate_ids":   createdIDs,
		"replaced":            replaced,
		"skipped_occupied":    cellList(r.SkippedOccupied),
		"skipped_unavailable": cellList(r.SkippedUnavailable),
		"skipped_no_slot":     cellList(r.SkippedNoSlot),
		"created_overrides":   cellList(r.CreatedOverrides),
		"skipped_overrides":   cellList(r.SkippedOverrides),
	}
}

func cellList(cells []plate.CellKey) []map[string]any {
	out := make([]map[string]any, len(cells))
	for i, c := range cells {
		out[i] = map[string]any{"date": c.Date.Format("2006-01-02"), "slot_id": c.SlotID}
	}
	return out
}
