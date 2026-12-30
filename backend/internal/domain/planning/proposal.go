package planning

import (
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Proposal is what a chooser returns (D14): new sessions by string key and
// plates by cell whose composed components eat from a proposed session (by
// key), an existing one (by id) or, with neither, a fresh session of their
// own.
type Proposal struct {
	Sessions []ProposedSession
	Plates   []ProposedPlate
	// Notes is the chooser's short summary for the user.
	Notes string
	// Own is Notes without the lines the code appended: the chooser's own
	// words (the model's note, the heuristic's explore and no-main lines).
	// The saved note is Own plus lines computed from the plan as saved.
	Own string
	// OwnSet says the chooser filled Own (it may be empty).
	OwnSet bool
	// wishNotes say what of the run's wish the chooser could not keep to; the
	// saved note has them beside the wish.
	wishNotes []string
	// MaxCookDays is the days of cooking the instruction allows (0: no limit stated).
	MaxCookDays int
	// RepairAttempts is how many repair turns the chooser took (LLM, D12).
	RepairAttempts int
	// Light are the light requests the chooser was given, as it states them
	// (Merge adds them to the state's).
	Light []LightIntent
	// dayLost names what the heuristic's walks with fewer repeats of a dish on
	// one day (S12) gave up, for the run log (dayRepeats).
	dayLost []string
	// plain is the plan without the cooks this one makes on the day before a meal
	// that wants the dish (settleWalk); nil without such a cook.
	plain *Proposal
}

// ProposedSession is a session the proposal cooks.
type ProposedSession struct {
	Key            string
	FoodID         int64
	CookDate       time.Time
	CookSlotID     int64
	Portions       float64
	FrozenPortions float64
	Reason         string
	// coldFill marks a cook made without heat that takes no cooking time in
	// the heuristic walk's own count: while the generation counts such cooks
	// (State.coldCounts) only the one made for a meal nothing else could feed
	// (cookCold), and the check then leaves exactly these out. No cook ahead
	// goes beside it (aheadAt).
	coldFill bool
}

// ProposedPlate is a plate the proposal places. Eaters 0 means the
// household portions (D16). With PlateID set it adds its components to that
// existing plate instead (the side scope keeps the plate and its main).
type ProposedPlate struct {
	PlateID    int64
	Date       time.Time
	SlotID     int64
	Eaters     float64
	Components []ProposedComponent
	Reason     string
}

// ProposedComponent is a food on a proposed plate, per eater: a recipe with
// Portions, or a no-cook leaf with Grams.
type ProposedComponent struct {
	FoodID     int64
	Portions   float64
	Grams      float64
	SessionKey string
	SessionID  int64
	// Grows marks a component that eats a stored session (SessionID) which
	// exactly covers its meals: the session cooks these portions more when the
	// plate is saved (D11, plate.Sync), and Merge counts them the same way.
	Grows bool
}

// eaters resolves a proposed plate's eaters (D16).
func (p ProposedPlate) eaters(s State) float64 {
	if p.Eaters > 0 {
		return p.Eaters
	}
	return s.Profile.HouseholdPortions
}

// Merge returns the state with the target's draft rows replaced by the
// proposal: the plan the checker and the score judge. Confirmed rows stay
// even when the target names them (Check reports that as H6). A dropped
// session takes the components eating from it along. Proposed plates get
// negative ids (-1, -2, … in proposal order) and proposed sessions their
// key; a proposed plate with a PlateID adds its components to that plate. A
// stored session grows by the portions of the components marked Grows.
// s is not modified.
func Merge(s State, t Target, p Proposal) State {
	dropPlate := idSet(t.PlateIDs)
	targetSession := idSet(t.SessionIDs)

	out := s
	out.Light = UnionLight(s.Light, p.Light)
	dropSession := map[int64]bool{}
	out.Sessions = make([]Session, 0, len(s.Sessions)+len(p.Sessions))
	for _, ss := range s.Sessions {
		if targetSession[ss.ID] && !ss.Confirmed {
			dropSession[ss.ID] = true
			continue
		}
		out.Sessions = append(out.Sessions, ss)
	}
	out.Plates = make([]Plate, 0, len(s.Plates)+len(p.Plates))
	kept := make(map[int64]int, len(s.Plates))
	for _, pl := range s.Plates {
		if dropPlate[pl.ID] && !pl.Confirmed {
			continue
		}
		if len(dropSession) > 0 && slices.ContainsFunc(pl.Components, func(c Component) bool { return c.SessionKey == "" && dropSession[c.SessionID] }) {
			pl.Components = slices.DeleteFunc(slices.Clone(pl.Components), func(c Component) bool {
				return c.SessionKey == "" && dropSession[c.SessionID]
			})
		}
		kept[pl.ID] = len(out.Plates)
		out.Plates = append(out.Plates, pl)
	}
	for _, ps := range p.Sessions {
		out.Sessions = append(out.Sessions, Session{
			Key:      ps.Key,
			coldFill: ps.coldFill,
			CookSession: plate.CookSession{
				FoodID:         ps.FoodID,
				CookDate:       ps.CookDate,
				CookSlotID:     ps.CookSlotID,
				Portions:       ps.Portions,
				FrozenPortions: ps.FrozenPortions,
			},
		})
	}
	for i, pp := range p.Plates {
		comps := make([]Component, len(pp.Components))
		for j, pc := range pp.Components {
			portions, grams := pc.Portions, pc.Grams
			if pc.Grows {
				if k := slices.IndexFunc(out.Sessions, func(ss Session) bool { return ss.ID == pc.SessionID && !ss.Proposed() }); k >= 0 {
					out.Sessions[k].Portions += pp.eaters(s) * portions
				}
			}
			comps[j] = Component{FoodID: pc.FoodID, Portions: &portions, SessionKey: pc.SessionKey, SessionID: pc.SessionID, Proposed: true}
			if grams > 0 {
				comps[j].Portions, comps[j].Grams = nil, &grams
			}
		}
		if at, ok := kept[pp.PlateID]; ok && pp.PlateID != 0 {
			host := &out.Plates[at]
			host.Components = append(slices.Clone(host.Components), comps...)
			continue
		}
		out.Plates = append(out.Plates, Plate{
			ID:         -int64(i + 1),
			Date:       pp.Date,
			SlotID:     pp.SlotID,
			Eaters:     pp.eaters(s),
			Components: comps,
		})
	}
	return out
}

// ToSnapshot maps a proposal to the snapshot plate.Service.Apply writes
// (D10, D14): session keys become snapshot refs, existing session ids
// SessionLink{ID}, plates without eaters get the household portions (D16)
// and reasons are kept. A plate with a PlateID becomes a snapshot plate that
// Apply merges into that plate; its components sort after the ones the
// plate holds in s, so pass the state the chooser saw.
func ToSnapshot(p Proposal, s State) plate.PlanSnapshot {
	snap := plate.PlanSnapshot{
		Plates:   make([]plate.SnapshotPlate, 0, len(p.Plates)),
		Sessions: make([]plate.SnapshotSession, 0, len(p.Sessions)),
	}
	for _, ps := range p.Sessions {
		snap.Sessions = append(snap.Sessions, plate.SnapshotSession{
			Ref:            ps.Key,
			FoodID:         ps.FoodID,
			CookDate:       ps.CookDate.Format(time.DateOnly),
			CookSlotID:     ps.CookSlotID,
			Portions:       ps.Portions,
			FrozenPortions: ps.FrozenPortions,
			Reason:         reasonOf(ps.Reason),
		})
	}
	for _, pp := range p.Plates {
		offset := 0
		if pp.PlateID != 0 {
			if i := slices.IndexFunc(s.Plates, func(pl Plate) bool { return pl.ID == pp.PlateID }); i >= 0 {
				offset = len(s.Plates[i].Components)
			}
		}
		comps := make([]plate.SnapshotComponent, len(pp.Components))
		for i, pc := range pp.Components {
			portions := pc.Portions
			c := plate.SnapshotComponent{FoodID: pc.FoodID, Portions: &portions, SortOrder: offset + i}
			if pc.Grams > 0 {
				grams, unit := pc.Grams, "g"
				c.Portions, c.Amount, c.Unit = nil, &grams, &unit
			}
			switch {
			case pc.SessionKey != "":
				c.Session = &plate.SessionLink{Ref: pc.SessionKey}
			case pc.SessionID != 0:
				c.Session = &plate.SessionLink{ID: pc.SessionID}
			}
			comps[i] = c
		}
		sp := plate.SnapshotPlate{
			Date:       pp.Date.Format(time.DateOnly),
			SlotID:     pp.SlotID,
			Eaters:     pp.eaters(s),
			Reason:     reasonOf(pp.Reason),
			Components: comps,
		}
		if pp.PlateID != 0 {
			id := pp.PlateID
			sp.PlateID = &id
		}
		snap.Plates = append(snap.Plates, sp)
	}
	return snap
}

// reasonOf is a chooser's reason as a snapshot field: nil when empty.
func reasonOf(r string) *string {
	if r == "" {
		return nil
	}
	return &r
}

func idSet(ids []int64) map[int64]bool {
	m := make(map[int64]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}
