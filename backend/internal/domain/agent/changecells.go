package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// A change's cells: what each cell the change touched held before and after,
// derived from the change's plate events and its availability cells, and the
// undo groups those cells fall into. Everything here is derived from rows
// that are stored already, so it holds for old conversations too.

// FoodLookup loads foods by id, archived ones included (food repo).
type FoodLookup interface {
	LookupByIDs(ctx context.Context, ids []int64) (map[int64]*food.Food, error)
}

// SlotLister lists the slots (slot.Service).
type SlotLister interface {
	List(ctx context.Context, activeOnly bool) ([]slot.TimeSlot, error)
}

// ChangeUndo is the undo of one or more groups of cells of a change: the
// cell keys of every undone group and the rows they touched.
type ChangeUndo struct {
	ChangeID   int64
	Cells      []string
	PlateIDs   []int64
	SessionIDs []int64
	UndoneAt   time.Time
}

// cellKey is the key of a cell: "date|slot_id".
func cellKey(date string, slotID int64) string { return fmt.Sprintf("%s|%d", date, slotID) }

func eventKey(e plate.Event) string { return cellKey(e.Date.Format(time.DateOnly), e.SlotID) }

func splitKey(k string) (date string, slotID int64) {
	date, s, _ := strings.Cut(k, "|")
	_, _ = fmt.Sscan(s, &slotID)
	return date, slotID
}

func sessionNode(id int64) string { return fmt.Sprintf("s:%d", id) }

func isStale(err error) bool { return errors.Is(err, domain.ErrPlanChangeStale) }

// sessionEvent is a session event's snapshot: the session's id and its shape.
type sessionEvent struct {
	ID int64 `json:"id"`
	plate.SnapshotSession
}

// cellGroup is the cells that are undone together and the events that wrote
// them.
type cellGroup struct {
	cells                []string
	events               []plate.Event
	plateIDs, sessionIDs []int64
}

// cellPlan is a change's cells and groups. Pure: it needs no lookup.
type cellPlan struct {
	keys    []string // reported cells, by date then slot
	groupOf map[string]int
	groups  []cellGroup
	// orphans are events of rows that net out to nothing (a plate created and
	// deleted by the call): no cell reports them, a whole-change undo reverts
	// them.
	orphans []plate.Event

	beforePlate, afterPlate     map[string]*plate.SnapshotPlate
	beforeSession, afterSession map[string]*plate.SnapshotSession
	from                        map[string]string // after-plate cell -> cell it came from
	availBefore, availAfter     map[string]*CellOverride
	availKnown                  map[string]bool
}

type rowSpan struct{ first, last json.RawMessage }

// planOf derives the cells and groups of ch from its events (ascending).
func planOf(ch *Change, events []plate.Event) *cellPlan {
	p := &cellPlan{
		groupOf:       map[string]int{},
		beforePlate:   map[string]*plate.SnapshotPlate{},
		afterPlate:    map[string]*plate.SnapshotPlate{},
		beforeSession: map[string]*plate.SnapshotSession{},
		afterSession:  map[string]*plate.SnapshotSession{},
		from:          map[string]string{},
		availBefore:   map[string]*CellOverride{},
		availAfter:    map[string]*CellOverride{},
		availKnown:    map[string]bool{},
	}
	plates := map[int64]*rowSpan{}
	sessions := map[int64]*rowSpan{}
	written := map[int64]bool{} // sessions the call wrote
	for _, e := range events {
		spans, id := plates, int64(0)
		switch {
		case e.PlateID != nil:
			id = *e.PlateID
		case e.CookSessionID != nil:
			spans, id = sessions, *e.CookSessionID
		}
		if e.CookSessionID != nil {
			written[*e.CookSessionID] = true
		}
		if s := spans[id]; s != nil {
			s.last = e.After
		} else {
			spans[id] = &rowSpan{first: e.Before, last: e.After}
		}
	}

	uf := unionFind{}
	for _, e := range events {
		nodes := []string{eventKey(e)}
		if e.CookSessionID != nil {
			nodes = append(nodes, sessionNode(*e.CookSessionID))
		}
		for _, raw := range []json.RawMessage{e.Before, e.After} {
			if e.PlateID != nil {
				sp := decodePlate(raw)
				if sp == nil {
					continue
				}
				nodes = append(nodes, cellKey(sp.Date, sp.SlotID))
				for _, c := range sp.Components {
					if c.Session != nil && c.Session.ID != 0 && written[c.Session.ID] {
						nodes = append(nodes, sessionNode(c.Session.ID))
					}
				}
			} else if ss := decodeSession(raw); ss != nil {
				nodes = append(nodes, cellKey(ss.CookDate, ss.CookSlotID))
			}
		}
		uf.union(nodes...)
	}

	var reported []string
	report := func(k string) {
		if !slices.Contains(reported, k) {
			reported = append(reported, k)
		}
	}
	for _, cb := range ch.Cells {
		k := cellKey(cb.Date, cb.SlotID)
		uf.union(k)
		p.availBefore[k], p.availAfter[k], p.availKnown[k] = cb.Override, cb.After, true
		report(k)
	}
	for _, s := range plates {
		before, after := decodePlate(s.first), decodePlate(s.last)
		var bk, ak string
		if before != nil {
			bk = cellKey(before.Date, before.SlotID)
			if p.beforePlate[bk] == nil {
				p.beforePlate[bk] = before
			}
			report(bk)
		}
		if after != nil {
			ak = cellKey(after.Date, after.SlotID)
			if p.afterPlate[ak] == nil {
				p.afterPlate[ak] = after
			}
			report(ak)
			if before != nil && bk != ak {
				p.from[ak] = bk
			}
		}
	}
	// By session id: two batches cooked on one cell show the lower id's food.
	for _, id := range slices.Sorted(maps.Keys(sessions)) {
		s := sessions[id]
		if before := decodeSession(s.first); before != nil {
			k := cellKey(before.CookDate, before.CookSlotID)
			if p.beforeSession[k] == nil {
				p.beforeSession[k] = before
			}
			report(k)
		}
		if after := decodeSession(s.last); after != nil {
			k := cellKey(after.CookDate, after.CookSlotID)
			if p.afterSession[k] == nil {
				p.afterSession[k] = after
			}
			report(k)
		}
	}

	slices.SortFunc(reported, compareKeys)
	p.keys = reported
	roots := map[string]int{} // union-find root -> group index
	for _, k := range p.keys {
		r := uf.find(k)
		g, ok := roots[r]
		if !ok {
			g = len(p.groups)
			roots[r] = g
			p.groups = append(p.groups, cellGroup{})
		}
		p.groupOf[k] = g
		p.groups[g].cells = append(p.groups[g].cells, k)
	}
	for _, e := range events {
		if g, ok := roots[uf.find(eventKey(e))]; ok {
			p.groups[g].events = append(p.groups[g].events, e)
		} else {
			p.orphans = append(p.orphans, e)
		}
	}
	for i := range p.groups {
		p.groups[i].plateIDs, p.groups[i].sessionIDs = plate.EventRows(p.groups[i].events)
	}
	return p
}

