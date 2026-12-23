package items

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// PostgresRepository persists items to a Postgres database.
type PostgresRepository struct {
	db *sqlx.DB
}

// NewPostgresRepository constructs a repository backed by sqlx.
func NewPostgresRepository(db *sqlx.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

const (
	baseSelect   = selectItem + "i.cover_image," + selectDetails
	exportSelect = selectItem + "CASE WHEN i.cover_image LIKE 'data:%' THEN '' ELSE i.cover_image END AS cover_image," + selectDetails
)

const selectItem = `
SELECT
    i.id,
    i.owner_id,
    i.title,
    i.creator,
    i.item_type,
    i.release_year,
    i.page_count,
    i.current_page,
    i.isbn_13,
    i.isbn_10,
    i.description,
    `

const selectDetails = `
    i.format,
    i.genre,
    i.rating,
    i.retail_price_usd,
    i.google_volume_id,
    i.platform,
    i.age_group,
    i.player_count,
    i.reading_status,
    i.read_at,
    i.notes,
    i.series_name,
    i.volume_number,
    i.total_volumes,
    i.created_at,
    i.updated_at,
    placement.shelf_id AS placement_shelf_id,
    placement.shelf_slot_id AS placement_shelf_slot_id,
    placement.shelf_name AS placement_shelf_name,
    placement.row_index AS placement_row_index,
    placement.col_index AS placement_col_index
FROM items i
LEFT JOIN LATERAL (
    SELECT
        isl.shelf_id,
        isl.shelf_slot_id,
        ss.row_index,
        ss.col_index,
        s.name AS shelf_name
    FROM item_shelf_locations isl
    JOIN shelves s ON s.id = isl.shelf_id
    JOIN shelf_slots ss ON ss.id = isl.shelf_slot_id
    WHERE isl.item_id = i.id AND isl.shelf_slot_id IS NOT NULL
    ORDER BY isl.created_at DESC
    LIMIT 1
) AS placement ON true
`

type itemRow struct {
	Item
	PlacementShelfID     *uuid.UUID `db:"placement_shelf_id"`
	PlacementShelfSlotID *uuid.UUID `db:"placement_shelf_slot_id"`
	PlacementShelfName   *string    `db:"placement_shelf_name"`
	PlacementRowIndex    *int       `db:"placement_row_index"`
	PlacementColIndex    *int       `db:"placement_col_index"`
}

func (row itemRow) toItem() Item {
	item := row.Item
	if row.PlacementShelfID != nil &&
		row.PlacementShelfSlotID != nil &&
		row.PlacementShelfName != nil &&
		row.PlacementRowIndex != nil &&
		row.PlacementColIndex != nil {
		item.ShelfPlacement = &ShelfPlacement{
			ShelfID:   *row.PlacementShelfID,
			ShelfName: *row.PlacementShelfName,
			SlotID:    *row.PlacementShelfSlotID,
			RowIndex:  *row.PlacementRowIndex,
			ColIndex:  *row.PlacementColIndex,
		}
	}
	return item
}

type itemRows []itemRow

func (rows itemRows) all(yield func(Item) bool) {
	for _, row := range rows {
		if !yield(row.toItem()) {
			return
		}
	}
}

func (rows itemRows) toItems() []Item {
	return slices.AppendSeq(make([]Item, 0, len(rows)), rows.all)
}

// Create inserts a new row and returns the stored representation. It takes
// the owner's insert lock for its transaction, so it waits while an insert
// session (see BeginExclusiveInserts) holds the lock in any process; it does
// not keep a pooled connection while waiting. The stored row comes back from
// the INSERT itself; an error wraps ErrSaveOutcomeUnknown when the row may
// have been stored anyway.
func (r *PostgresRepository) Create(ctx context.Context, item Item) (Item, error) {
	query, args, err := r.db.BindNamed(insertItemSQL, item)
	if err != nil {
		return Item{}, fmt.Errorf("bind item insert: %w", err)
	}
	return waitForOwnerLock(ctx, func() (Item, bool, error) {
		return r.tryCreate(ctx, item.OwnerID, query, args)
	})
}

// Get retrieves a row by primary key and owner.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID, ownerID uuid.UUID) (Item, error) {
	var row itemRow
	if err := r.db.GetContext(ctx, &row, baseSelect+" WHERE i.id = $1 AND i.owner_id = $2", id, ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrNotFound
		}
		return Item{}, fmt.Errorf("get item: %w", err)
	}
	return row.toItem(), nil
}

