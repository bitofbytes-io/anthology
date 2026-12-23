import { openShelf } from './items.utils';
import {
    AfterViewInit,
    Injector,
    afterNextRender,
    Component,
    DestroyRef,
    ElementRef,
    OnDestroy,
    ViewChild,
    afterRenderEffect,
    computed,
    inject,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIcon } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { Router } from '@angular/router';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { EMPTY, Observable, finalize, catchError, switchMap, tap } from 'rxjs';

import {
    BOOK_STATUS_LABELS,
    BookStatus,
    BookStatusFilter,
    BookStatusFilters,
    Item,
    ItemTypes,
    TYPE_OPTIONS,
    MissingVolume,
    SeriesSummary,
    SHELF_STATUS_LABELS,
    ShelfStatusFilter,
    ShelfStatusFilters,
} from '../../models';
import { ItemService, LibraryFilters } from '../../services/item.service';
import { SeriesService } from '../../services/series.service';
import { AlphaRailComponent } from '../../components/alpha-rail/alpha-rail.component';
import {
    ItemsFilterPanelComponent,
    ItemTypeFilter,
    ViewMode,
} from './items-filter-panel/items-filter-panel.component';
import { ItemCardComponent } from './item-card/item-card.component';
import { ItemsTableViewComponent } from './items-table-view/items-table-view.component';
import { ItemsSeriesViewComponent } from './items-series-view/items-series-view.component';
import { ItemsEmptyStateComponent } from './items-empty-state/items-empty-state.component';
import { NotificationService } from '../../services/notification.service';
import { LibraryActionsService } from '../../services/library-actions.service';

export interface LetterGroup {
    letter: string;
    items: Item[];
}

@Component({
    selector: 'app-items-page',
    standalone: true,
    imports: [
        MatButtonModule,
        MatIcon,

        MatProgressBarModule,
        AlphaRailComponent,
        ItemsFilterPanelComponent,
        ItemCardComponent,
        ItemsTableViewComponent,
        ItemsSeriesViewComponent,
        ItemsEmptyStateComponent,
    ],
    templateUrl: './items-page.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './items-page.component.scss',
})
export class ItemsPageComponent implements AfterViewInit, OnDestroy {
    private readonly itemService = inject(ItemService);
    private readonly seriesService = inject(SeriesService);
    private readonly notification = inject(NotificationService);
    private readonly libraryActions = inject(LibraryActionsService);
    private readonly destroyRef = inject(DestroyRef);
    private readonly router = inject(Router);

    @ViewChild('scrollContainer') scrollContainer!: ElementRef<HTMLElement>;

    readonly alphaRailTop = signal<number>(0);
    readonly alphaRailMaxHeight = computed(() => {
        const top = this.alphaRailTop();

        return `calc(100dvh - ${top + 16}px)`;
    });

    readonly items = signal<Item[]>([]);
    readonly loading = signal(true);
    readonly loadError = signal<string | null>(null);
    readonly typeFilter = signal<ItemTypeFilter>('all');
    readonly statusFilter = signal<BookStatusFilter>(BookStatusFilters.All);
    readonly shelfStatusFilter = signal<ShelfStatusFilter>(ShelfStatusFilters.All);
    readonly viewMode = signal<ViewMode>('grid');
    readonly activeLetter = signal<string | null>(null);
    readonly seriesData = signal<SeriesSummary[]>([]);
    readonly expandedSeries = signal<Set<string>>(new Set());
    readonly exportBusy = signal(false);

    readonly typeOptions = TYPE_OPTIONS;
    private readonly injector = inject(Injector);
    readonly tabs = [
        { value: BookStatusFilters.All, label: 'All books' },
        { value: BookStatusFilters.Reading, label: 'Reading' },
        { value: BookStatusFilters.WantToRead, label: 'Up next' },
        { value: BookStatusFilters.Read, label: 'Finished' },
    ];
    readonly statusOptions: Array<{ value: BookStatusFilter; label: string }> = [
        { value: BookStatusFilters.All, label: 'All' },
        { value: BookStatusFilters.None, label: BOOK_STATUS_LABELS[BookStatus.None] },
        { value: BookStatusFilters.WantToRead, label: BOOK_STATUS_LABELS[BookStatus.WantToRead] },
        { value: BookStatusFilters.Reading, label: BOOK_STATUS_LABELS[BookStatus.Reading] },
        { value: BookStatusFilters.Read, label: BOOK_STATUS_LABELS[BookStatus.Read] },
    ];
    readonly shelfStatusOptions: Array<{ value: ShelfStatusFilter; label: string }> = [
        { value: ShelfStatusFilters.All, label: SHELF_STATUS_LABELS[ShelfStatusFilters.All] },
        { value: ShelfStatusFilters.On, label: SHELF_STATUS_LABELS[ShelfStatusFilters.On] },
        { value: ShelfStatusFilters.Off, label: SHELF_STATUS_LABELS[ShelfStatusFilters.Off] },
    ];

