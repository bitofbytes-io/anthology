# Anthology UI deep dive

Snapshot of the Angular 22 Material frontend as of this commit. Covers runtime config, routing, auth, data flows, and component/service responsibilities.

## Stack + conventions

* Angular 22, standalone components, Signals (`signal`, `computed`) for local state.
* Angular Material 3 theme (`web/src/styles.scss`) and component-specific SCSS.
* HTTP via `HttpClient`; services live in `web/src/app/services`.
* Routing in `app.routes.ts`; guard enforces session.
* API base URL resolved at runtime (meta tag, global override, or fallback).

### Runtime config resolution

```mermaid
flowchart LR
    global[globalThis.NG_APP_API_URL] --> env
    meta["anthology-api meta tag"] --> env
    fallback["Same-origin /api on HTTPS, localhost on HTTP"] --> env
    env[environment.apiUrl] --> services
```

Priority: `globalThis.NG_APP_API_URL` (from `assets/runtime-config.js` replacement) → meta tag content → origin `/api` (if https page) → `http://localhost:8080/api`. HTTPS pages ignore http meta URLs for safety.

## Routing + shell

* `app.routes.ts`:
  * Guarded shell (`AppShellComponent`) at `/` with children:
    * `/` → `ItemsPageComponent`
    * `/items/add` → `CsvImportComponent` (Scan opens `/items/add?scan=1`)
    * `/items/add/single` → `AddItemPageComponent`
    * `/items/:id/edit` → `EditItemPageComponent`
    * `/items/:id` → `BookDetailsComponent`
    * `/series` → `SeriesDetailPageComponent`
    * `/shelves` → `ShelvesPageComponent`
    * `/shelves/add` → `AddShelfPageComponent`
    * `/shelves/:id` → `ShelfDetailPageComponent`
  * `/login` → `LoginPageComponent`
  * Fallback redirects to `/`.
* `pendingWritesGuard` (`web/src/app/services/pending-writes.guard.ts`) calls the routed component’s `canDeactivate()` before leaving the import, single-item add, book details, shelf list, or shelf detail page. It allows redirects to `/login` after the session is cleared.
* `AppShellComponent` renders the Library, Shelves, and Scan links in the header. At widths of 700px or less, the links move to a fixed bottom bar.

## Auth flow

* `AuthService`:
  * `loginWithGoogle(redirectTo?)` → redirects to `/api/auth/google`.
  * `ensureSession()` → caches state; otherwise `GET /api/session` to validate cookie.
  * `logout()` → `DELETE /api/session` (best-effort, treats 401 as logged out).
* `authGuard`:
  * Calls `ensureSession`; if false, redirects to `/login?redirectTo=<previous>`.
* Login page:
  * Google sign-in button; renders OAuth errors from callback query params and offers a "Clear session" action.

```mermaid
sequenceDiagram
    participant UI
    participant Auth as AuthService
    participant API
    UI->>Auth: loginWithGoogle(redirectTo)
    Auth->>API: GET /api/auth/google
    API-->>UI: 307 Redirect to Google
    UI->>API: GET /api/auth/google/callback?code=...
    API-->>UI: 307 Redirect + Set-Cookie
    UI->>Auth: ensureSession()
    Auth-->>UI: session=true
```

## Services (API clients)

* `ItemService`: list/filter items, get/create/update/delete, CSV import and export.
* `ItemLookupService`: `GET /api/catalog/lookup` for metadata search.
* `AuthService`: session/login/logout (above).
* `ShelfService`: shelf creation, layout updates, and item placements.

## Feature surfaces

### Library (`ItemsPageComponent`)

* Grid (default) and table views filter by item type (`type`), reading status (`status`), and shelf status (`shelf_status`). The page searches titles, creators, and ISBNs locally.
* Series view loads its own data through `SeriesService.list`.
* Actions: edit item, add item, navigate to shelf placement (if present).
* Data load: reactive to filter signals via `toObservable(computed(...))`. The page displays load errors inline.

### Add Item (`AddItemPageComponent`)

Tabs:
1) **Search** (default):
   * Lookup by category (books enabled; others disabled) + query; validates length ≥3.
   * Barcode scanning: tries native `BarcodeDetector`; falls back to `@zxing/browser`; populates query then triggers lookup.
   * `SearchPanelComponent` uses `ItemLookupService` to build `ItemForm` drafts. “Save to library now” starts the save flow. “Use for manual entry” fills in the manual form and switches tabs.
2) **Manual Entry**:
   * `ItemFormComponent` handles validation UI. Save delegates to `ItemService.create`; cancel returns to library.
   * Displays badge noting which query populated the draft (if coming from search).
