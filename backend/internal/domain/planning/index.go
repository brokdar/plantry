package planning

import (
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// cellID is a location-independent map key for a (date, slot) cell.
type cellID struct {
	day  int
	slot int64
}

// dayOf is t's year*1000 + day of the year. One calendar conversion
// (t.Date) instead of two (Year and YearDay): the planner calls it in its
// innermost loops.
func dayOf(t time.Time) int {
	y, m, d := t.Date()
	yd := daysBefore[m-1] + d
	if m > time.February && y%4 == 0 && (y%100 != 0 || y%400 == 0) {
		yd++
	}
	return y*1000 + yd
}

// daysBefore are the days of a non-leap year before each month.
var daysBefore = [12]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}

func idOf(c plate.CellKey) cellID { return cellID{day: dayOf(c.Date), slot: c.SlotID} }

// sessionRef names a session: a persisted one by id, a proposed one by key.
type sessionRef struct {
	id  int64
	key string
}

func refOf(c Component) (sessionRef, bool) {
	switch {
	case c.SessionKey != "":
		return sessionRef{key: c.SessionKey}, true
	case c.SessionID != 0:
		return sessionRef{id: c.SessionID}, true
	}
	return sessionRef{}, false
}

func (s Session) ref() sessionRef {
	if s.Proposed() {
		return sessionRef{key: s.Key}
	}
	return sessionRef{id: s.ID}
}

// cookEvent is one recipe cooked at a cell: a session (session ≥ 0), or a
// composed component without a session on an unconfirmed plate (plate ≥ 0),
// which Apply cooks fresh for its plate.
type cookEvent struct {
	foodID    int64
	cell      plate.CellKey
	confirmed bool
	// proposed marks a cook a proposal added (see Merge).
	proposed bool
	session  int
	plate    int
}

// index is a State with the lookups the rules and the score share, built
// once per Check or Score.
type index struct {
	s       State
	t       Target
	pol     Policy
	cells   map[cellID]Cell
	target  map[cellID]bool
	days    []time.Time // dates with a target cell, ascending
	byCell  map[cellID][]int
	byPlate map[int64]int
	// accounts memoises the account of every day (dayAccounts(x.days)): the
	// evaluation asks for it once per rule.
	accounts []DayKcal
	haveAcc  bool
	byRef    map[sessionRef]int
	// dupKeys are the proposed session keys used more than once, in
	// first-seen order.
	dupKeys []string
	// s9 caches the keys of the state's S9 issues (see addOnKeys).
	s9    map[string]bool
	links map[sessionRef][]plate.Link
	// cooks are the state's cook events (see cookEvent), sessions first.
	cooks []cookEvent
	// elig memoises eligibleCands.
	elig     []eligCand
	haveElig bool
	// merged reports whether the state holds proposed rows: a run's result
	// rather than persisted data.
	merged bool
	// weekOpts asks the S7 week issues for their swap options (EvaluateWeek).
	weekOpts bool
	// noOptions skips the verified options of the energy and protein issues
	// (the planner's own re-checks read only which issues are open).
	noOptions bool
	// occasions holds each day's cooking occasions (H2): the distinct cook
	// cells of sessions and of fresh components without a session, routine
	// cells and recipes made without heat excluded.
	occasions map[int]map[cellID]bool
	// heat are the occasions that cook with heat: what is left of them when a
	// generation counts its cooks without heat too (State.coldCounts).
	heat map[int]map[cellID]bool
	// repick re-picks the side of a swapped main (guardWeek, plate fit on).
	repick sidePicker
}

func newIndex(s State, t Target) *index {
	x := &index{
		s:         s,
		t:         t,
		pol:       PolicyOf(s.Profile),
		cells:     make(map[cellID]Cell, len(s.Cells)),
		target:    make(map[cellID]bool, len(t.Cells)),
		byCell:    make(map[cellID][]int, len(s.Plates)),
		byPlate:   make(map[int64]int, len(s.Plates)),
		byRef:     make(map[sessionRef]int, len(s.Sessions)),
		links:     make(map[sessionRef][]plate.Link, len(s.Sessions)),
		occasions: map[int]map[cellID]bool{},
		heat:      map[int]map[cellID]bool{},
	}
	for _, c := range s.Cells {
		x.cells[idOf(c.Key())] = c
	}
	seenDay := map[int]bool{}
	for _, c := range t.Cells {
		x.target[idOf(c)] = true
		if d := dayOf(c.Date); !seenDay[d] {
			seenDay[d] = true
			x.days = append(x.days, c.Date)
		}
	}
	slices.SortFunc(x.days, time.Time.Compare)
	for i, ss := range s.Sessions {
		r := ss.ref()
		if _, dup := x.byRef[r]; dup && ss.Proposed() {
			if !slices.Contains(x.dupKeys, ss.Key) {
				x.dupKeys = append(x.dupKeys, ss.Key)
			}
			continue
		}
		x.byRef[r] = i
		x.addOccasion(ss.CookCell(), ss.FoodID, ss.Proposed() && !ss.coldFill)
		x.cooks = append(x.cooks, cookEvent{foodID: ss.FoodID, cell: ss.CookCell(), confirmed: ss.Confirmed, proposed: ss.Proposed(), session: i, plate: -1})
		x.merged = x.merged || ss.Proposed()
	}
	for i, p := range s.Plates {
		cid := idOf(p.Cell())
		x.byCell[cid] = append(x.byCell[cid], i)
		x.byPlate[p.ID] = i
		for _, c := range p.Components {
			x.merged = x.merged || c.Proposed
			r, linked := refOf(c)
			if !linked {
				if c.Portions != nil {
					x.addOccasion(p.Cell(), c.FoodID, c.Proposed)
					if !p.Confirmed {
						x.cooks = append(x.cooks, cookEvent{foodID: c.FoodID, cell: p.Cell(), proposed: c.Proposed, session: -1, plate: i})
					}
				}
				continue
			}
			portions := 0.0
			if c.Portions != nil {
				portions = *c.Portions
			}
			x.links[r] = append(x.links[r], plate.Link{
				PlateID: p.ID, FoodID: c.FoodID, Cell: p.Cell(), PerEater: portions, Eaters: p.Eaters,
			})
		}
	}
	return x
}

