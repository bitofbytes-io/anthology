package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

// Import creates an item for every valid row, looking up metadata for titleless
// books and using the first catalog result. It is the original single-request
// import; the reviewed flow uses Preview and Commit instead.
func (i *CSVImporter) Import(ctx context.Context, reader io.Reader, ownerID uuid.UUID) (Summary, error) {
	if i.items == nil {
		return Summary{}, fmt.Errorf("%w: item store is not configured", ErrInvalidCSV)
	}

	rows, err := readRows(reader)
	if err != nil {
		return Summary{}, err
	}

	summary := Summary{TotalRows: len(rows)}

	// Even on a shortened request deadline, leave time to store complete
	// rows after the catalog budget expires.
	budget := i.lookupBudget
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)/2)
	}
	lookupCtx, cancelLookups := context.WithTimeout(ctx, budget)
	defer cancelLookups()
	allowance := &lookupAllowance{ctx: lookupCtx, remaining: i.maxLookups}

	// Complete catalog requests before pinning a database connection.
	type preparedRow struct {
		input items.CreateItemInput
		meta  rowMeta
		err   error
	}
	prepared := make([]preparedRow, len(rows))
	for idx, row := range rows {
		if ctx.Err() != nil {
			break
		}
		p := &prepared[idx]
		p.input, p.meta, p.err = i.buildInput(allowance, row.values, ownerID)
		if p.err == nil {
			p.input, p.err = items.NormalizeCreateInput(p.input)
		}
	}
	create := i.items.Create
	var existing []items.Item
	if store, ok := i.items.(batchStore); ok {
		var batch *items.ImportBatch
		batch, err = store.BeginImportBatch(ctx, ownerID)
		if err == nil {
			defer batch.Close()
			create = batch.Create
			existing, err = batch.Existing(ctx)
		}
	} else {
		existing, err = i.items.List(ctx, items.ListOptions{OwnerID: ownerID, DuplicateFieldsOnly: true})
	}
	if err != nil && ctx.Err() == nil {
		return Summary{}, err
	}

	tracker := newDuplicateTracker(existing)
	remainingMessage := errImportInterrupted.Error()
	for idx, row := range rows {
		if summary.Interrupted || ctx.Err() != nil {
			// Never retry a write with an uncertain outcome in the same batch.
			summary.Interrupted = true
			for _, rest := range rows[idx:] {
				summary.addFailed(FailedRecord{
					Row:        rest.number,
					Title:      strings.TrimSpace(rest.values["title"]),
					Identifier: catalog.FirstNonEmpty(rest.values["isbn13"], rest.values["isbn10"]),
					Error:      remainingMessage,
				})
			}
			break
		}

		input, meta, rowErr := prepared[idx].input, prepared[idx].meta, prepared[idx].err
		if rowErr != nil {
			summary.addFailed(FailedRecord{
				Row:        row.number,
				Title:      meta.title,
				Identifier: meta.identifier,
				Error:      rowErr.Error(),
			})
			continue
		}

		if reason, ok := tracker.Check(input); ok {
			if len(summary.SkippedDuplicates) < MaxFailedRecords {
				summary.SkippedDuplicates = append(summary.SkippedDuplicates, SkippedRecord{
					Row:        row.number,
					Title:      input.Title,
					Identifier: firstIdentifier(input),
					Reason:     reason,
				})
			} else {
				summary.TruncatedRecords = true
			}
			continue
		}

		if _, err := create(ctx, input); err != nil {
			message := err.Error()
			switch {
			case errors.Is(err, items.ErrSaveOutcomeUnknown):
				summary.Interrupted = true
				message = msgCommitInterrupted
				remainingMessage = msgCommitAfterUnknown
			case ctx.Err() != nil:
				summary.Interrupted = true
				message = errImportInterrupted.Error()
			}
			summary.addFailed(FailedRecord{
				Row:        row.number,
				Title:      input.Title,
				Identifier: firstIdentifier(input),
				Error:      message,
			})
			continue
		}

		tracker.Add(input)
		summary.Imported++
	}

	return summary, nil
}

func firstIdentifier(input items.CreateItemInput) string {
	if input.ISBN13 != "" {
		return input.ISBN13
	}
	if input.ISBN10 != "" {
		return input.ISBN10
	}
	return ""
}
