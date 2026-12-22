import {
    Component,
    DestroyRef,
    computed,
    inject,
    signal,
    ViewChild,
    ChangeDetectionStrategy,
} from '@angular/core';
import { NgClass } from '@angular/common';
import { PageHeaderComponent } from '../../../components/page-header.component';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
    EMPTY,
    Observable,
    Subject,
    catchError,
    concatMap,
    finalize,
    of,
    switchMap,
    tap,
} from 'rxjs';
import { MatDialog } from '@angular/material/dialog';
import {
    ConfirmDeleteDialogComponent,
    ConfirmDeleteDialogData,
    ConfirmDeleteDialogResult,
} from '../../../components/confirm-delete-dialog/confirm-delete-dialog.component';

import {
    LayoutSlotInput,
    PlacementWithItem,
    ScanStatus,
    ShelfSlot,
    ShelfWithLayout,
} from '../../../models/shelf';
import { ShelfService } from '../../../services/shelf.service';
import {
    ShelfCanvasComponent,
    LayoutSlotData,
    SlotSelectionEvent,
    SlotPositionUpdate,
} from '../../../components/shelves/shelf-canvas/shelf-canvas.component';
import { SlotSidebarComponent } from '../../../components/shelves/slot-sidebar/slot-sidebar.component';
import {
    LayoutEditorComponent,
    LayoutRow,
} from '../../../components/shelves/layout-editor/layout-editor.component';
import { NotificationService } from '../../../services/notification.service';

/** A slot in the layout being edited. Its row and column are its position in the draft. */
type DraftSlot = Omit<LayoutSlotData, 'rowIndex' | 'colIndex'>;

@Component({
    selector: 'app-shelf-detail-page',
    host: { '(window:beforeunload)': 'handleBeforeUnload($event)' },
    standalone: true,
    imports: [
        NgClass,
        RouterModule,
        PageHeaderComponent,
        MatButtonModule,
        MatCardModule,
        MatIconModule,
        MatProgressBarModule,
        ShelfCanvasComponent,
        SlotSidebarComponent,
        LayoutEditorComponent,
    ],
    templateUrl: './shelf-detail-page.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './shelf-detail-page.component.scss',
})
export class ShelfDetailPageComponent {
    private static readonly DEFAULT_SLOT_MARGIN = 0.02;

    private readonly router = inject(Router);
    private readonly route = inject(ActivatedRoute);
    private readonly dialog = inject(MatDialog);
    private confirmingLayout = false;
    private readonly shelfService = inject(ShelfService);
    private readonly notification = inject(NotificationService);
    private readonly destroyRef = inject(DestroyRef);

    private pendingSlotId: string | null = null;
    private readonly mutations = new Subject<() => Observable<ShelfWithLayout>>();
    private readonly highlightTimers = new Map<string, ReturnType<typeof setTimeout>>();
    readonly pendingWrites = signal(0);

    @ViewChild(SlotSidebarComponent) sidebarComponent?: SlotSidebarComponent;

    readonly loading = signal(false);
    readonly savingLayout = signal(false);
    private readonly saving = computed(() => this.pendingWrites() > 0 || this.savingLayout());
    readonly shelf = signal<ShelfWithLayout | null>(null);
    private readonly selectedId = signal<string | null>(null);
    readonly selectedSlot = computed(() => {
        const slots = this.shelf()?.slots ?? [];
        return this.selectedId()
            ? (slots.find((slot) => slot.id === this.selectedId()) ?? null)
            : (slots[0] ?? null);
    });
    readonly displaced = signal<PlacementWithItem[]>([]);
    readonly mode = signal<'view' | 'edit'>('view');
    readonly activeLayoutSelection = signal<SlotSelectionEvent | null>(null);

    readonly unplacedItems = computed(() => this.shelf()?.unplaced ?? []);
    readonly recentlyScannedIds = signal(new Set<string>());

    /**
     * The layout being edited, as rows of slots. A row stays, empty, after its
     * last column is removed, so the editor keeps showing it.
     */
    readonly layoutDraft = signal<DraftSlot[][]>([]);
    readonly layoutSlots = computed<LayoutSlotData[]>(() =>
        this.layoutDraft().flatMap((row, rowIndex) =>
            row.map((slot, colIndex) => ({ ...slot, rowIndex, colIndex })),
        ),
    );
    readonly layoutRows = computed<LayoutRow[]>(() =>
        this.layoutDraft().map((row, rowIndex) => ({
            rowIndex,
            columns: row.map((_, colIndex) => ({ colIndex })),
        })),
    );