    readonly extraFilters = computed(
        () =>
            this.typeFilter() !== 'all' ||
            this.shelfStatusFilter() !== ShelfStatusFilters.All ||
            this.statusFilter() === BookStatusFilters.None,
    );
    readonly allBooks = computed(() =>
        this.matches().every((item) => item.itemType === ItemTypes.Book),
    );
    readonly isUnfiltered = computed(
        () =>
            !this.query() &&
            !this.onlyImported() &&
            this.typeFilter() === 'all' &&
            this.statusFilter() === BookStatusFilters.All &&
            this.shelfStatusFilter() === ShelfStatusFilters.All,
    );
    readonly isSeriesView = computed(() => this.viewMode() === 'series');
    readonly hasResults = computed(() =>
        this.isSeriesView() ? this.seriesData().length > 0 : this.matches().length > 0,
    );
    readonly showStatusFilter = computed(() => {
        const type = this.typeFilter();
        return type === 'all' || type === ItemTypes.Book;
    });

    readonly query = signal('');
    readonly filtersOpen = signal(false);
    readonly alphabetical = signal(false);
    readonly page = signal(1);
    readonly width = signal(window.innerWidth);
    readonly pageSize = computed(() =>
        this.width() <= 550 ? 8 : this.width() <= 850 ? 12 : this.width() <= 1150 ? 16 : 18,
    );
    readonly report:
        { added: number; skipped: number; unresolved: number; ids: string[] } | undefined =
        history.state?.importReport;
    readonly onlyImported = signal(false);
    readonly matches = computed(() => {
        const q = this.query().trim().toLowerCase();
        const isbn = q.replace(/[\s-]/g, '');
        const ids = this.onlyImported() ? new Set(this.report?.ids) : null;
        return this.items().filter(
            (item) =>
                (!ids || ids.has(item.id)) &&
                (!q ||
                    [item.title, item.creator].some((value) => value?.toLowerCase().includes(q)) ||
                    (!!isbn &&
                        [item.isbn10, item.isbn13].some((value) =>
                            value?.replace(/[\s-]/g, '').toLowerCase().includes(isbn),
                        ))),
        );
    });
    readonly pageCount = computed(() =>
        Math.max(1, Math.ceil(this.matches().length / this.pageSize())),
    );
    readonly currentPage = computed(() => Math.min(this.page(), this.pageCount()));
    setPage(page: number): void {
        this.page.set(page);
        window.scrollTo(0, 0);
    }
    private readonly alphabet = computed<LetterGroup[]>(() => {
        if (!this.alphabetical()) return [];
        const items = [...this.matches()].sort((a, b) =>
            a.title.localeCompare(b.title, undefined, { sensitivity: 'base' }),
        );
        const groups = new Map<string, Item[]>();

        for (const item of items) {
            const letter = this.getFirstLetter(item.title);
            if (!groups.has(letter)) {
                groups.set(letter, []);
            }
            groups.get(letter)!.push(item);
        }

        return Array.from(groups.entries())
            .sort(([a], [b]) => {
                if (a === '#') return 1;
                if (b === '#') return -1;
                return a.localeCompare(b);
            })
            .map(([letter, items]) => ({ letter, items }));
    });

    readonly groupedItems = computed<LetterGroup[]>(() => {
        let offset = (this.currentPage() - 1) * this.pageSize();
        let remaining = this.pageSize();
        if (!this.alphabetical())
            return [{ letter: '', items: this.matches().slice(offset, offset + remaining) }];
        const page: LetterGroup[] = [];
        for (const group of this.alphabet()) {
            if (offset >= group.items.length) {
                offset -= group.items.length;
                continue;
            }
            const items = group.items.slice(offset, offset + remaining);
            page.push({ letter: group.letter, items });
            remaining -= items.length;
            if (!remaining) break;
            offset = 0;
        }
        return page;
    });
    readonly letterCounts = computed(() =>
        this.alphabet().map(({ letter, items }) => ({ letter, count: items.length })),
    );

    private observer: IntersectionObserver | null = null;
    private alphaRailUpdateHandler: (() => void) | null = null;

