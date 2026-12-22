import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter, Router } from '@angular/router';
import { provideHttpClient, withXhr } from '@angular/common/http';
import { MatDialog } from '@angular/material/dialog';
import { of, Subject, throwError } from 'rxjs';
import { ShelfDetailPageComponent } from './shelf-detail-page.component';
import { NotificationService } from '../../../services/notification.service';
import { ShelfService } from '../../../services/shelf.service';
import { ShelfWithLayout } from '../../../models/shelf';

function layout(): ShelfWithLayout {
    return {
        shelf: {
            id: 'shelf',
            name: 'Shelf',
            description: '',
            photoUrl: '',
            createdAt: '',
            updatedAt: '',
        },
        rows: [0, 1, 2].map((rowIndex) => ({
            id: `row${rowIndex}`,
            shelfId: 'shelf',
            rowIndex,
            yStartNorm: 0,
            yEndNorm: 1,
            columns: [
                {
                    id: `col${rowIndex}`,
                    shelfRowId: `row${rowIndex}`,
                    colIndex: 0,
                    xStartNorm: 0,
                    xEndNorm: 1,
                },
            ],
        })),
        slots: [0, 1, 2].map((rowIndex) => ({
            id: `slot${rowIndex}`,
            shelfId: 'shelf',
            shelfRowId: `row${rowIndex}`,
            shelfColumnId: `col${rowIndex}`,
            rowIndex,
            colIndex: 0,
            xStartNorm: 0,
            xEndNorm: 1,
            yStartNorm: 0,
            yEndNorm: 1,
        })),
        placements: [0, 1].map((i) => ({
            item: {
                id: `book${i}`,
                title: `Book ${i}`,
                creator: '',
                itemType: 'book',
                notes: '',
                createdAt: '',
                updatedAt: '',
            },
            placement: {
                id: `p${i}`,
                itemId: `book${i}`,
                shelfId: 'shelf',
                shelfSlotId: `slot${i}`,
                createdAt: '',
            },
        })),
        unplaced: [],
    };
}