func decodePlate(raw json.RawMessage) *plate.SnapshotPlate {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var sp plate.SnapshotPlate
	if json.Unmarshal(raw, &sp) != nil {
		return nil
	}
	return &sp
}

func decodeSession(raw json.RawMessage) *plate.SnapshotSession {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var se sessionEvent
	if json.Unmarshal(raw, &se) != nil {
		return nil
	}
	return &se.SnapshotSession
}

// compareKeys orders cell keys by date, then slot id.
func compareKeys(a, b string) int {
	ad, as := splitKey(a)
	bd, bs := splitKey(b)
	if c := strings.Compare(ad, bd); c != 0 {
		return c
	}
	switch {
	case as < bs:
		return -1
	case as > bs:
		return 1
	}
	return 0
}

// foodIDs are the foods the plan's snapshots name.
func (p *cellPlan) foodIDs() []int64 {
	var ids []int64
	for _, m := range []map[string]*plate.SnapshotSession{p.beforeSession, p.afterSession} {
		for _, ss := range m {
			ids = append(ids, ss.FoodID)
		}
	}
	for _, m := range []map[string]*plate.SnapshotPlate{p.beforePlate, p.afterPlate} {
		for _, sp := range m {
			for _, c := range sp.Components {
				ids = append(ids, c.FoodID)
			}
		}
	}
	return ids
}

// cells renders the plan's cells, each in state applied.
func (p *cellPlan) cells(foods map[int64]*food.Food, slotKeys map[int64]string) []llm.ChangeCell {
	out := make([]llm.ChangeCell, 0, len(p.keys))
	for _, k := range p.keys {
		date, slotID := splitKey(k)
		out = append(out, llm.ChangeCell{
			Key: k, Date: date, SlotID: slotID, SlotKey: slotKeys[slotID], Group: p.groupOf[k],
			Before: p.side(k, true, foods), After: p.side(k, false, foods), State: llm.CellStateApplied,
		})
	}
	return out
}