    constructor() {
        const saved = history.state?.library;
        if (saved) {
            this.typeFilter.set(saved.type);
            this.statusFilter.set(saved.status);
            this.shelfStatusFilter.set(saved.shelf);
            this.viewMode.set(saved.mode);
            this.expandedSeries.set(new Set(saved.series));
            this.page.set(saved.page);
            this.query.set(saved.query);
            this.onlyImported.set(saved.onlyImported);
            this.alphabetical.set(saved.alpha);
            this.filtersOpen.set(saved.filtersOpen);
        }
        let restore = saved?.scroll;
        let opened: { name: string; bookId: string } | undefined = saved?.openedSeries;

        const filters$ = toObservable(
            computed(() => (this.isSeriesView() ? null : this.currentFilters())),
        );

        this.libraryActions.exportRequested$
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe(() => this.exportToCsv());

        // Table and grid share a request. Series mode has its own data and no item filters.
        filters$
            .pipe(
                switchMap((filters) => {
                    this.loading.set(true);
                    this.loadError.set(null);
                    const request: Observable<unknown> =
                        filters === null
                            ? this.seriesService.list({ includeItems: true }).pipe(
                                  tap(({ series }) => {
                                      if (opened) this.restoreSeriesPanel(series, opened);
                                      opened = undefined;
                                      this.seriesData.set(series);
                                  }),
                              )
                            : this.itemService
                                  .list(filters)
                                  .pipe(tap((items) => this.items.set(items)));
                    return request.pipe(
                        catchError(() => {
                            this.loadError.set(
                                filters === null
                                    ? 'Unable to load series data.'
                                    : 'Unable to load your anthology right now.',
                            );
                            return EMPTY;
                        }),
                        finalize(() => this.loading.set(false)),
                    );
                }),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe();

        // Filters and view switches both replace the rendered letter sections.
        afterRenderEffect(() => {
            this.loading();
            this.groupedItems();
            this.viewMode();
            this.observeLetterSections();
            if (restore && !this.loading()) {
                window.scrollTo(0, restore);
                restore = 0;
            }
        });
    }

    ngAfterViewInit(): void {
        this.setupScrollObserver();
        this.setupAlphaRailMetrics();
    }

    ngOnDestroy(): void {
        this.observer?.disconnect();
        this.teardownAlphaRailMetrics();
    }

    private setupAlphaRailMetrics(): void {
        const update = () => {
            this.width.set(window.innerWidth);
            this.updateAlphaRailMetrics();
        };
        this.alphaRailUpdateHandler = update;

        // Ensure first measurement happens after initial layout.
        requestAnimationFrame(update);

        window.addEventListener('resize', update);
        window.addEventListener('scroll', update, { passive: true });
    }

    private teardownAlphaRailMetrics(): void {
        const update = this.alphaRailUpdateHandler;
        if (!update) return;

        window.removeEventListener('resize', update);
        window.removeEventListener('scroll', update);
        this.alphaRailUpdateHandler = null;
    }

    private updateAlphaRailMetrics(): void {
        const container = this.scrollContainer?.nativeElement;
        if (!container) return;
        const rect = container.getBoundingClientRect();
        this.alphaRailTop.set(Math.max(0, Math.round(rect.top)));
    }

    private setupScrollObserver(): void {
        const options: IntersectionObserverInit = {
            root: null,
            rootMargin: '-10% 0px -85% 0px',
            threshold: [0, 0.1, 0.5, 1],
        };

        this.observer = new IntersectionObserver((entries) => {
            const visible = entries
                .filter((e) => e.isIntersecting)
                .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);

            if (visible.length > 0) {
                const letter = visible[0].target.getAttribute('data-letter');
                if (letter) {
                    this.activeLetter.set(letter);
                }
            }
        }, options);
    }

    private observeLetterSections(): void {
        const observer = this.observer;
        if (!observer) return;

        observer.disconnect();
        const sections = this.scrollContainer.nativeElement.querySelectorAll('[data-letter]');
        sections.forEach((section) => observer.observe(section));
    }

    scrollToLetter(letter: string): void {
        let offset = 0;
        for (const group of this.alphabet()) {
            if (group.letter === letter) {
                this.page.set(Math.floor(offset / this.pageSize()) + 1);
                this.activeLetter.set(letter);
                afterNextRender(
                    () => {
                        this.scrollContainer.nativeElement
                            .querySelector(`[data-letter="${letter}"]`)
                            ?.scrollIntoView({ block: 'start' });
                    },
                    { injector: this.injector },
                );
                return;
            }
            offset += group.items.length;
        }
    }

    startCreate(): void {
        this.router.navigate(['/items/add']);
    }