    constructor() {
        this.route.paramMap
            .pipe(
                switchMap((params) => {
                    const id = params.get('id');
                    this.shelf.set(null);
                    this.mode.set('view');
                    this.savingLayout.set(false);
                    this.activeLayoutSelection.set(null);
                    this.displaced.set([]);
                    this.selectedId.set(null);
                    this.clearHighlights();
                    this.loading.set(!!id);
                    if (!id) return EMPTY;
                    return this.shelfService.get(id).pipe(
                        catchError(() => {
                            this.notification.error('Could not load shelf.');
                            return EMPTY;
                        }),
                        finalize(() => this.loading.set(false)),
                    );
                }),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe((shelf) => {
                this.shelf.set(shelf);
                if (!this.highlightSlotFromQuery()) this.selectedId.set(shelf.slots[0]?.id ?? null);
                this.resetLayout();
            });

        // Apply full-layout responses in write order. A navigation must never
        // replace the newly selected shelf with an earlier action's response.
        this.mutations
            .pipe(
                concatMap((run) =>
                    run().pipe(
                        catchError(() => {
                            this.notification.error('Unable to update shelf.');
                            return EMPTY;
                        }),
                        finalize(() => this.pendingWrites.update((n) => n - 1)),
                    ),
                ),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe((updated) => {
                if (this.shelf()?.shelf.id === updated.shelf.id) this.shelf.set(updated);
            });
        this.destroyRef.onDestroy(() => {
            this.clearHighlights();
            // The navigation guard always permits sign-out. After teardown the
            // active request has finalized and only unsent actions remain.
            if (this.pendingWrites() > 0) {
                this.notification.warn(
                    'Queued shelf changes were canceled. Check the shelf after signing in again.',
                );
            }
        });
        this.route.queryParamMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
            this.pendingSlotId = params.get('slot');
            this.highlightSlotFromQuery();
        });
    }

    canDeactivate(): boolean {
        if (!this.saving()) return true;
        this.notification.warn('Your shelf is still saving. Wait for it to finish before leaving.');
        return false;
    }

    handleBeforeUnload(event: BeforeUnloadEvent): void {
        if (this.saving()) {
            event.preventDefault();
            event.returnValue = '';
        }
    }

    private enqueue(run: () => Observable<ShelfWithLayout>): void {
        this.pendingWrites.update((n) => n + 1);
        this.mutations.next(run);
    }

    resetLayout(): void {
        const shelf = this.shelf();
        const slots = new Map(
            (shelf?.slots ?? []).map((slot) => [`${slot.rowIndex}-${slot.colIndex}`, slot]),
        );
        this.layoutDraft.set(
            (shelf?.rows ?? []).map((row) =>
                (row.columns ?? []).map((col) => {
                    const slot = slots.get(`${row.rowIndex}-${col.colIndex}`);
                    return {
                        slotId: slot?.id,
                        position: {
                            xStartNorm: col.xStartNorm,
                            xEndNorm: col.xEndNorm,
                            yStartNorm: slot?.yStartNorm ?? row.yStartNorm,
                            yEndNorm: slot?.yEndNorm ?? row.yEndNorm,
                        },
                    };
                }),
            ),
        );
    }

    private highlightSlotFromQuery(): boolean {
        const slotId = this.pendingSlotId;
        const shelf = this.shelf();
        if (!slotId || !shelf) {
            return false;
        }
        const slot = shelf.slots.find((s) => s.id === slotId);
        if (!slot) {
            this.selectedId.set(slotId);
            this.pendingSlotId = null;
            return true;
        }
        this.selectedId.set(slot.id);
        this.pendingSlotId = null;
        return true;
    }

    // Mode management
    startEdit(): void {
        if (this.pendingWrites()) return;
        this.mode.set('edit');
        this.activeLayoutSelection.set(null);
        this.resetLayout();
    }

    cancelEdit(): void {
        this.mode.set('view');
        this.displaced.set([]);
        this.activeLayoutSelection.set(null);
        this.resetLayout();
    }

    // Layout editing
    addRow(): void {
        const margin = ShelfDetailPageComponent.DEFAULT_SLOT_MARGIN;
        this.editLayout((rows) => [
            ...rows,
            [
                {
                    position: {
                        xStartNorm: margin,
                        xEndNorm: 1 - margin,
                        yStartNorm: margin,
                        yEndNorm: 1 - margin,
                    },
                },
            ],
        ]);
    }

