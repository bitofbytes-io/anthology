import { HttpErrorResponse } from '@angular/common/http';
import {
    ChangeDetectionStrategy,
    Component,
    DestroyRef,
    inject,
    input,
    model,
    output,
    signal,
    viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { MatIcon } from '@angular/material/icon';
import {
    catchError,
    concatMap,
    finalize,
    from,
    map,
    Observable,
    of,
    Subscription,
    switchMap,
    throwError,
} from 'rxjs';
import { BarcodeScannerPanelComponent } from '../../../components/shelves/barcode-scanner-panel/barcode-scanner-panel.component';
import { CoverComponent } from '../../../components/cover.component';
import { CsvCandidate, CsvPreviewRow, ImportSource } from '../../../models/import';
import { ItemForm } from '../../../models';
import { ItemLookupService } from '../../../services/item-lookup.service';
import { ItemService } from '../../../services/item.service';
import { ScanFeedback } from '../../../services/scan-feedback';

function digits(value: string) {
    return value.replace(/[\s-]/g, '').toUpperCase();
}
export function validISBN(value: string): boolean {
    const id = digits(value);
    if (!/^(?:\d{9}[\dX]|97[89]\d{10})$/.test(id)) return false;
    const sum = [...id].reduce(
        (s, d, i) => s + (d === 'X' ? 10 : Number(d)) * (id.length === 10 ? 10 - i : i % 2 ? 3 : 1),
        0,
    );
    return sum % (id.length === 10 ? 11 : 10) === 0;
}

export function isbnList(value: string): string[] | null {
    const parts = value
        .trim()
        .split(/[\n,;]+/)
        .map((s) => s.trim())
        .filter(Boolean);
    if (parts.length > 1 && parts.some((p) => /^\d{9,}[\dx]?$/i.test(digits(p)))) return parts;
    const words = value.trim().split(/\s+/);
    if (
        words.length > 1 &&
        words.every((word) => /^[\dXx-]+$/.test(word)) &&
        words.some((word) => validISBN(word))
    )
        return words;
    return /^[\dXx\s-]+$/.test(value) && digits(value).length >= 9 ? [value] : null;
}

@Component({
    selector: 'app-import-sources',
    changeDetection: ChangeDetectionStrategy.OnPush,
    imports: [MatButtonModule, MatIcon, BarcodeScannerPanelComponent, CoverComponent],
    templateUrl: './import-sources.component.html',
    styles: `
        .results {
            padding: 0;
            list-style: none;
        }
        li {
            border-bottom: 1px solid var(--line);
            padding: 10px 0;
        }
        li span {
            flex: 1;
        }
        app-cover {
            width: 48px;
            font-size: 9px;
        }

        .source-bar {
            border-radius: 9px;
            background: var(--wash);
            padding: 6px 16px;
            gap: 2px;
        }
        .desk-search {
            padding: 0 10px 0 0;
            font-size: 16px;
        }
        .source-bar > button {
            font-size: 15px;
            padding: 0 24px;
            height: 48px;
            color: var(--ink);
        }
        .source-bar > button:first-of-type {
            border-left: 1px solid var(--line);
            border-radius: 0;
        }
        @media (width<=840px) {
            .source-bar {
                border-radius: 9px;
                padding: 4px;
            }
            .desk-search {
                flex-basis: 100%;
                font-size: 15px;
            }
            .source-bar > button {
                flex: 1;
                font-size: 15px;
                padding: 0 8px;
            }
            .source-bar > button:first-of-type {
                border: none;
            }
        }
    `,
})
export class ImportSourcesComponent {
    private readonly lookup = inject(ItemLookupService);
    private readonly items = inject(ItemService);
    private readonly destroyRef = inject(DestroyRef);
    private readonly scanner = viewChild(BarcodeScannerPanelComponent);
    private readonly feedback = new ScanFeedback();
    private task?: Subscription;
    readonly remaining = input.required<number>();
    readonly append = output<CsvPreviewRow>();
    readonly upload = output<void>();
    readonly corrected = output<CsvPreviewRow>();
    readonly working = output<boolean>();
    readonly camera = model(false);
    readonly busy = signal(false);
    readonly results = signal<Partial<ItemForm>[]>([]);
    readonly message = signal('');
    readonly query = signal('');
    constructor() {
        this.destroyRef.onDestroy(() => this.feedback.reset());
    }
    stop() {
        this.task?.unsubscribe();
        this.camera.set(false);
        this.feedback.reset();
        this.message.set('');
    }
    toggleCamera() {
        const show = !this.camera();
        this.stop();
        this.camera.set(show);
        this.results.set([]);
    }
    paste(e: ClipboardEvent) {
        const text = e.clipboardData?.getData('text') ?? '';
        if (isbnList(text)) {
            e.preventDefault();
            this.query.set(text);
            this.search();
        }
    }
    search() {
        const q = this.query().trim();
        if (!q || this.busy()) return;
        this.stop();
        this.results.set([]);
        const batch = isbnList(q);
        if (batch) {
            this.addNumbers(batch, 'paste');
            return;
        }
        this.run(this.catalog(q), (items) => {
            this.results.set(items);
            this.message.set(items.length ? '' : 'No books found. Try another title or ISBN.');
        });
    }
    private catalog(query: string) {
        return this.lookup
            .lookup(query, 'book')
            .pipe(
                catchError((error: unknown) =>
                    error instanceof HttpErrorResponse && error.status === 404
                        ? of([])
                        : throwError(() => error),
                ),
            );
    }
    scan(value: string) {
        if (this.busy() || !this.feedback.beginProcessing(value)) {
            this.scanner()?.reportScanComplete();
            return;
        }
        this.addNumbers([value], 'scan');
    }
    private addNumbers(ids: string[], source: 'paste' | 'scan') {
        if (ids.length > this.remaining()) {
            this.stop();
            this.message.set(
                'The list can hold 1,000 entries. Split the batch or remove some entries.',
            );
            return;
        }
        this.query.set('');
        this.run(from(ids).pipe(concatMap((id) => this.lookupNumber(id, source))), (row) => {
            this.append.emit(row);
            this.message.set(row.problem || 'Added to list · ' + row.title);
        });
    }
    retry(row: CsvPreviewRow, id: string) {
        if (this.busy() || !row.source || row.source === 'csv') return;
        this.stop();
        this.run(this.lookupNumber(id.trim(), row.source), (result) => {
            this.corrected.emit({ ...result, row: row.row });
            this.message.set(result.problem || 'Updated ' + result.title);
        });
    }
    private lookupNumber(id: string, source: ImportSource): Observable<CsvPreviewRow> {
        const base: CsvPreviewRow = {
            row: 0,
            title: id,
            reference: (source === 'scan' ? 'Scan · ' : 'ISBN · ') + id,
            source,
            identifier: id,
            itemType: 'book',
            status: 'needs_match',
        };
        if (!validISBN(id))
            return of({
                ...base,
                problem: 'Enter a valid ISBN-10 or ISBN-13.',
            });
        return this.catalog(digits(id)).pipe(
            switchMap((items) => (items.length ? this.check(items.slice(0, 5), source) : of([]))),
            map((candidates: CsvCandidate[]) => {
                if (!candidates.length)
                    return { ...base, problem: 'No edition found. Remove and search by title.' };
                const first = candidates[0].item;
                const exact =
                    candidates.length === 1 &&
                    [first.isbn10, first.isbn13].some(
                        (value) => digits(value || '') === digits(id),
                    );
                return { ...base, title: first.title, ...(exact ? candidates[0] : { candidates }) };
            }),
            catchError((error: unknown) =>
                of({
                    ...base,
                    problem: this.failureMessage(error, 'Lookup failed. Retry this ISBN.'),
                }),
            ),
        );
    }
    choose(item: Partial<ItemForm>) {
        if (this.busy() || !this.remaining()) return;
        const q = this.query();
        this.run(this.check([item], 'search'), ([choice]) => {
            this.append.emit({
                row: 0,
                source: 'search',
                reference: 'Search · ' + q,
                title: choice.item.title,
                identifier: choice.item.isbn13,
                itemType: 'book',
                status: 'ready',
                ...choice,
            });
            this.results.set([]);
            this.query.set('');
            this.message.set('Added to list · ' + choice.item.title);
        });
    }
    private check(items: Partial<ItemForm>[], source: ImportSource) {
        return this.items.previewDrafts(
            items.map((item, i) => ({ source, row: i + 2, item: { ...item, itemType: 'book' } })),
        );
    }
    private failureMessage(error: unknown, fallback: string) {
        // An older API can serve the catalog and CSV while draft preview is unavailable.
        return error instanceof HttpErrorResponse && (error.status === 404 || error.status === 501)
            ? 'Catalog import is unavailable on this server. Use manual entry or upload a CSV.'
            : fallback;
    }
    private run<T>(request: Observable<T>, next: (value: T) => void) {
        this.message.set('');
        this.busy.set(true);
        this.working.emit(true);
        this.task = request
            .pipe(
                finalize(() => {
                    this.busy.set(false);
                    if (!this.destroyRef.destroyed) this.working.emit(false);
                    this.feedback.reportComplete();
                    this.scanner()?.reportScanComplete();
                }),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe({
                next,
                error: (error: unknown) =>
                    this.message.set(
                        this.failureMessage(
                            error,
                            'Could not check this book. Try again or add it manually.',
                        ),
                    ),
            });
    }
}