    // A rename changes the panel key. Its books keep their IDs.
    private restoreSeriesPanel(
        series: SeriesSummary[],
        { name, bookId }: { name: string; bookId: string },
    ): void {
        if (series.some((s) => s.seriesName === name)) return;
        const renamed = series.find((s) => s.items?.some((i) => i.id === bookId));
        this.setSeriesExpanded({ name, expanded: false });
        if (renamed) this.setSeriesExpanded({ name: renamed.seriesName, expanded: true });
    }

    private saveLibraryState(seriesName?: string): void {
        const bookId =
            seriesName && this.isSeriesView() && this.expandedSeries().has(seriesName)
                ? this.seriesData().find((s) => s.seriesName === seriesName)?.items?.[0]?.id
                : undefined;
        history.replaceState(
            {
                ...history.state,
                library: {
                    type: this.typeFilter(),
                    status: this.statusFilter(),
                    shelf: this.shelfStatusFilter(),
                    mode: this.viewMode(),
                    series: [...this.expandedSeries()],
                    openedSeries: bookId ? { name: seriesName, bookId } : undefined,
                    page: this.currentPage(),
                    query: this.query(),
                    onlyImported: this.onlyImported(),
                    alpha: this.alphabetical(),
                    filtersOpen: this.filtersOpen(),
                    scroll: window.scrollY,
                },
            },
            '',
        );
    }

    startEdit(item: Item): void {
        this.saveLibraryState();
        this.router.navigate(
            item.itemType === ItemTypes.Book ? ['/items', item.id] : ['/items', item.id, 'edit'],
        );
    }

    viewShelfPlacement(item: Item): void {
        if (this.isSeriesView()) this.saveLibraryState();
        openShelf(this.router, item);
    }

    setTypeFilter(type: ItemTypeFilter): void {
        this.typeFilter.set(type);
        // Clear status filter when switching to non-book type (UI-3)
        if (type !== 'all' && type !== ItemTypes.Book) {
            this.statusFilter.set(BookStatusFilters.All);
        }
    }

    exportToCsv(): void {
        if (this.exportBusy()) {
            return;
        }

        this.exportBusy.set(true);
        const filters = this.isSeriesView() ? undefined : this.currentFilters();

        this.itemService
            .exportCsv(filters)
            .pipe(
                tap((blob) => {
                    this.downloadBlob(blob, this.generateExportFilename());
                    this.notification.info('Library exported successfully');
                }),
                catchError(() => {
                    this.notification.error('Failed to export library');
                    return EMPTY;
                }),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe({
                complete: () => this.exportBusy.set(false),
                error: () => this.exportBusy.set(false),
            });
    }

    private downloadBlob(blob: Blob, filename: string): void {
        const url = window.URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = filename;
        link.style.display = 'none';
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
    }

    private generateExportFilename(): string {
        const date = new Date().toISOString().split('T')[0];
        return `anthology-export-${date}.csv`;
    }

    setSeriesExpanded({ name, expanded }: { name: string; expanded: boolean }): void {
        const current = this.expandedSeries();
        if (current.has(name) === expanded) return;
        const next = new Set(current);
        if (expanded) next.add(name);
        else next.delete(name);
        this.expandedSeries.set(next);
    }

    addMissingVolume(data: MissingVolume): void {
        this.saveLibraryState();
        this.router.navigate(['/items/add'], {
            queryParams: { prefill: 'series', ...data },
        });
    }

    viewSeriesDetail(seriesName: string): void {
        this.saveLibraryState(seriesName);
        this.router.navigate(['/series'], {
            queryParams: { name: seriesName },
            state: { fromLibrary: true },
        });
    }

    private getFirstLetter(title: string): string {
        const trimmed = title.trim();
        if (trimmed.length === 0) {
            return '#';
        }

        const first = trimmed[0].toUpperCase();
        if (first >= 'A' && first <= 'Z') {
            return first;
        }
        return '#';
    }

    private currentFilters(): LibraryFilters | undefined {
        const filters: LibraryFilters = {};
        const typeFilter = this.typeFilter();
        if (typeFilter !== 'all') {
            filters.itemType = typeFilter;
        }

        // Only include status filter when type is 'all' or 'book' (FE-1, FE-2)
        const statusFilter = this.statusFilter();
        if (
            statusFilter !== BookStatusFilters.All &&
            (typeFilter === 'all' || typeFilter === ItemTypes.Book)
        ) {
            filters.status = statusFilter;
        }

        const shelfStatusFilter = this.shelfStatusFilter();
        if (shelfStatusFilter !== ShelfStatusFilters.All) {
            filters.shelfStatus = shelfStatusFilter;
        }

        return Object.keys(filters).length > 0 ? filters : undefined;
    }
}