    addColumn(rowIndex: number): void {
        const margin = ShelfDetailPageComponent.DEFAULT_SLOT_MARGIN;
        this.editLayout((rows) =>
            rows.map((row, index) => {
                if (index !== rowIndex) {
                    return row;
                }
                const last = row.at(-1)?.position;
                return [
                    ...row,
                    {
                        position: {
                            xStartNorm: last?.xStartNorm ?? margin,
                            xEndNorm: last?.xEndNorm ?? 1 - margin,
                            yStartNorm: last?.yStartNorm ?? margin,
                            yEndNorm: last?.yEndNorm ?? 1 - margin,
                        },
                    },
                ];
            }),
        );
    }

    removeColumn(event: { rowIndex: number; colIndex: number }): void {
        this.editLayout((rows) =>
            rows.map((row, index) =>
                index === event.rowIndex ? row.filter((_, col) => col !== event.colIndex) : row,
            ),
        );
    }

    removeRow(rowIndex: number): void {
        this.editLayout((rows) => rows.filter((_, index) => index !== rowIndex));
    }

    private editLayout(edit: (rows: DraftSlot[][]) => DraftSlot[][]): void {
        this.layoutDraft.update(edit);
        this.ensureActiveLayoutSelection();
    }

    saveLayout(): void {
        const shelf = this.shelf();
        if (!shelf || this.savingLayout() || this.confirmingLayout) {
            return;
        }
        const slots: LayoutSlotInput[] = this.layoutSlots().map((slot) => ({
            newSlot: slot.slotId ? undefined : true,
            slotId: slot.slotId,
            rowIndex: slot.rowIndex,
            colIndex: slot.colIndex,
            xStartNorm: slot.position.xStartNorm,
            xEndNorm: slot.position.xEndNorm,
            yStartNorm: slot.position.yStartNorm,
            yEndNorm: slot.position.yEndNorm,
        }));

        const retained = new Set(slots.map((slot) => slot.slotId));
        const affected = new Set(
            shelf.placements
                .filter(
                    ({ placement }) =>
                        placement.shelfSlotId && !retained.has(placement.shelfSlotId),
                )
                .map(({ item }) => item.id),
        );
        if (affected.size > 0) {
            this.confirmingLayout = true;
            this.dialog
                .open<
                    ConfirmDeleteDialogComponent,
                    ConfirmDeleteDialogData,
                    ConfirmDeleteDialogResult
                >(ConfirmDeleteDialogComponent, {
                    width: '400px',
                    data: {
                        title: 'Remove books from shelf?',
                        message: `This will remove ${affected.size} ${affected.size === 1 ? 'book' : 'books'} from this shelf. They will remain in your library.`,
                        itemCount: affected.size,
                        confirmLabel: 'Save layout',
                    },
                })
                .afterClosed()
                .pipe(takeUntilDestroyed(this.destroyRef))
                .subscribe((result) => {
                    this.confirmingLayout = false;
                    if (result === 'confirm' && this.shelf()?.shelf.id === shelf.shelf.id) {
                        this.persistLayout(shelf.shelf.id, slots);
                    }
                });
            return;
        }
        this.persistLayout(shelf.shelf.id, slots);
    }