func itemFilterClauses(ownerID uuid.UUID, itemType *ItemType, status *BookStatus) ([]string, []any) {
	clauses := []string{"i.owner_id = $1"}
	args := []any{ownerID}
	if itemType != nil {
		clauses = append(clauses, "i.item_type = $2")
		args = append(args, *itemType)
	}
	if status != nil {
		match := fmt.Sprintf("i.reading_status = $%d", len(args)+1)
		// Across all types, non-books only match the "none" filter.
		if itemType == nil {
			if *status == BookStatusNone {
				match = "(i.item_type != 'book' OR " + match + ")"
			} else {
				clauses = append(clauses, "i.item_type = 'book'")
			}
		}
		clauses = append(clauses, match)
		args = append(args, *status)
	}
	return clauses, args
}

const newestFirst = ` ORDER BY i.created_at DESC, i.title COLLATE "C", i.id`
const duplicateSelect = `SELECT i.id,i.title,i.creator,i.item_type,i.release_year,i.isbn_13,i.isbn_10 FROM items i`

// List returns items ordered by creation timestamp descending, filtered by the provided options.
func (r *PostgresRepository) List(ctx context.Context, opts ListOptions) ([]Item, error) {
	clauses, args := itemFilterClauses(opts.OwnerID, opts.ItemType, opts.ReadingStatus)
	if opts.Initial != nil {
		initial := strings.ToUpper(strings.TrimSpace(*opts.Initial))
		if initial == "#" {
			clauses = append(clauses, "NOT ("+titleInitialSQL("i.title")+" BETWEEN 'A' AND 'Z')")
		} else {
			clauses = append(clauses, fmt.Sprintf("%s = $%d", titleInitialSQL("i.title"), len(args)+1))
			args = append(args, initial)
		}
	}

	if opts.Query != nil {
		search := strings.TrimSpace(*opts.Query)
		if search != "" {
			clauses = append(clauses, fmt.Sprintf("strpos(lower(i.title), lower($%d)) > 0", len(args)+1))
			args = append(args, search)
		}
	}

	if opts.ShelfStatus != nil {
		switch *opts.ShelfStatus {
		case ShelfStatusOn:
			clauses = append(clauses, "placement.shelf_id IS NOT NULL")
		case ShelfStatusOff:
			clauses = append(clauses, "placement.shelf_id IS NULL")
		}
	}

	projection := baseSelect
	// Export still needs the placement join for shelf filters.
	if opts.ForExport {
		projection = exportSelect
	}
	if opts.DuplicateFieldsOnly && opts.ShelfStatus == nil {
		projection = duplicateSelect
	}
	query := projection + " WHERE " + strings.Join(clauses, " AND ") + newestFirst

	if opts.Limit != nil && *opts.Limit >= 0 {
		query = fmt.Sprintf("%s LIMIT %d", query, *opts.Limit)
	}

	var rows itemRows
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	return rows.toItems(), nil
}

// ListByIDs returns the owner's items with the given IDs.
func (r *PostgresRepository) ListByIDs(ctx context.Context, ids []uuid.UUID, ownerID uuid.UUID) ([]Item, error) {
	if len(ids) == 0 {
		return []Item{}, nil
	}

	var rows itemRows
	query := baseSelect + " WHERE i.id = ANY($1) AND i.owner_id = $2 " + newestFirst
	if err := r.db.SelectContext(ctx, &rows, query, pq.Array(ids), ownerID); err != nil {
		return nil, fmt.Errorf("list items by id: %w", err)
	}

	return rows.toItems(), nil
}

// FindByISBN returns the owner's most recently created book matching isbn, in
// either its ISBN-10 or ISBN-13 form, against either ISBN column (see
// isbnLookupKeys and catalog.ISBNMatchKey).
//
// The per-row regexp_replace is not index-backed, but the owner_id predicate
// uses idx_items_owner_id, so the scan is bounded by one personal library.
func (r *PostgresRepository) FindByISBN(ctx context.Context, isbn string, ownerID uuid.UUID) (Item, error) {
	return findByISBN(ctx, r.db, isbn, ownerID)
}

