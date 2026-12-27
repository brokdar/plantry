package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

const dateLayout = "2006-01-02"

// PlateRepo implements plate.Repository backed by SQLite.
type PlateRepo struct {
	conn
}

// NewPlateRepo creates a SQLite-backed plate repository.
func NewPlateRepo(db *sql.DB) *PlateRepo {
	return &PlateRepo{conn: newConn(db)}
}

// Create inserts the plate and its components atomically.
func (r *PlateRepo) Create(ctx context.Context, p *plate.Plate) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		q := r.queriesFor(ctx)
		row, err := q.CreatePlate(ctx, sqlcgen.CreatePlateParams{
			SlotID:  p.SlotID,
			Note:    toNullString(p.Note),
			Date:    p.Date.Format(dateLayout),
			Eaters:  p.Eaters,
			State:   string(p.State),
			AiRunID: toNullInt64(p.AIRunID),
			Reason:  toNullString(p.Reason),
		})
		if err != nil {
			if isForeignKeyViolation(err) {
				return fmt.Errorf("%w: invalid slot or ai run reference", domain.ErrInvalidInput)
			}
			if isUniqueViolation(err, "plates.date") {
				return fmt.Errorf("%w: %s slot %d", domain.ErrCellOccupied, p.DateString(), p.SlotID)
			}
			return err
		}
		if err := mapPlateToDomain(&row, p); err != nil {
			return err
		}
		for i := range p.Components {
			pc := &p.Components[i]
			pc.PlateID = p.ID
			pcRow, err := q.CreatePlateComponent(ctx, plateComponentParams(pc))
			if err != nil {
				if isForeignKeyViolation(err) {
					return fmt.Errorf("%w: invalid food or session reference", domain.ErrInvalidInput)
				}
				return err
			}
			mapPlateComponentToDomain(&pcRow, pc)
		}
		return nil
	})
}

// Reinsert inserts p with its own id (a plate an undo brings back, Phase 4
// D13) and its components.
func (r *PlateRepo) Reinsert(ctx context.Context, p *plate.Plate) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		q := r.queriesFor(ctx)
		err := q.ReinsertPlate(ctx, sqlcgen.ReinsertPlateParams{
			ID:      p.ID,
			SlotID:  p.SlotID,
			Note:    toNullString(p.Note),
			Date:    p.Date.Format(dateLayout),
			Eaters:  p.Eaters,
			State:   string(p.State),
			AiRunID: toNullInt64(p.AIRunID),
			Reason:  toNullString(p.Reason),
		})
		if err != nil {
			if isUniqueViolation(err, "plates.date") {
				return fmt.Errorf("%w: %s slot %d", domain.ErrCellOccupied, p.DateString(), p.SlotID)
			}
			return err
		}
		for i := range p.Components {
			pc := &p.Components[i]
			pc.PlateID = p.ID
			pcRow, err := q.CreatePlateComponent(ctx, plateComponentParams(pc))
			if err != nil {
				return err
			}
			mapPlateComponentToDomain(&pcRow, pc)
		}
		return nil
	})
}

