package shelves

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func (r *postgresRepository) AssignItemToSlot(ctx context.Context, shelfID uuid.UUID, ownerID uuid.UUID, slotID uuid.UUID, itemID uuid.UUID, mode PlacementMode) (ItemPlacement, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return ItemPlacement{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := checkSlot(ctx, tx, shelfID, ownerID, slotID); err != nil {
		return ItemPlacement{}, err
	}

	// Lock the item even when it has no placement. The following DELETE then
	// sees any placement committed by a concurrent assignment while we waited.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM items WHERE id=$1 FOR NO KEY UPDATE`, itemID); err != nil {
		return ItemPlacement{}, err
	}
	if mode == PlaceIfUnassigned {
		var placedElsewhere bool
		if err := tx.GetContext(ctx, &placedElsewhere, `SELECT EXISTS(
			SELECT 1 FROM item_shelf_locations WHERE item_id=$1 AND shelf_slot_id<>$2
		)`, itemID, slotID); err != nil {
			return ItemPlacement{}, err
		}
		if placedElsewhere {
			return ItemPlacement{}, ErrPlacementChanged
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_shelf_locations WHERE item_id=$1`, itemID); err != nil {
		return ItemPlacement{}, err
	}

	placement := ItemPlacement{
		ID:          uuid.New(),
		ItemID:      itemID,
		ShelfID:     shelfID,
		ShelfSlotID: &slotID,
		CreatedAt:   time.Now().UTC(),
	}

	if _, err := tx.NamedExecContext(ctx, `
        INSERT INTO item_shelf_locations (id, item_id, shelf_id, shelf_slot_id, created_at)
        VALUES (:id, :item_id, :shelf_id, :shelf_slot_id, :created_at)
    `, placement); err != nil {
		return ItemPlacement{}, err
	}

	if err := tx.Commit(); err != nil {
		return ItemPlacement{}, err
	}

	return placement, nil
}

func (r *postgresRepository) RemoveItemFromSlot(ctx context.Context, shelfID uuid.UUID, ownerID uuid.UUID, slotID uuid.UUID, itemID uuid.UUID) error {
	// First verify shelf belongs to owner
	var shelfExists bool
	if err := r.db.GetContext(ctx, &shelfExists, `SELECT EXISTS(SELECT 1 FROM shelves WHERE id=$1 AND owner_id=$2)`, shelfID, ownerID); err != nil {
		return err
	}
	if !shelfExists {
		return ErrNotFound
	}

	result, err := r.db.ExecContext(ctx, `
        UPDATE item_shelf_locations
        SET shelf_slot_id = NULL
        WHERE shelf_id=$1 AND item_id=$2 AND shelf_slot_id=$3
    `, shelfID, itemID, slotID)
	if err != nil {
		return err
	}
	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return ErrSlotNotFound
	}
	return nil
}

func (r *postgresRepository) CheckSlot(ctx context.Context, shelfID, ownerID, slotID uuid.UUID) error {
	return checkSlot(ctx, r.db, shelfID, ownerID, slotID)
}

func checkSlot(ctx context.Context, db sqlx.QueryerContext, shelfID, ownerID, slotID uuid.UUID) error {
	var exists bool
	err := sqlx.GetContext(ctx, db, &exists, `SELECT EXISTS(SELECT 1 FROM shelf_slots WHERE id=$3 AND shelf_id=$1)
 FROM shelves WHERE id=$1 AND owner_id=$2`, shelfID, ownerID, slotID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !exists {
		return ErrSlotNotFound
	}
	return nil
}

// fetchPlacements is only called after GetShelf verifies the owner.
func (r *postgresRepository) fetchPlacements(ctx context.Context, shelfID uuid.UUID) ([]ItemPlacement, error) {
	var placements []ItemPlacement
	if err := r.db.SelectContext(ctx, &placements, `SELECT * FROM item_shelf_locations WHERE shelf_id=$1`, shelfID); err != nil {
		return nil, err
	}
	return placements, nil
}