func findByISBN(ctx context.Context, db sqlx.QueryerContext, isbn string, ownerID uuid.UUID) (Item, error) {
	keys := isbnLookupKeys(isbn)
	if len(keys) == 0 {
		return Item{}, ErrNotFound
	}

	query := baseSelect + ` WHERE i.owner_id = $1
  AND i.item_type = 'book'
  AND (upper(regexp_replace(i.isbn_13, '[^0-9Xx]', '', 'g')) = ANY($2) OR upper(regexp_replace(i.isbn_10, '[^0-9Xx]', '', 'g')) = ANY($2))
` + newestFirst + " LIMIT 1"

	var row itemRow
	if err := sqlx.GetContext(ctx, db, &row, query, ownerID, pq.Array(keys)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrNotFound
		}
		return Item{}, fmt.Errorf("find item by isbn: %w", err)
	}
	return row.toItem(), nil
}

// Update modifies an existing row. It locks the row while apply runs, so a
// concurrent update waits and then applies its changes to this one's result.
func (r *PostgresRepository) Update(ctx context.Context, id uuid.UUID, ownerID uuid.UUID, apply func(*Item) error) (Item, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return Item{}, fmt.Errorf("begin item update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// This edit can move a book into a series. Match the owner lock taken
	// by an insert's foreign key check, before locking the item itself.
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR KEY SHARE`, ownerID); err != nil {
		return Item{}, fmt.Errorf("lock item owner: %w", err)
	}
	var row itemRow
	if err := tx.GetContext(ctx, &row, baseSelect+" WHERE i.id = $1 AND i.owner_id = $2 FOR UPDATE OF i", id, ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrNotFound
		}
		return Item{}, fmt.Errorf("lock item: %w", err)
	}
	item := row.toItem()
	if err := apply(&item); err != nil {
		return Item{}, err
	}

	query := `UPDATE items
SET title = :title,
    creator = :creator,
    item_type = :item_type,
    release_year = :release_year,
    page_count = :page_count,
    current_page = :current_page,
    isbn_13 = :isbn_13,
    isbn_10 = :isbn_10,
    description = :description,
    cover_image = :cover_image,
    format = :format,
    genre = :genre,
    rating = :rating,
    retail_price_usd = :retail_price_usd,
    google_volume_id = :google_volume_id,
    platform = :platform,
    age_group = :age_group,
    player_count = :player_count,
    reading_status = :reading_status,
    read_at = :read_at,
    notes = :notes,
    series_name = :series_name,
    volume_number = :volume_number,
    total_volumes = :total_volumes,
    updated_at = :updated_at
WHERE id = :id AND owner_id = :owner_id`

	if _, err := tx.NamedExecContext(ctx, query, item); err != nil {
		return Item{}, fmt.Errorf("update item: %w", err)
	}
	if err := tx.GetContext(ctx, &row, baseSelect+" WHERE i.id = $1 AND i.owner_id = $2", id, ownerID); err != nil {
		return Item{}, fmt.Errorf("read updated item: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Item{}, fmt.Errorf("commit item update: %w", err)
	}

	return row.toItem(), nil
}

// Delete removes an item.
func (r *PostgresRepository) Delete(ctx context.Context, id uuid.UUID, ownerID uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM items WHERE id = $1 AND owner_id = $2", id, ownerID)
	if err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete item rows: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// titleInitialSQL returns the upper-cased first character of column under the
// "C" collation. The letter filter and the histogram both compare it with
// BETWEEN 'A' AND 'Z', and under a linguistic collation such as en_US 'É' sorts
// inside that range: accented titles got their own histogram bucket but
// matched no rail letter. With "C" only ASCII A-Z count as letters and
// everything else falls under "#".
func titleInitialSQL(column string) string {
	return `upper(substr(trim(` + column + `), 1, 1)) COLLATE "C"`
}

// Histogram returns a count of items grouped by first letter of title.
func (r *PostgresRepository) Histogram(ctx context.Context, opts HistogramOptions) (LetterHistogram, error) {
	query := `
SELECT
    CASE
        WHEN ` + titleInitialSQL("i.title") + ` BETWEEN 'A' AND 'Z'
        THEN ` + titleInitialSQL("i.title") + `
        ELSE '#'
    END AS letter,
    COUNT(*) AS count
FROM items i`

	clauses, args := itemFilterClauses(opts.OwnerID, opts.ItemType, opts.ReadingStatus)
	query += " WHERE " + strings.Join(clauses, " AND ") + " GROUP BY letter"

	type letterCount struct {
		Letter string `db:"letter"`
		Count  int    `db:"count"`
	}

	rows := []letterCount{}
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("histogram: %w", err)
	}

	histogram := make(LetterHistogram)
	for _, row := range rows {
		histogram[row.Letter] = row.Count
	}

	return histogram, nil
}

// FindDuplicates searches for items matching the given title or identifiers.
// Title matching is case-insensitive. Identifier matching normalizes by stripping non-digits.
// Returns up to 5 matches.
func (r *PostgresRepository) FindDuplicates(ctx context.Context, input DuplicateCheckInput, ownerID uuid.UUID) ([]DuplicateMatch, error) {
	normalizedTitle := NormalizeTitle(input.Title)
	normalizedISBN13 := NormalizeIdentifier(input.ISBN13)
	normalizedISBN10 := NormalizeIdentifier(input.ISBN10)

	// Build OR conditions for matching
	clauses := []string{}
	args := []any{}

	if normalizedTitle != "" {
		clauses = append(clauses, fmt.Sprintf("lower(trim(i.title)) = $%d", len(args)+1))
		args = append(args, normalizedTitle)
	}

	if normalizedISBN13 != "" {
		clauses = append(clauses, fmt.Sprintf("regexp_replace(i.isbn_13, '[^0-9]', '', 'g') = $%d", len(args)+1))
		args = append(args, normalizedISBN13)
	}

	if normalizedISBN10 != "" {
		clauses = append(clauses, fmt.Sprintf("regexp_replace(i.isbn_10, '[^0-9]', '', 'g') = $%d", len(args)+1))
		args = append(args, normalizedISBN10)
	}

	if len(clauses) == 0 {
		return []DuplicateMatch{}, nil
	}

	// Add owner_id filter
	ownerClause := fmt.Sprintf("i.owner_id = $%d", len(args)+1)
	args = append(args, ownerID)

	query := baseSelect + " WHERE " + ownerClause + " AND (" + strings.Join(clauses, " OR ") + ") ORDER BY i.updated_at DESC, i.id LIMIT 5"

	var rows itemRows
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("find duplicates: %w", err)
	}

	matches := make([]DuplicateMatch, 0, len(rows))
	for item := range rows.all {
		matches = append(matches, itemToDuplicateMatch(item))
	}

	return matches, nil
}

// itemToDuplicateMatch converts an Item to a DuplicateMatch.
func itemToDuplicateMatch(item Item) DuplicateMatch {
	match := DuplicateMatch{
		ID:        item.ID,
		Title:     item.Title,
		CoverURL:  item.CoverImage,
		UpdatedAt: item.UpdatedAt,
	}

	// Set primary identifier (prefer ISBN13, then ISBN10)
	if item.ISBN13 != "" {
		match.PrimaryIdentifier = item.ISBN13
		match.IdentifierType = "ISBN-13"
	} else if item.ISBN10 != "" {
		match.PrimaryIdentifier = item.ISBN10
		match.IdentifierType = "ISBN-10"
	}

	// Set location from shelf placement if available
	if item.ShelfPlacement != nil {
		match.Location = item.ShelfPlacement.ShelfName
	}

	return match
}

// ListSeries returns all unique series with their items grouped.
func (r *PostgresRepository) ListSeries(ctx context.Context, ownerID uuid.UUID, includeItems bool) ([]SeriesSummary, error) {
	projection := baseSelect
	if !includeItems {
		projection = "SELECT i.item_type, i.series_name, i.volume_number, i.total_volumes FROM items i"
	}
	query := projection + ` WHERE i.owner_id = $1 AND i.series_name != '' AND i.item_type = 'book' ORDER BY i.series_name, i.volume_number NULLS LAST, i.title`

	var rows itemRows
	if err := r.db.SelectContext(ctx, &rows, query, ownerID); err != nil {
		return nil, fmt.Errorf("list series: %w", err)
	}

	return groupSeries(rows.all), nil
}

// GetSeriesByName returns detailed info about a single series.
func (r *PostgresRepository) GetSeriesByName(ctx context.Context, name string, ownerID uuid.UUID) (SeriesSummary, error) {
	return getSeries(ctx, r.db, name, ownerID)
}

func getSeries(ctx context.Context, db sqlx.QueryerContext, name string, ownerID uuid.UUID) (SeriesSummary, error) {
	query := baseSelect + ` WHERE i.owner_id = $1 AND i.series_name = $2 AND i.item_type = 'book' ORDER BY i.volume_number NULLS LAST, i.title`

	var rows itemRows
	if err := sqlx.SelectContext(ctx, db, &rows, query, ownerID, name); err != nil {
		return SeriesSummary{}, fmt.Errorf("get series: %w", err)
	}

	if len(rows) == 0 {
		return SeriesSummary{}, ErrNotFound
	}

	return summarizeSeries(name, rows.toItems()), nil
}

// UpdateSeries takes FOR UPDATE to conflict with the KEY SHARE acquired by
// inserts (items_owner_id_fkey) and individual item edits. Count members in a
// separate statement so it sees any changes committed while waiting.
func (r *PostgresRepository) UpdateSeries(ctx context.Context, oldName string, changes SeriesUpdate, ownerID uuid.UUID) (SeriesSummary, error) {
	newName := changes.NewName
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return SeriesSummary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, ownerID); err != nil {
		return SeriesSummary{}, err
	}
	var count int
	var collision bool
	if err := tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM items WHERE owner_id=$1 AND item_type='book' AND series_name=$2),
 EXISTS(SELECT 1 FROM items WHERE owner_id=$1 AND item_type='book' AND series_name<>$2 AND lower(series_name)=lower($3))`, ownerID, oldName, newName).Scan(&count, &collision); err != nil {
		return SeriesSummary{}, err
	}
	if count == 0 {
		return SeriesSummary{}, ErrNotFound
	}
	if oldName != newName && collision {
		return SeriesSummary{}, validationErr("a series with this name already exists")
	}
	var result sql.Result
	const stale = "the series changed since you opened it. Reload the page and try again"
	if v := changes.Volumes; v != nil {
		if count != len(v.Books) {
			return SeriesSummary{}, validationErr(stale)
		}
		books, e := json.Marshal(v.Books)
		if e != nil {
			return SeriesSummary{}, e
		}
		// Roll back the entire edit if any ID, membership or timestamp is stale.
		result, err = tx.ExecContext(ctx, `UPDATE items i SET
 series_name=$3,total_volumes=CASE WHEN $6 THEN i.total_volumes ELSE $4 END,volume_number=b."volumeNumber",updated_at=NOW()
 FROM jsonb_to_recordset($5::jsonb) AS b(id uuid, "volumeNumber" integer, "updatedAt" timestamptz)
 WHERE i.owner_id=$1 AND i.item_type='book' AND i.series_name=$2
 AND i.id=b.id AND i.updated_at=b."updatedAt"
 AND ($6 IS FALSE OR i.total_volumes IS NULL OR b."volumeNumber" IS NULL OR b."volumeNumber" <= i.total_volumes)`, ownerID, oldName, newName, v.TotalVolumes, string(books), v.PreserveTotals)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE items SET series_name=$3,updated_at=NOW() WHERE owner_id=$1 AND item_type='book' AND series_name=$2`, ownerID, oldName, newName)
	}
	if err != nil {
		return SeriesSummary{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return SeriesSummary{}, err
	}
	if n != int64(count) {
		return SeriesSummary{}, validationErr(stale)
	}
	summary, err := getSeries(ctx, tx, newName, ownerID)
	if err != nil {
		return SeriesSummary{}, err
	}
	// Older API instances may still change membership during a rolling update.
	// Reject any newly visible members under either name before committing.
	if summary.OwnedCount != count {
		return SeriesSummary{}, validationErr(stale)
	}
	if oldName != newName {
		var leftBehind bool
		if err := tx.GetContext(ctx, &leftBehind, `SELECT EXISTS(SELECT 1 FROM items WHERE owner_id=$1 AND item_type='book' AND series_name=$2)`, ownerID, oldName); err != nil {
			return SeriesSummary{}, err
		}
		if leftBehind {
			return SeriesSummary{}, validationErr(stale)
		}
	}
	if err := tx.Commit(); err != nil {
		return SeriesSummary{}, err
	}
	return summary, nil
}

// ClearSeriesName clears series_name, volume_number, and total_volumes on all items matching seriesName for the given owner.
func (r *PostgresRepository) ClearSeriesName(ctx context.Context, seriesName string, ownerID uuid.UUID) (int64, error) {
	query := `UPDATE items SET series_name = '', volume_number = NULL, total_volumes = NULL, updated_at = NOW() WHERE series_name = $1 AND owner_id = $2 AND item_type = 'book'`
	res, err := r.db.ExecContext(ctx, query, seriesName, ownerID)
	if err != nil {
		return 0, fmt.Errorf("clear series name: %w", err)
	}
	return res.RowsAffected()
}