func (p *cellPlan) side(k string, before bool, foods map[int64]*food.Food) llm.ChangeCellState {
	pl, sess, avail := p.afterPlate[k], p.afterSession[k], p.availAfter[k]
	if before {
		pl, sess, avail = p.beforePlate[k], p.beforeSession[k], p.availBefore[k]
	}
	st := llm.ChangeCellState{Kind: llm.CellKindEmpty, Foods: []llm.ChangeCellFood{}}
	switch {
	case pl != nil:
		st.Kind = llm.CellKindPlate
		eaters := pl.Eaters
		st.Eaters = &eaters
		hasMain := false
		for _, c := range pl.Components {
			pos := c.Position
			if pos == "" {
				// A snapshot that predates positions: derive it like a write would.
				if f := foods[c.FoodID]; f != nil {
					pos = plate.DerivePosition(f, nil, hasMain)
				}
			}
			hasMain = hasMain || pos == plate.PositionMain
			st.Foods = append(st.Foods, llm.ChangeCellFood{Name: cellFoodName(foods, c.FoodID), Role: string(pos)})
		}
		if !before {
			st.From = p.from[k]
		}
	case avail != nil && availability.Mode(avail.CellMode) == availability.ModeNone:
		st.Kind = llm.CellKindNoPlate
	}
	if sess != nil {
		if pl == nil {
			// A cook-only cell: the batch's food is what the cell shows.
			st.Foods = append(st.Foods, llm.ChangeCellFood{Name: cellFoodName(foods, sess.FoodID), Role: llm.CellFoodRoleBatch})
		}
		portions, frozen := sess.Portions, sess.FrozenPortions
		st.Portions, st.Frozen = &portions, &frozen
	}
	return st
}

func cellFoodName(foods map[int64]*food.Food, id int64) string {
	if f := foods[id]; f != nil {
		return f.Name
	}
	return fmt.Sprintf("#%d", id)
}

// unionFind is a string-keyed disjoint set.
type unionFind map[string]string

func (u unionFind) find(x string) string {
	if _, ok := u[x]; !ok {
		u[x] = x
	}
	for u[x] != x {
		u[x] = u[u[x]]
		x = u[x]
	}
	return x
}

func (u unionFind) union(nodes ...string) {
	root := u.find(nodes[0])
	for _, n := range nodes[1:] {
		u[u.find(n)] = root
	}
}

// eventsOf loads the plate events of ch; none when it wrote none.
func (c *Changes) eventsOf(ctx context.Context, ch *Change) ([]plate.Event, error) {
	if ch.FirstEventID == nil {
		return nil, nil
	}
	return c.store.RunEvents(ctx, *ch.FirstEventID-1, *ch.LastEventID, ch.RunIDs)
}

// lookups loads the food names of plans in one query and the slot keys.
func (c *Changes) lookups(ctx context.Context, plans []*cellPlan) (foods map[int64]*food.Food, slotKeys map[int64]string, err error) {
	foods, slotKeys = map[int64]*food.Food{}, map[int64]string{}
	var ids []int64
	for _, p := range plans {
		ids = append(ids, p.foodIDs()...)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if c.foods != nil && len(ids) > 0 {
		found, err := c.foods.LookupByIDs(ctx, ids)
		if err != nil {
			return nil, nil, fmt.Errorf("change cells foods: %w", err)
		}
		for id, f := range found {
			foods[id] = f
		}
	}
	if c.slots != nil && len(plans) > 0 {
		list, err := c.slots.List(ctx, false)
		if err != nil {
			return nil, nil, fmt.Errorf("change cells slots: %w", err)
		}
		for _, sl := range list {
			slotKeys[sl.ID] = strings.TrimPrefix(sl.NameKey, "slot.")
		}
	}
	return foods, slotKeys, nil
}

// streamCells is the cells of a change just made, all applied.
func (c *Changes) streamCells(ctx context.Context, ch *Change, events []plate.Event) ([]llm.ChangeCell, error) {
	if ch.Tool == "confirm" {
		return nil, nil
	}
	p := planOf(ch, events)
	foods, slotKeys, err := c.lookups(ctx, []*cellPlan{p})
	if err != nil {
		return nil, err
	}
	return p.cells(foods, slotKeys), nil
}

// groupStates says, per group of ch, its state: undone, confirmed, stale or
// applied. tolerated is read lazily (undo chain).
func (c *Changes) groupStates(ctx context.Context, ch *Change, p *cellPlan, undone map[int]bool, set confirmedSet, later func() ([]plate.Event, error), tolerated func() (map[int64]bool, error)) ([]string, error) {
	states := make([]string, len(p.groups))
	for i, g := range p.groups {
		switch {
		case ch.UndoneAt != nil || undone[i]:
			states[i] = llm.CellStateUndone
			continue
		case ch.Tool != "confirm" && set.hitRows(g.plateIDs, g.sessionIDs):
			states[i] = llm.CellStateConfirmed
			continue
		}
		stale := false
		ev, err := later()
		if err != nil {
			return nil, err
		}
		if err := plate.CheckUntouchedIn(g.events, ev, tolerated); err != nil {
			if !isStale(err) {
				return nil, err
			}
			stale = true
		}
		for _, k := range g.cells {
			if stale || !p.availKnown[k] {
				continue
			}
			date, slotID := splitKey(k)
			d, err := time.Parse(time.DateOnly, date)
			if err != nil {
				return nil, fmt.Errorf("change cell date: %w", err)
			}
			cur, err := c.cells.Override(ctx, d, slotID)
			if err != nil {
				return nil, err
			}
			stale = !sameOverride(cellOverride(cur), p.availAfter[k])
		}
		states[i] = llm.CellStateApplied
		if stale {
			states[i] = llm.CellStateStale
		}
	}
	return states, nil
}
