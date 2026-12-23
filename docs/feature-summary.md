# Anthology feature summary (code-derived)

This document summarizes application features based on the current API and UI code.

## Catalog items
- Track four item types: books, games, movies, and music.
- Capture core metadata: title, creator, release year, description, ISBN-13/ISBN-10, cover image, notes.
- Book-specific fields include page count, current page, format, genre, rating, retail price, Google volume id, reading status, read date, and series metadata (name, volume number, total volumes).
- Game-specific fields include platform, age group, and player count.
- Items can optionally include shelf placement metadata for shelf-aware views.

## Browse and filter
- Library opens with recent covers. Search across titles, creators and ISBNs, switch to List, or browse A–Z. Both orders use pages, and a letter jumps to the page where that group starts.
- The reading tabs switch the final list column between publication year, progress, length and personal rating. Filter also exposes media type, unmarked books, shelf status and the series view.
- Open a book to update its reading progress, rating or notes, follow its shelf location, or edit the full entry.
- The account menu at the top right contains import, export, logout, spacing and appearance. The default follows the device’s light or dark setting.

## Series handling
- Series view groups book items by series with owned counts, missing volume detection, and completion status.
- The series detail page lists volumes in order and highlights missing entries. Edit series lets you update the name, total volume count, and individual volume numbers together.
- When the total is unset and numbering starts at 1 with no gaps, the series shows the highest consecutive volume. A complete series requires a saved total.
- Add Item supports series-prefill flows to quickly add missing volumes.

## Add and edit items
- Manual entry form for all supported fields.
- Edit existing items and update any editable fields.
- Cover images accept URLs or data URI images (JPEG, PNG, GIF, WebP, SVG) with size limits.

## Metadata lookup and enrichment
- Metadata search endpoint for catalog lookup using Google Books.
- Add Item workflow can search by ISBN or keyword and then quick-add or copy into the manual form.
- Re-sync endpoint to refresh an existing item from Google Books metadata.

## Duplicate detection
- Duplicate check endpoint that matches by title, ISBN-10, or ISBN-13.
- Add Item UI prompts with a duplicate dialog before creating an item.

## Import and export
- Scan opens the barcode reader. From the account menu, choose Import books to combine barcode scans, pasted ISBNs, catalog searches and CSV files in a single review list of up to 1,000 rows.
- The authenticated draft preview checks candidate metadata against the signed-in library without saving. Review duplicate warnings, resolve ambiguous ISBNs and confirm the selection before importing. A scan inside a shelf slot still acts directly on that slot.
- Export respects type, reading and shelf filters across pages. Text search and the most recent import selection only affect the view.
- Imports accept up to 1,000 data rows and 5 MiB per file. The importer skips duplicates and can look up missing book titles through Google Books.
- The UI offers a template, a preview, a choice of catalog editions and a result for each row. Direct uploads look up missing titles before writing. Canceling during that step leaves the whole file unsaved. After any interruption, preview the file again to see which rows were saved.
- An export includes all matching catalog rows. It omits inline cover images and shelf placements. CSV imports preserve older series names longer than the 200-character limit for new entries and renames, even when timestamps are blank.
- For large exports, use a CSV-aware tool to split the file between records. Repeat the header and keep quoted multiline fields intact. If a single record plus its header exceeds 5 MiB, splitting cannot make it fit. Keep the original as a backup and shorten the oversized field in a copy before importing.

## Shelf management
- Create shelves with a name, description, and photo (stored as a data URL in the UI flow).
- Shelf layouts modeled as rows, columns, and slots with normalized coordinates for visual placement on photos.
- Edit shelf layouts, save updates, and surface displaced items after layout changes.
- Assign items to slots, remove items, and track unplaced items.
- Scan ISBNs to create or move items into shelf slots, with status feedback (created, moved, present). If another request adds the book during lookup, the scan reports it as present in the requested slot or asks you to scan again. This keeps moves, removals and layout changes intact.

## Authentication and sessions
- Google OAuth is required in all environments; OAuth sets an HttpOnly session cookie for API access.
- Session endpoints support status, current user, and logout.
- Domain allowlist entries require Google's `hd` claim; the allowlist is rechecked on every request, and expired sessions are purged daily.

## API utilities
- Health check endpoint for service status.
- Postgres-backed repositories, with migrations defining shelves and reading status defaults.