3) **CSV Import**:
   * Shows required columns; links `csv-import-template.csv`.
   * Preview via `ItemService.previewCsvImport` (read only), then a review list: ready rows are selected, duplicates are skipped with a comparison and an "Open existing" link, and titleless books need an explicit catalog edition. Choosing an edition re-runs the duplicate rule in the browser (`csv-import-review.ts`), so a choice can make that row or a later row a duplicate.
   * `ItemService.commitCsvImport` sends only the selected rows with their exact reviewed items. While saving, `pendingWritesGuard` blocks navigation away from the import and `CsvImportComponent` requests a browser prompt on unload. The result lists every row as added, skipped, failed, save not confirmed, or not imported.
   * If the commit request fails without a server answer (no response, gateway error), the UI says the outcome is unknown, does not retry, and offers a new preview, where saved rows show as duplicates.
   * `AddItemPageComponent` disables the other tabs while the CSV review is open or saving. The standalone import page at `/items/add` uses the same `CsvImportComponent`.

### Edit Item (`EditItemPageComponent`)

* Loads item by id, binds to `ItemFormComponent`.
* Save uses `ItemService.update`; delete removes then navigates home; handles errors with snack bars.

### Shelves

* `ShelvesPageComponent`: lists shelf summaries with counts.
* `AddShelfPageComponent` calls `ShelfService.create` with a name, a photo URL, and an optional description.
* `ShelfDetailPageComponent`: renders the photo-backed shelf layout.
  * **Edit layout**: Users add or remove rows and columns in `LayoutEditorComponent`, select a slot, and drag its corners on the photo in `ShelfCanvasComponent`. Dragging mainly along one axis locks movement to that axis.
    * The page stores rows of slots in the `layoutDraft` signal. It derives `layoutRows` for the editor and `layoutSlots` for the canvas and save request. Slot coordinates range from 0 to 1.
  * **Placement**: In "View" mode, selecting a slot shows assigned items. Users can search the catalogue to assign new items or remove existing ones.
  * **Drill-in**: Supports `?slot=<uuid>` to highlight a specific location when navigating from an item.

### Shared components

* `AppShellComponent` opens the account dialog from the header. Readers can change appearance and spacing, import books, export the library, or log out. Logout calls `AuthService.logout()` and redirects to `/login`.
* `ItemFormComponent` emits `save` and `cancelled` for create and edit forms and handles reading status and cover image fields.

## Data models (UI)

* `Item` and `ItemForm` share fields such as `itemType`, `releaseYear`, `pageCount`, `isbn13`, `isbn10`, `coverImage`, `readingStatus`, `readAt`, and `notes`. Only `Item` includes the optional `shelfPlacement` summary.
* `CsvImportPreview`, `CsvCommitRow`, `CsvCommitResult` (`models/import.ts`) mirror `internal/importer`'s preview and commit types.

## UI ↔ API flows

### Item lookup to quick add

```mermaid
sequenceDiagram
    actor User
    participant AddItem as AddItemPageComponent
    participant Search as SearchPanelComponent
    participant Lookup as ItemLookupService
    participant API
    participant Items as ItemService
    User->>Search: Submit search
    Search->>Lookup: lookup(query, category)
    Lookup->>API: GET /api/catalog/lookup?query&category
    API-->>Lookup: items[]
    Lookup-->>Search: Metadata
    Search-->>AddItem: lookupCompleted
    AddItem-->>User: Show results
    User->>AddItem: Save to library now
    AddItem->>Items: checkDuplicates
    opt No duplicates or user confirms addition
        AddItem->>Items: create(selected draft)
        Items->>API: POST /api/items
        API-->>Items: item
        Items-->>AddItem: item
        AddItem-->>User: Return to library
    end
```

### CSV import status

```mermaid
flowchart LR
    User -->|select csv| Import[CsvImportComponent]
    Import --> Preview[ItemService.previewCsvImport] --> PreviewAPI["/api/items/import/preview"]
    PreviewAPI -->|rows, nothing saved| Review["Review: select rows, choose editions"]
    Review --> Commit[ItemService.commitCsvImport] --> CommitAPI["/api/items/import/commit"]
    CommitAPI -->|per-row outcomes| Result["Added/Skipped/Failed/Save not confirmed/Not imported"]
    Commit -->|no answer| Unknown["Outcome unknown: preview again"]
```

### Shelf placement drill-in

* Items page “View shelf” action navigates to `/shelves/:id?slot=<slotId>`; shelf detail highlights requested slot (handled in component via query param).

## Runtime behaviors & UX guardrails

* HTTP errors surface snack bars with friendly messages; unauthenticated errors mark session false and route to login.
* CSV import shows 5 MiB limit errors; lookup errors prefer server-provided message.
* Barcode scanning gracefully degrades to manual entry; stops stream/animation on navigation or manual stop.
* Signals minimize change detection churn; `takeUntilDestroyed` cleans subscriptions.

## How to run the UI locally

```bash
cd web
npm install
npm start   # dev server on http://localhost:4200
```

Ensure the API is running (default at `http://localhost:8080/api`). Configure the Google OAuth env vars so the login flow works. In `APP_ENV=development`, cookies are non-secure for localhost. To use a different backend locally, set `globalThis.NG_APP_API_URL` in `web/src/assets/runtime-config.js` or update the meta tag in `web/src/index.html`. For the UI container, set `NG_APP_API_URL` at startup.
