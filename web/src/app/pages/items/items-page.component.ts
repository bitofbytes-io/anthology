import { openShelf } from './items.utils';
import {
    AfterViewInit,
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
import { MatCardModule } from '@angular/material/card';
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
        MatCardModule,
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
        if (!top) return null;
        return `calc(100dvh - ${top + 16}px)`;
    });

    readonly items = signal<Item[]>([]);
    readonly loading = signal(true);
    readonly loadError = signal<string | null>(null);
    readonly typeFilter = signal<ItemTypeFilter>('all');
    readonly statusFilter = signal<BookStatusFilter>(BookStatusFilters.All);
    readonly shelfStatusFilter = signal<ShelfStatusFilter>(ShelfStatusFilters.All);
    readonly viewMode = signal<ViewMode>('table');
    readonly activeLetter = signal<string | null>(null);
    readonly seriesData = signal<SeriesSummary[]>([]);
    readonly expandedSeries = signal<Set<string>>(new Set());
    readonly exportBusy = signal(false);

    readonly typeOptions = TYPE_OPTIONS;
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

    readonly isUnfiltered = computed(
        () =>
            this.typeFilter() === 'all' &&
            this.statusFilter() === BookStatusFilters.All &&
            this.shelfStatusFilter() === ShelfStatusFilters.All,
    );
    readonly isSeriesView = computed(() => this.viewMode() === 'series');
    readonly hasResults = computed(() =>
        this.isSeriesView() ? this.seriesData().length > 0 : this.items().length > 0,
    );
    readonly showStatusFilter = computed(() => {
        const type = this.typeFilter();
        return type === 'all' || type === ItemTypes.Book;
    });

    readonly groupedItems = computed<LetterGroup[]>(() => {
        const items = this.items();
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

    readonly letterCounts = computed(() =>
        this.groupedItems().map(({ letter, items }) => ({ letter, count: items.length })),
    );

    private observer: IntersectionObserver | null = null;
    private alphaRailUpdateHandler: (() => void) | null = null;

    constructor() {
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
                            ? this.seriesService
                                  .list({ includeItems: true })
                                  .pipe(tap(({ series }) => this.seriesData.set(series)))
                            : this.itemService.list(filters).pipe(
                                  tap((items) =>
                                      this.items.set(
                                          [...items].sort((a, b) =>
                                              a.title.localeCompare(b.title, undefined, {
                                                  sensitivity: 'base',
                                              }),
                                          ),
                                      ),
                                  ),
                              );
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
        const update = () => this.updateAlphaRailMetrics();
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
            root: this.scrollContainer?.nativeElement,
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
        const target = this.scrollContainer.nativeElement.querySelector(
            `[data-letter="${letter}"]`,
        );
        if (target) {
            target.scrollIntoView({ behavior: 'smooth', block: 'start' });
        }
    }

    startCreate(): void {
        this.router.navigate(['/items/add']);
    }

    startEdit(item: Item): void {
        this.router.navigate(['/items', item.id, 'edit']);
    }

    viewShelfPlacement(item: Item): void {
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
        this.router.navigate(['/items/add'], {
            queryParams: { prefill: 'series', ...data },
        });
    }

    viewSeriesDetail(seriesName: string): void {
        this.router.navigate(['/series'], {
            queryParams: { name: seriesName },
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