// HoldTips lists the chef tip rows that point at the plates.
func (r *PlateRepo) HoldTips(ctx context.Context, plateIDs []int64) ([]plate.TipLink, error) {
	if len(plateIDs) == 0 {
		return nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(plateIDs)), ",")
	args := make([]any, len(plateIDs))
	for i, id := range plateIDs {
		args[i] = id
	}
	rows, err := r.dbtx(ctx).QueryContext(ctx, "SELECT id, plate_id FROM chef_tips WHERE plate_id IN ("+marks+")", args...)
	if err != nil {
		return nil, fmt.Errorf("hold chef tips: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []plate.TipLink
	for rows.Next() {
		var l plate.TipLink
		if err := rows.Scan(&l.TipID, &l.PlateID); err != nil {
			return nil, fmt.Errorf("hold chef tips: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// RelinkTips points the chef tip rows back at their plates (a plate an undo
// deleted and reinserted).
func (r *PlateRepo) RelinkTips(ctx context.Context, links []plate.TipLink) error {
	for _, l := range links {
		if _, err := r.dbtx(ctx).ExecContext(ctx, "UPDATE chef_tips SET plate_id = ? WHERE id = ? AND plate_id IS NULL", l.PlateID, l.TipID); err != nil {
			return fmt.Errorf("relink chef tip: %w", err)
		}
	}
	return nil
}

func (r *PlateRepo) Get(ctx context.Context, id int64) (*plate.Plate, error) {
	q := r.queriesFor(ctx)
	row, err := q.GetPlate(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: plate %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var p plate.Plate
	if err := mapPlateToDomain(&row, &p); err != nil {
		return nil, err
	}
	rows, err := q.ListPlateComponentsByPlate(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	p.Components = make([]plate.PlateComponent, len(rows))
	for i := range rows {
		mapPlateComponentToDomain(&rows[i].PlateComponent, &p.Components[i])
		setComponentFood(&p.Components[i], rows[i].FoodName, rows[i].FoodKind, rows[i].FoodRole, rows[i].FoodImagePath, rows[i].FoodToTry, rows[i].FoodFavorite)
	}
	fb, err := q.GetPlateFeedback(ctx, p.ID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		if p.Feedback, err = mapFeedbackToPlate(&fb); err != nil {
			return nil, err
		}
	}
	return &p, nil
}

func (r *PlateRepo) Update(ctx context.Context, p *plate.Plate) error {
	row, err := r.queriesFor(ctx).UpdatePlate(ctx, sqlcgen.UpdatePlateParams{
		ID:     p.ID,
		SlotID: p.SlotID,
		Note:   toNullString(p.Note),
		Date:   p.Date.Format(dateLayout),
		Eaters: p.Eaters,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: plate %d", domain.ErrNotFound, p.ID)
		}
		if isUniqueViolation(err, "plates.date") {
			return fmt.Errorf("%w: %s slot %d", domain.ErrCellOccupied, p.DateString(), p.SlotID)
		}
		return err
	}
	return mapPlateToDomain(&row, p)
}

// Touch bumps the plate's updated_at.
func (r *PlateRepo) Touch(ctx context.Context, id int64) error {
	return r.queriesFor(ctx).TouchPlate(ctx, id)
}

// GetIDByCell returns the id of the (date, slot) cell's plate.
func (r *PlateRepo) GetIDByCell(ctx context.Context, date time.Time, slotID int64) (int64, error) {
	id, err := r.queriesFor(ctx).GetPlateIDByCell(ctx, sqlcgen.GetPlateIDByCellParams{
		Date:   date.Format(dateLayout),
		SlotID: slotID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("%w: no plate at %s slot %d", domain.ErrNotFound, date.Format(dateLayout), slotID)
		}
		return 0, err
	}
	return id, nil
}

func (r *PlateRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.queriesFor(ctx).DeletePlate(ctx, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: plate %d", domain.ErrNotFound, id)
	}
	return nil
}

// ListByDateRange returns all plates whose date falls within [from, to]
// inclusive, with components and feedback, ordered by date, slot_id, id. It
// issues three queries regardless of the number of plates.
func (r *PlateRepo) ListByDateRange(ctx context.Context, from, to time.Time) ([]plate.Plate, error) {
	q := r.queriesFor(ctx)
	fromS, toS := from.Format(dateLayout), to.Format(dateLayout)
	plateRows, err := q.ListPlatesByDateRange(ctx, sqlcgen.ListPlatesByDateRangeParams{FromDate: fromS, ToDate: toS})
	if err != nil || len(plateRows) == 0 {
		return []plate.Plate{}, err
	}
	compRows, err := q.ListPlateComponentsByDateRange(ctx, sqlcgen.ListPlateComponentsByDateRangeParams{FromDate: fromS, ToDate: toS})
	if err != nil {
		return nil, err
	}
	comps := make([]plate.PlateComponent, len(compRows))
	for i := range compRows {
		mapPlateComponentToDomain(&compRows[i].PlateComponent, &comps[i])
		setComponentFood(&comps[i], compRows[i].FoodName, compRows[i].FoodKind, compRows[i].FoodRole, compRows[i].FoodImagePath, compRows[i].FoodToTry, compRows[i].FoodFavorite)
	}
	fbRows, err := q.ListPlateFeedbackByDateRange(ctx, sqlcgen.ListPlateFeedbackByDateRangeParams{FromDate: fromS, ToDate: toS})
	if err != nil {
		return nil, err
	}
	return assemblePlates(plateRows, comps, fbRows)
}

// CountByDate counts the plates per date in [from, to] in one query.
func (r *PlateRepo) CountByDate(ctx context.Context, from, to time.Time) (map[string]int, error) {
	rows, err := r.queriesFor(ctx).CountPlatesByDate(ctx, sqlcgen.CountPlatesByDateParams{FromDate: from.Format(dateLayout), ToDate: to.Format(dateLayout)})
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.Date] = int(row.Plates)
	}
	return out, nil
}

// ListByIDs returns the plates of ids that exist, with components and
// feedback, ordered by date, slot_id, id: three queries.
func (r *PlateRepo) ListByIDs(ctx context.Context, ids []int64) ([]plate.Plate, error) {
	if len(ids) == 0 {
		return []plate.Plate{}, nil
	}
	q := r.queriesFor(ctx)
	plateRows, err := q.ListPlatesByIDs(ctx, ids)
	if err != nil || len(plateRows) == 0 {
		return []plate.Plate{}, err
	}
	compRows, err := q.ListPlateComponentsByPlateIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	comps := make([]plate.PlateComponent, len(compRows))
	for i := range compRows {
		mapPlateComponentToDomain(&compRows[i].PlateComponent, &comps[i])
		setComponentFood(&comps[i], compRows[i].FoodName, compRows[i].FoodKind, compRows[i].FoodRole, compRows[i].FoodImagePath, compRows[i].FoodToTry, compRows[i].FoodFavorite)
	}
	fbRows, err := q.ListPlateFeedbackByPlateIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return assemblePlates(plateRows, comps, fbRows)
}

// assemblePlates maps plate rows and attaches their components (in order)
// and feedback.
func assemblePlates(rows []sqlcgen.Plate, comps []plate.PlateComponent, fbRows []sqlcgen.PlateFeedback) ([]plate.Plate, error) {
	out := make([]plate.Plate, len(rows))
	index := make(map[int64]int, len(rows))
	for i := range rows {
		if err := mapPlateToDomain(&rows[i], &out[i]); err != nil {
			return nil, err
		}
		out[i].Components = []plate.PlateComponent{}
		index[out[i].ID] = i
	}
	for _, pc := range comps {
		p := &out[index[pc.PlateID]]
		p.Components = append(p.Components, pc)
	}
	for i := range fbRows {
		fb, err := mapFeedbackToPlate(&fbRows[i])
		if err != nil {
			return nil, err
		}
		out[index[fbRows[i].PlateID]].Feedback = fb
	}
	return out, nil
}

// SetState writes the state of the plates of ids.
func (r *PlateRepo) SetState(ctx context.Context, ids []int64, st plate.State) error {
	if len(ids) == 0 {
		return nil
	}
	return r.queriesFor(ctx).SetPlatesState(ctx, sqlcgen.SetPlatesStateParams{State: string(st), Ids: ids})
}

func (r *PlateRepo) CreateComponent(ctx context.Context, pc *plate.PlateComponent) error {
	row, err := r.queriesFor(ctx).CreatePlateComponent(ctx, plateComponentParams(pc))
	if err != nil {
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: invalid plate, food or session reference", domain.ErrInvalidInput)
		}
		return err
	}
	mapPlateComponentToDomain(&row, pc)
	return nil
}

func (r *PlateRepo) GetComponent(ctx context.Context, id int64) (*plate.PlateComponent, error) {
	row, err := r.queriesFor(ctx).GetPlateComponent(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: plate_component %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var pc plate.PlateComponent
	mapPlateComponentToDomain(&row, &pc)
	return &pc, nil
}

func (r *PlateRepo) UpdateComponent(ctx context.Context, pc *plate.PlateComponent) error {
	p := plateComponentParams(pc)
	row, err := r.queriesFor(ctx).UpdatePlateComponent(ctx, sqlcgen.UpdatePlateComponentParams{
		ID:            pc.ID,
		FoodID:        p.FoodID,
		Portions:      p.Portions,
		Amount:        p.Amount,
		Unit:          p.Unit,
		Grams:         p.Grams,
		GramsSource:   p.GramsSource,
		CookSessionID: p.CookSessionID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: plate_component %d", domain.ErrNotFound, pc.ID)
		}
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: invalid food or session reference", domain.ErrInvalidInput)
		}
		return err
	}
	mapPlateComponentToDomain(&row, pc)
	return nil
}

func (r *PlateRepo) DeleteComponent(ctx context.Context, id int64) error {
	res, err := r.queriesFor(ctx).DeletePlateComponent(ctx, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: plate_component %d", domain.ErrNotFound, id)
	}
	return nil
}

// RestoreFeedback writes the plate's feedback row with its original rated_at.
func (r *PlateRepo) RestoreFeedback(ctx context.Context, plateID int64, fb plate.Feedback) error {
	return r.queriesFor(ctx).RestorePlateFeedback(ctx, sqlcgen.RestorePlateFeedbackParams{
		PlateID: plateID,
		Status:  fb.Status,
		Note:    toNullString(fb.Note),
		RatedAt: fb.RatedAt.UTC().Format(timeLayout),
	})
}

func mapPlateToDomain(row *sqlcgen.Plate, p *plate.Plate) error {
	p.ID = row.ID
	p.SlotID = row.SlotID
	p.Note = fromNullString(row.Note)
	p.Eaters = row.Eaters
	p.State = plate.State(row.State)
	p.AIRunID = fromNullInt64(row.AiRunID)
	p.Reason = fromNullString(row.Reason)
	var err error
	if p.CreatedAt, err = time.Parse(timeLayout, row.CreatedAt); err != nil {
		return fmt.Errorf("plate %d created_at: %w", row.ID, err)
	}
	// updated_at defaults to '' (never touched): the zero time.
	p.UpdatedAt = time.Time{}
	if row.UpdatedAt != "" {
		if p.UpdatedAt, err = time.Parse(timeLayout, row.UpdatedAt); err != nil {
			return fmt.Errorf("plate %d updated_at: %w", row.ID, err)
		}
	}
	if p.Date, err = time.Parse(dateLayout, row.Date); err != nil {
		return fmt.Errorf("plate %d date: %w", row.ID, err)
	}
	return nil
}

func mapFeedbackToPlate(row *sqlcgen.PlateFeedback) (*plate.Feedback, error) {
	at, err := time.Parse(timeLayout, row.RatedAt)
	if err != nil {
		return nil, fmt.Errorf("plate %d feedback rated_at: %w", row.PlateID, err)
	}
	return &plate.Feedback{Status: row.Status, Note: fromNullString(row.Note), RatedAt: at}, nil
}

func mapPlateComponentToDomain(row *sqlcgen.PlateComponent, pc *plate.PlateComponent) {
	pc.ID = row.ID
	pc.PlateID = row.PlateID
	pc.FoodID = row.FoodID
	pc.SortOrder = int(row.SortOrder)
	pc.Portions = fromNullFloat(row.Portions)
	pc.Amount = fromNullFloat(row.Amount)
	pc.Unit = fromNullString(row.Unit)
	pc.Grams = fromNullFloat(row.Grams)
	pc.GramsSource = fromNullString(row.GramsSource)
	pc.CookSessionID = fromNullInt64(row.CookSessionID)
	pc.Position = plate.Position(row.Position)
}

func setComponentFood(pc *plate.PlateComponent, name, kind string, role, image sql.NullString, toTry, favorite int64) {
	pc.FoodToTry = toTry != 0
	pc.FoodFavorite = favorite != 0
	pc.FoodImagePath = fromNullString(image)
	pc.FoodName = name
	pc.FoodKind = kind
	pc.FoodRole = fromNullString(role)
}

// plateComponentParams converts a domain PlateComponent into the
// sqlc-generated insert params, mapping pointer fields onto the right
// sql.Null* wrappers. Used by Create, CreateComponent and UpdateComponent so
// the null-handling is in one place.
func plateComponentParams(pc *plate.PlateComponent) sqlcgen.CreatePlateComponentParams {
	position := pc.Position
	if position == "" {
		position = plate.PositionSide
	}
	return sqlcgen.CreatePlateComponentParams{
		PlateID:       pc.PlateID,
		FoodID:        pc.FoodID,
		Portions:      toNullFloat(pc.Portions),
		Amount:        toNullFloat(pc.Amount),
		Unit:          toNullString(pc.Unit),
		Grams:         toNullFloat(pc.Grams),
		GramsSource:   toNullString(pc.GramsSource),
		CookSessionID: toNullInt64(pc.CookSessionID),
		SortOrder:     int64(pc.SortOrder),
		Position:      string(position),
	}
}