    private persistLayout(shelfID: string, slots: LayoutSlotInput[]): void {
        this.savingLayout.set(true);
        this.shelfService
            .updateLayout(shelfID, slots)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: (response) => {
                    if (this.shelf()?.shelf.id !== shelfID) return;
                    this.shelf.set(response.shelf);
                    if (this.selectedId() && !this.selectedSlot()) {
                        this.selectSlot(shelfID, response.shelf.slots[0]?.id ?? null);
                    }
                    this.displaced.set(response.displaced ?? []);
                    this.savingLayout.set(false);
                    this.mode.set('view');
                    this.resetLayout();
                    this.notification.success('Layout updated');
                },
                error: (err) => {
                    if (this.shelf()?.shelf.id !== shelfID) return;
                    this.savingLayout.set(false);
                    const message = err?.error?.error ?? 'Could not save layout';
                    this.notification.error(message);
                },
            });
    }

    // Canvas event handlers
    chooseSlot(id: string): void {
        const slot = this.shelf()?.slots.find((candidate) => candidate.id === id);
        if (slot) this.onSlotSelected(slot);
    }

    onSlotSelected(slot: ShelfSlot): void {
        this.selectSlot(slot.shelfId, slot.id);
    }

    private selectSlot(shelfId: string, slotId: string | null): void {
        this.selectedId.set(slotId);
        void this.router.navigate(['/shelves', shelfId], {
            queryParams: { slot: slotId },
            replaceUrl: true,
        });
    }

    onLayoutSlotSelected(event: SlotSelectionEvent): void {
        this.activeLayoutSelection.set(event);
    }

    onSlotPositionChanged(update: SlotPositionUpdate): void {
        this.layoutDraft.update((rows) =>
            rows.map((row, rowIndex) =>
                rowIndex !== update.rowIndex
                    ? row
                    : row.map((slot, colIndex) =>
                          colIndex === update.colIndex
                              ? { ...slot, position: { ...update.position } }
                              : slot,
                      ),
            ),
        );
    }

    // Sidebar event handlers
    readonly assignedItems = computed(() => {
        const slotId = this.selectedSlot()?.id;
        return (this.shelf()?.placements ?? [])
            .filter((p) => p.placement.shelfSlotId === slotId)
            .sort((a, b) =>
                a.item.title.localeCompare(b.item.title, undefined, { sensitivity: 'base' }),
            );
    });

    onItemRemoved(itemId: string): void {
        // Keep the identity the owner saw, even if the queue refreshes the shelf first.
        const placement = this.assignedItems().find((p) => p.item.id === itemId)?.placement;
        if (!placement) return;
        this.enqueue(() =>
            this.shelfService.removeItem(placement).pipe(
                catchError((err) => {
                    if (err.status === 409) return this.reloadShelf(placement.shelfId, 'conflict');
                    throw err;
                }),
            ),
        );
    }

    onItemSelected(itemId: string): void {
        const slot = this.selectedSlot();
        if (slot) this.enqueue(() => this.shelfService.assignItem(slot.shelfId, slot.id, itemId));
    }

    onBarcodeScanned(isbn: string): void {
        const slot = this.selectedSlot();
        const sidebar = this.sidebarComponent;
        if (!slot) {
            this.notification.warn('No slot selected', { duration: 3000 });
            sidebar?.reportScanComplete();
            return;
        }
        // ScanFeedback already suppresses repeated detections and concurrent scans.
        this.enqueue(() =>
            this.shelfService.scanAndAssign(slot.shelfId, slot.id, isbn).pipe(
                catchError((err) => {
                    if (err.status === 409) return of(null);
                    this.notification.error(
                        err.error?.error || 'Could not scan item. Please try again.',
                    );
                    return EMPTY;
                }),
                switchMap((result) => {
                    if (this.shelf()?.shelf.id !== slot.shelfId) return EMPTY;
                    if (result) {
                        this.handleScanSuccess(
                            result.item.id,
                            result.item.title,
                            result.status,
                            slot,
                        );
                    }
                    return this.reloadShelf(slot.shelfId, result ? 'saved' : 'conflict');
                }),
                finalize(() => sidebar?.reportScanComplete()),
            ),
        );
    }

    private reloadShelf(
        shelfId: string,
        outcome: 'saved' | 'conflict',
    ): Observable<ShelfWithLayout> {
        return this.shelfService.get(shelfId).pipe(
            tap(() => {
                if (outcome === 'conflict' && this.shelf()?.shelf.id === shelfId) {
                    this.notification.warn(
                        'The shelf changed. Check the current placement before trying again.',
                    );
                }
            }),
            catchError(() => {
                if (this.shelf()?.shelf.id === shelfId) {
                    this.notification.error(
                        outcome === 'saved'
                            ? 'Scan saved. Reload to see the updated shelf.'
                            : 'The shelf changed. Reload before trying again.',
                    );
                }
                return EMPTY;
            }),
        );
    }

    private clearHighlights(): void {
        for (const timer of this.highlightTimers.values()) clearTimeout(timer);
        this.highlightTimers.clear();
        this.recentlyScannedIds.set(new Set());
    }

    private handleScanSuccess(
        itemId: string,
        title: string,
        status: ScanStatus,
        slot: ShelfSlot,
    ): void {
        clearTimeout(this.highlightTimers.get(itemId));
        this.highlightTimers.set(
            itemId,
            setTimeout(() => {
                this.highlightTimers.delete(itemId);
                this.recentlyScannedIds.set(new Set(this.highlightTimers.keys()));
            }, 5000),
        );
        this.recentlyScannedIds.set(new Set(this.highlightTimers.keys()));

        if (status === 'created') {
            this.notification.success(`Added: ${title}`);
        } else if (status === 'moved') {
            this.notification.success(
                `Moved: ${title} → Slot ${slot.rowIndex + 1}·${slot.colIndex + 1}`,
            );
        } else if (status === 'present') {
            this.notification.info(`Already here: ${title}`);
        }
    }

    onUnplacedItemAssigned(itemId: string): void {
        this.onItemSelected(itemId);
    }

    private ensureActiveLayoutSelection(): void {
        const selection = this.activeLayoutSelection();
        if (!selection) {
            return;
        }
        const row = this.layoutDraft()[selection.rowIndex];
        if (!row || selection.colIndex >= row.length) {
            this.activeLayoutSelection.set(null);
        }
    }
}
