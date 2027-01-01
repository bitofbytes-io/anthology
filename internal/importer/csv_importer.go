package importer

import (
	"context"
	"errors"
	"time"

	"anthology/internal/catalog"
	"anthology/internal/items"
)

type ItemStore interface {
	List(ctx context.Context, opts items.ListOptions) ([]items.Item, error)
}

type CatalogLookup interface {
	Lookup(ctx context.Context, query string, category catalog.Category) ([]catalog.Metadata, error)
}

var ErrInvalidCSV = errors.New("invalid csv upload")

var errMetadataLookupFailed = errors.New("metadata lookup failed; add a title to this row or try again later")

var errLookupBudgetExhausted = errors.New("metadata lookup skipped: this import ran out of time for ISBN lookups; add a title to this row or import it in a smaller file")

// MaxImportRows limits the number of data rows processed per CSV import to
// prevent excessive memory usage and long-running requests.
const MaxImportRows = 1000

// MaxLookupsPerImport caps the number of catalog lookups (rows that need
// metadata because they have an ISBN but no title) performed per import.
// Rows beyond the cap are marked needs_match.
const MaxLookupsPerImport = 100

// LookupBudget bounds the total time an import may spend on catalog lookups so
// the request completes within the HTTP server's request timeout. Rows that
// still need a lookup once the budget is spent are marked needs_match.
const LookupBudget = 30 * time.Second

type CSVImporter struct {
	items        ItemStore
	catalog      CatalogLookup
	maxLookups   int
	lookupBudget time.Duration
}

func NewCSVImporter(items ItemStore, catalog CatalogLookup) *CSVImporter {
	return &CSVImporter{
		items:        items,
		catalog:      catalog,
		maxLookups:   MaxLookupsPerImport,
		lookupBudget: LookupBudget,
	}
}