// routine reports whether c is a routine cell.
func (x *index) routine(c plate.CellKey) bool {
	cell, ok := x.cells[idOf(c)]
	return ok && cell.Mode == availability.ModeRoutine
}

// routineFoods are the non-main foods (breakfast, standalone or role-less) the
// target's plates on routine cells eat: a routine breakfast is never planned
// into lunch or dinner. A real main stays plannable even if a routine eats it.
func (x *index) routineFoods() map[int64]bool {
	out := map[int64]bool{}
	for _, p := range x.s.Plates {
		if !x.routine(p.Cell()) || !x.inTarget(p.Cell()) {
			continue
		}
		for _, c := range p.Components {
			if f, ok := x.food(c.FoodID); ok && f.Role == food.RoleMain {
				continue
			}
			out[c.FoodID] = true
		}
	}
	return out
}

// addOccasion counts a cook of food on c as a cooking time of c's day. A
// routine cell is none, and neither is a recipe made without heat
// (FoodFacts.NoHeat): it stays a cook of x.cooks (variety, kitchen minutes).
// While a plan is generated (State.coldCounts) a cook the proposal adds
// without heat (added) counts all the same.
func (x *index) addOccasion(c plate.CellKey, food int64, added bool) {
	if x.routine(c) {
		return
	}
	cid, cold := idOf(c), x.s.Foods[food].NoHeat
	add := func(days map[int]map[cellID]bool) {
		if days[cid.day] == nil {
			days[cid.day] = map[cellID]bool{}
		}
		days[cid.day][cid] = true
	}
	if !cold {
		add(x.heat)
	}
	if !cold || (added && x.s.coldCounts) {
		add(x.occasions)
	}
}

// heatLeft reports whether day d may still cook with heat: a cooking day of the
// household with a cooking time left, and the week with a cooking day left. A
// run and the saved plan give the same answer.
func (x *index) heatLeft(d time.Time) bool {
	n, limit := len(x.heat[dayOf(d)]), x.s.Settings.MaxCookOccasionsPerDay
	if !x.s.Profile.CookDays.Cooks(d.Weekday()) || (limit > 0 && n >= limit) {
		return false
	}
	week, limited := x.s.weekCookLimit()
	days := 0
	for _, o := range x.s.Window.Days() {
		if len(x.heat[dayOf(o)]) > 0 {
			days++
		}
	}
	return !limited || n > 0 || days < week
}

func (x *index) inTarget(c plate.CellKey) bool { return x.target[idOf(c)] }

func (x *index) food(id int64) (FoodFacts, bool) {
	f, ok := x.s.Foods[id]
	return f, ok
}

// keepDays resolves a session food's keep days.
func (x *index) keepDays(foodID int64) int {
	f := x.s.Foods[foodID]
	return x.s.Settings.KeepDays(f.KeepDays)
}

// checked reports whether a session is the target's business: proposed, or
// eaten from a target cell.
func (x *index) checked(ss Session) bool {
	if ss.Proposed() || x.inTarget(ss.CookCell()) {
		return true
	}
	for _, l := range x.links[ss.ref()] {
		if x.inTarget(l.Cell) {
			return true
		}
	}
	return false
}

// usage is what a session's links consume.
func (x *index) usage(ss Session) plate.Usage {
	return plate.Consumption(ss.CookSession, x.links[ss.ref()], x.keepDays(ss.FoodID))
}

// spare is what no plate eats of a session: portions for fresh and leftover
// plates, and frozen ones. A batch that shrank with a removed plate may still
// count more portions as frozen than it has left.
func (x *index) spare(ss Session) (free, frozen float64) {
	use := x.usage(ss)
	return min(ss.Portions-ss.FrozenPortions-(use.Total-use.Frozen), ss.Portions-use.Total), min(ss.FrozenPortions-use.Frozen, ss.Portions-use.Total)
}

// varietyRole reports whether H8 applies to a recipe of role r: mains,
// standalones and recipes without a role. Sides, sauces, drinks and desserts
// repeat by design.
func varietyRole(r food.Role) bool {
	switch r {
	case food.RoleMain, food.RoleStandalone, "":
		return true
	}
	return false
}