describe('Shelf layout removal confirmation', () => {
    const dialog = { open: vi.fn() };
    const service = {
        updateLayout: vi.fn(),
        get: vi.fn(),
        assignItem: vi.fn(),
        removeItem: vi.fn(),
        scanAndAssign: vi.fn(),
    };
    let decision: Subject<'confirm' | 'cancel'>;

    beforeEach(async () => {
        vi.clearAllMocks();
        decision = new Subject();
        dialog.open.mockReturnValue({ afterClosed: () => decision });
        service.updateLayout.mockReturnValue(of({ shelf: layout(), displaced: [] }));
        await TestBed.configureTestingModule({
            imports: [ShelfDetailPageComponent],
            providers: [
                provideRouter([]),
                provideHttpClient(withXhr()),
                { provide: MatDialog, useValue: dialog },
                { provide: ShelfService, useValue: service },
            ],
        }).compileComponents();
    });

    function component(): ShelfDetailPageComponent {
        const component = TestBed.createComponent(ShelfDetailPageComponent).componentInstance;
        component.shelf.set(layout());
        component.mode.set('edit');
        component.resetLayout();
        return component;
    }

    it('never assigns to the first slot on a stale link', () => {
        TestBed.overrideProvider(ActivatedRoute, {
            useValue: {
                paramMap: of(convertToParamMap({ id: 'a' })),
                queryParamMap: of(convertToParamMap({ slot: 'removed' })),
            },
        });
        service.get.mockReturnValueOnce(of(layout()));
        const page = TestBed.createComponent(ShelfDetailPageComponent).componentInstance;
        expect(page.selectedSlot()).toBeNull();
        page.onItemSelected('item');
        expect(service.assignItem).not.toHaveBeenCalled();
    });
    it('discards late route responses and resolves the slot in the current shelf', () => {
        const params = new Subject<ReturnType<typeof convertToParamMap>>();
        TestBed.overrideProvider(ActivatedRoute, {
            useValue: { paramMap: params, queryParamMap: of(convertToParamMap({ slot: 'slot1' })) },
        });
        const a = new Subject<ShelfWithLayout>();
        const b = new Subject<ShelfWithLayout>();
        service.get.mockReturnValueOnce(a).mockReturnValueOnce(b);
        const page = TestBed.createComponent(ShelfDetailPageComponent).componentInstance;
        params.next(convertToParamMap({ id: 'a' }));
        params.next(convertToParamMap({ id: 'b' }));
        const current = layout();
        current.shelf.id = 'b';
        b.next(current);
        a.next(layout());
        expect(page.shelf()).toBe(current);
        expect(page.selectedSlot()).toBe(current.slots[1]);
    });

    it('queues placement changes until the preceding response has arrived', () => {
        const page = component();
        const response = new Subject<ShelfWithLayout>();
        service.assignItem.mockReturnValueOnce(response);
        const final = layout();
        service.removeItem.mockReturnValueOnce(throwError(() => ({ status: 409 })));
        service.get.mockReturnValueOnce(of(final));
        page.onItemSelected('book');
        page.onItemRemoved('book0');
        expect(service.removeItem).not.toHaveBeenCalled();
        expect(page.canDeactivate()).toBe(false);
        const leave = new Event('beforeunload', { cancelable: true });
        page.handleBeforeUnload(leave as BeforeUnloadEvent);
        expect(leave.defaultPrevented).toBe(true);
        const replaced = layout();
        replaced.placements[0].placement.id = 'replacement';
        response.next(replaced);
        response.complete();
        expect(service.removeItem).toHaveBeenCalledWith(
            expect.objectContaining({ id: 'p0', itemId: 'book0' }),
        );
        expect(service.get).toHaveBeenCalledWith('shelf');
        expect(page.shelf()).toBe(final);
        expect(page.pendingWrites()).toBe(0);
        expect(page.canDeactivate()).toBe(true);
    });

    it('reloads a conflicting scan before permitting the next shelf change', () => {
        const page = component();
        const warn = vi.spyOn(TestBed.inject(NotificationService), 'warn');
        const refresh = new Subject<ShelfWithLayout>();
        service.scanAndAssign.mockReturnValueOnce(throwError(() => ({ status: 409 })));
        service.get.mockReturnValueOnce(refresh);
        page.onBarcodeScanned('9780306406157');
        expect(service.get).toHaveBeenCalledWith('shelf');
        expect(page.pendingWrites()).toBe(1);
        expect(warn).not.toHaveBeenCalled();
        const current = layout();
        current.placements = [];
        refresh.next(current);
        refresh.complete();
        expect(page.shelf()).toBe(current);
        expect(warn).toHaveBeenCalledWith(expect.stringContaining('current placement'));
        expect(page.pendingWrites()).toBe(0);
        expect(service.scanAndAssign).toHaveBeenCalledTimes(1);
    });

    it('reports discarded work when sign-out closes the page with a queued action', () => {
        const warn = vi.spyOn(TestBed.inject(NotificationService), 'warn');
        const fixture = TestBed.createComponent(ShelfDetailPageComponent);
        const page = fixture.componentInstance;
        page.shelf.set(layout());
        service.assignItem.mockReturnValueOnce(new Subject<ShelfWithLayout>());
        page.onItemSelected('first');
        page.onItemRemoved('book0');
        fixture.destroy();
        expect(service.removeItem).not.toHaveBeenCalled();
        expect(warn).toHaveBeenCalledWith(expect.stringContaining('Queued shelf changes'));
    });

    it('counts distinct books across staged row removals and waits for confirmation', () => {
        const page = component();
        const original = page.shelf()!;
        original.placements.push(original.placements[0]);
        page.removeRow(0);
        page.removeRow(0);
        page.saveLayout();
        expect(dialog.open.mock.calls[0][1].data.itemCount).toBe(2);
        expect(dialog.open.mock.calls[0][1].data.message).toContain(
            'They will remain in your library.',
        );
        expect(service.updateLayout).not.toHaveBeenCalled();
        decision.next('confirm');
        expect(service.updateLayout).toHaveBeenCalledExactlyOnceWith('shelf', [
            expect.objectContaining({ slotId: 'slot2', rowIndex: 0 }),
        ]);
    });

    it('cancellation preserves the draft and performs no update', () => {
        const page = component();
        page.removeRow(0);
        page.saveLayout();
        decision.next('cancel');
        expect(service.updateLayout).not.toHaveBeenCalled();
        expect(page.layoutRows().length).toBe(2);
        expect(page.mode()).toBe('edit');
    });

    it('saves directly when only an empty row is removed', () => {
        const page = component();
        page.removeRow(2);
        page.saveLayout();
        expect(dialog.open).not.toHaveBeenCalled();
        expect(service.updateLayout).toHaveBeenCalledOnce();
    });
    it('marks a replacement row as new so its old position cannot retain books', () => {
        const page = component();
        page.removeRow(0);
        page.addRow();
        page.saveLayout();
        decision.next('confirm');
        const submitted = service.updateLayout.mock.calls[0][1];
        expect(submitted[0].slotId).toBe('slot1');
        expect(submitted[2].slotId).toBeUndefined();
        expect(submitted[2].newSlot).toBe(true);
    });
    it('replaces the slot link when the selected slot is removed', () => {
        const page = component();
        const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
        page.onSlotSelected(page.shelf()!.slots[0]);
        const updated = layout();
        updated.slots.shift();
        service.updateLayout.mockReturnValue(of({ shelf: updated, displaced: [] }));
        page.removeRow(0);
        page.saveLayout();
        decision.next('confirm');
        expect(page.selectedSlot()?.id).toBe('slot1');
        expect(navigate).toHaveBeenLastCalledWith(['/shelves', 'shelf'], {
            queryParams: { slot: 'slot1' },
            replaceUrl: true,
        });
    });
    for (const removal of ['row', 'column']) {
        it(`saves the last ${removal} removal and can edit the empty shelf again`, () => {
            const page = component();
            const single = layout();
            single.rows = single.rows.slice(0, 1);
            single.slots = single.slots.slice(0, 1);
            single.placements = single.placements.slice(0, 1);
            page.shelf.set(single);
            const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
            page.onSlotSelected(single.slots[0]);
            page.resetLayout();
            if (removal === 'row') {
                page.removeRow(0);
            } else {
                page.removeColumn({ rowIndex: 0, colIndex: 0 });
            }
            const empty = { ...single, rows: [], slots: [], placements: [], unplaced: [] };
            service.updateLayout.mockReturnValue(
                of({ shelf: empty, displaced: single.placements }),
            );
            page.saveLayout();
            expect(dialog.open.mock.calls[0][1].data.itemCount).toBe(1);
            expect(service.updateLayout).not.toHaveBeenCalled();
            decision.next('confirm');
            expect(service.updateLayout).toHaveBeenCalledExactlyOnceWith('shelf', []);
            expect(navigate).toHaveBeenLastCalledWith(['/shelves', 'shelf'], {
                queryParams: { slot: null },
                replaceUrl: true,
            });
            expect(page.selectedSlot()).toBeNull();
            expect(page.layoutRows().length).toBe(0);
            page.startEdit();
            page.addRow();
            expect(page.layoutRows().length).toBe(1);
            page.saveLayout();
            expect(service.updateLayout.mock.calls[1][1]).toEqual([
                expect.objectContaining({ newSlot: true, rowIndex: 0, colIndex: 0 }),
            ]);
        });
    }
    it('keeps a row whose last column was removed until the row itself is removed', () => {
        const page = component();
        page.removeColumn({ rowIndex: 1, colIndex: 0 });
        expect(page.layoutRows()).toEqual([
            { rowIndex: 0, columns: [{ colIndex: 0 }] },
            { rowIndex: 1, columns: [] },
            { rowIndex: 2, columns: [{ colIndex: 0 }] },
        ]);
        expect(page.layoutSlots().map((slot) => [slot.slotId, slot.rowIndex])).toEqual([
            ['slot0', 0],
            ['slot2', 2],
        ]);
        page.removeRow(1);
        expect(page.layoutSlots().map((slot) => [slot.slotId, slot.rowIndex])).toEqual([
            ['slot0', 0],
            ['slot2', 1],
        ]);
    });
    it('copies the last column into a new column and saves resized slots', () => {
        const page = component();
        page.onSlotPositionChanged({
            rowIndex: 0,
            colIndex: 0,
            position: { xStartNorm: 0.1, xEndNorm: 0.4, yStartNorm: 0.2, yEndNorm: 0.3 },
        });
        page.addColumn(0);
        page.onLayoutSlotSelected({ rowIndex: 0, colIndex: 1 });
        page.removeColumn({ rowIndex: 0, colIndex: 1 });
        expect(page.activeLayoutSelection()).toBeNull();
        page.addColumn(0);
        page.saveLayout();
        expect(service.updateLayout.mock.calls[0][1].slice(0, 2)).toEqual([
            {
                newSlot: undefined,
                slotId: 'slot0',
                rowIndex: 0,
                colIndex: 0,
                xStartNorm: 0.1,
                xEndNorm: 0.4,
                yStartNorm: 0.2,
                yEndNorm: 0.3,
            },
            {
                newSlot: true,
                slotId: undefined,
                rowIndex: 0,
                colIndex: 1,
                xStartNorm: 0.1,
                xEndNorm: 0.4,
                yStartNorm: 0.2,
                yEndNorm: 0.3,
            },
        ]);
    });
    it('numbers slots by their position when stored row indexes have a gap', () => {
        const page = component();
        const gapped = layout();
        gapped.rows = [gapped.rows[0], gapped.rows[2]];
        gapped.slots = [gapped.slots[0], gapped.slots[2]];
        page.shelf.set(gapped);
        page.resetLayout();
        expect(page.layoutSlots().map((slot) => [slot.slotId, slot.rowIndex])).toEqual([
            ['slot0', 0],
            ['slot2', 1],
        ]);
        page.onSlotPositionChanged({
            rowIndex: 1,
            colIndex: 0,
            position: { xStartNorm: 0.5, xEndNorm: 1, yStartNorm: 0, yEndNorm: 1 },
        });
        expect(page.layoutSlots()[1].position.xStartNorm).toBe(0.5);
    });
    it('shows displaced books and a library link after the final slot is removed', () => {
        const fixture = TestBed.createComponent(ShelfDetailPageComponent);
        const page = fixture.componentInstance;
        const original = layout();
        page.shelf.set(original);
        page.resetLayout();
        page.removeRow(2);
        page.removeRow(1);
        page.removeRow(0);
        service.updateLayout.mockReturnValue(
            of({
                shelf: { ...original, rows: [], slots: [], placements: [], unplaced: [] },
                displaced: original.placements,
            }),
        );
        page.saveLayout();
        decision.next('confirm');
        fixture.detectChanges();
        const feedback: HTMLElement = fixture.nativeElement.querySelector('[role="status"]');
        expect(page.selectedSlot()).toBeNull();
        expect(feedback.textContent).toContain('The layout was saved.');
        expect(feedback.textContent).toContain('Book 0');
        expect(feedback.textContent).toContain('Book 1');
        expect(feedback.querySelector('a')?.getAttribute('href')).toBe('/');
        expect(fixture.nativeElement.querySelector('app-slot-sidebar')).toBeNull();
    });
});
