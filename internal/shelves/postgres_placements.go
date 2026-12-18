package shelves

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func (r *postgresRepository) AssignItemToSlot(ctx context.Context, shelfID uuid.UUID, ownerID uuid.UUID, slotID uuid.UUID, itemID uuid.UUID, mode PlacementMode) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := checkSlot(ctx, tx, shelfID, ownerID, slotID); err != nil {
		return false, err
	}

	// Lock the item even when it has no placement. The following query then
	// sees any placement committed by a concurrent assignment while we waited.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM items WHERE id=$1 FOR NO KEY UPDATE`, itemID); err != nil {
		return false, err
	}
	current := new(ItemPlacement)
	err = tx.GetContext(ctx, current, `SELECT shelf_slot_id FROM item_shelf_locations WHERE item_id=$1`, itemID)
	if errors.Is(err, sql.ErrNoRows) {
		current = nil
	} else if err != nil {
		return false, err
	}
	if assign, err := mode.shouldAssign(current, slotID); !assign {
		return false, err
	}
	if current != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM item_shelf_locations WHERE item_id=$1`, itemID); err != nil {
			return false, err
		}
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO item_shelf_locations (id, item_id, shelf_id, shelf_slot_id)
		VALUES ($1, $2, $3, $4)`, uuid.New(), itemID, shelfID, slotID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}

	return true, nil
}

func (r *postgresRepository) RemoveItemFromSlot(ctx context.Context, shelfID, ownerID, slotID, itemID uuid.UUID, expected *uuid.UUID) error {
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
        WHERE shelf_id=$1 AND item_id=$2 AND shelf_slot_id=$3 AND ($4::uuid IS NULL OR id=$4)
    `, shelfID, itemID, slotID, expected)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		if expected != nil {
			return ErrPlacementChanged
		}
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
