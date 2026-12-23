import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { of, throwError } from 'rxjs';

import { ItemsPageComponent } from './items-page.component';
import { ItemService } from '../../services/item.service';
import { NotificationService } from '../../services/notification.service';
import { LibraryActionsService } from '../../services/library-actions.service';
import { SeriesService } from '../../services/series.service';
import { BookStatus, Item, ItemTypes, SeriesSummary, ShelfStatusFilters } from '../../models';

const book: Item = {
    id: '1',
    title: 'Anathem',
    creator: 'Neal Stephenson',
    isbn13: '978-0-06-147409-5',
    itemType: ItemTypes.Book,
    readingStatus: BookStatus.Reading,
    currentPage: 50,
    pageCount: 200,
    seriesName: 'Test Series',
    shelfPlacement: {
        shelfId: 's1',
        shelfName: 'Study',
        slotId: 'slot1',
        rowIndex: 0,
        colIndex: 1,
    },
    notes: '',
    createdAt: '2023-01-01T00:00:00Z',
    updatedAt: '2023-06-15T00:00:00Z',
};

describe(ItemsPageComponent.name, () => {
    let fixture: ComponentFixture<ItemsPageComponent>;
    let page: HTMLElement;
    const observed = new Set<Element>();
    const navigate = vi.fn();
    const list = vi.fn();
    const exportCsv = vi.fn();
    const notification = { info: vi.fn(), error: vi.fn() };

    beforeEach(() => {
        vi.clearAllMocks();
        vi.stubGlobal(
            'IntersectionObserver',
            class {
                observe(section: Element) {
                    observed.add(section);
                }
                disconnect() {
                    observed.clear();
                }
            },
        );
        list.mockReturnValue(
            of([
                { ...book, id: '2', title: 'Babel', seriesName: '', coverImage: 'cover.jpg' },
                book,
            ]),
        );
        exportCsv.mockReturnValue(of(new Blob(['test'])));
        TestBed.configureTestingModule({
            providers: [
                { provide: ItemService, useValue: { list, exportCsv } },
                { provide: NotificationService, useValue: notification },
                { provide: SeriesService, useValue: { list: () => of({ series: [] }) } },
                { provide: Router, useValue: { navigate } },
            ],
        });
        fixture = TestBed.createComponent(ItemsPageComponent);
        page = fixture.nativeElement;
        fixture.componentInstance.alphabetical.set(true);
        fixture.componentInstance.viewMode.set('table');
        fixture.componentInstance.filtersOpen.set(true);
        fixture.autoDetectChanges();
    });

    afterEach(() => {
        history.replaceState({}, '');
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
    });

    it('keeps server order for recent covers and searches across the whole set before slicing', () => {
        const c = fixture.componentInstance;
        c.alphabetical.set(false);
        c.viewMode.set('grid');
        expect(c.groupedItems()[0].items[0].title).toBe('Babel');
        c.items.set([
            ...Array.from({ length: 20 }, (_, i) => ({
                ...book,
                title: 'Other',
                creator: 'Other',
                id: String(i + 2),
                isbn13: '',
            })),
            book,
        ]);
        expect(c.pageCount()).toBeGreaterThan(1);
        for (const q of ['ANATHEM', 'stephenson', '9780061474095']) {
            c.query.set(q);
            expect(c.groupedItems()[0].items).toEqual([book]);
        }
    });
    it.each([
        ['list', '.clickable-row'],
        ['grid', '.item-card'],
    ])(
        'opens a %s item by click, Enter or Space, independently of its buttons',
        async (mode, selector) => {
            const toggle = page.querySelector<HTMLButtonElement>(
                `[aria-label="Switch to ${mode} view"]`,
            )!;
            toggle.click();
            await fixture.whenStable();
            expect(toggle.getAttribute('aria-pressed')).toBe('true');
            const sections = Array.from(page.querySelectorAll('[data-letter]'));
            expect(sections.map((el) => el.getAttribute('data-letter'))).toEqual(['A', 'B']);
            expect(observed.size).toBe(sections.length);
            expect(sections.every((section) => observed.has(section))).toBe(true);
            const item = page.querySelector<HTMLElement>(selector)!;
            expect(item.textContent).toContain('Anathem');
            expect(item.textContent).toContain('Neal Stephenson');
            expect(item.textContent).toContain('25% complete (50/200 pages)');

            const shelf = item.querySelector<HTMLButtonElement>(
                '[aria-label="View shelf slot 1/2 on Study"]',
            )!;
            const series = item.querySelector<HTMLButtonElement>(
                '[aria-label="View series: Test Series"]',
            )!;
            shelf.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
            shelf.click();
            series.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
            series.click();
            expect(navigate.mock.calls).toEqual([
                [['/shelves', 's1'], { queryParams: { slot: 'slot1' } }],
                [
                    ['/series'],
                    { queryParams: { name: 'Test Series' }, state: { fromLibrary: true } },
                ],
            ]);

            navigate.mockClear();
            item.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
            expect(navigate).not.toHaveBeenCalled();
            item.click();
            expect(navigate).toHaveBeenCalledWith(['/items', '1']);
            for (const key of ['Enter', ' ']) {
                navigate.mockClear();
                item.dispatchEvent(new KeyboardEvent('keydown', { key }));
                expect(navigate).toHaveBeenCalledWith(['/items', '1']);
            }
        },
    );

    it('shows the series summary and its volumes when switching to series view', async () => {
        const series: SeriesSummary = {
            seriesName: 'Test Series',
            ownedCount: 1,
            status: 'complete',
            items: [book],
        };
        const listSeries = vi
            .spyOn(TestBed.inject(SeriesService), 'list')
            .mockReturnValue(of({ series: [series] }));
        const toggle = page.querySelector<HTMLButtonElement>(
            '[aria-label="Switch to series view"]',
        )!;
        expect(toggle.getAttribute('aria-pressed')).toBe('false');

        toggle.click();
        await fixture.whenStable();

        expect(toggle.getAttribute('aria-pressed')).toBe('true');
        expect(listSeries).toHaveBeenCalledWith({ includeItems: true });
        expect(page.querySelector('app-items-table-view')).toBeNull();
        const header = page.querySelector<HTMLElement>('mat-expansion-panel-header')!;
        expect(header.textContent).toContain('Test Series');
        expect(header.textContent).toContain('1 owned');

        header.click();
        await fixture.whenStable();
        expect(header.getAttribute('aria-expanded')).toBe('true');
        expect(page.querySelector('.volumes-grid .item-card')?.textContent).toContain('Anathem');
        expect(page.querySelector('.type-select')).toBeNull();
        expect(page.querySelector('app-alpha-rail')).toBeNull();
        page.querySelector<HTMLElement>('.volumes-grid h4')!.click();
        expect(navigate).toHaveBeenCalledWith(['/items', '1']);
        expect(history.state.library.series).toEqual(['Test Series']);
        navigate.mockClear();
        page.querySelector<HTMLButtonElement>('.volumes-grid .shelf-location-button')!.click();
        page.querySelector<HTMLButtonElement>('.volumes-grid .series-button')!.click();
        expect(navigate.mock.calls).toEqual([
            [['/shelves', 's1'], { queryParams: { slot: 'slot1' } }],
            [['/series'], { queryParams: { name: 'Test Series' }, state: { fromLibrary: true } }],
        ]);
        fixture.destroy();
        listSeries.mockReturnValue(of({ series: [{ ...series, seriesName: 'Renamed' }] }));
        const restored = TestBed.createComponent(ItemsPageComponent);
        restored.autoDetectChanges();
        await restored.whenStable();
        expect([...restored.componentInstance.expandedSeries()]).toEqual(['Renamed']);
    });

    it('renders a cover or placeholder and only offers series navigation for a series', () => {
        page.querySelector<HTMLButtonElement>('[aria-label="Switch to grid view"]')!.click();
        fixture.detectChanges();
        const [first, second] = page.querySelectorAll('.item-card');
        expect(first.querySelector('app-cover span')).toBeTruthy();
        expect(second.querySelector('img')?.src).toContain('cover.jpg');
        expect(second.querySelector('.series-button')).toBeNull();
    });

    it('filters by type from a row without editing it', () => {
        const chip = page.querySelector<HTMLButtonElement>('.item-type-chip')!;
        chip.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
        chip.click();
        fixture.detectChanges();
        expect(navigate).not.toHaveBeenCalled();
        expect(list).toHaveBeenLastCalledWith({ itemType: ItemTypes.Book });
        expect(chip.getAttribute('aria-pressed')).toBe('true');
    });

    function selectFilter(field: string, label: string) {
        page.querySelector<HTMLElement>(`.${field}-select mat-select`)!.click();
        fixture.detectChanges();
        const options = Array.from(document.querySelectorAll<HTMLElement>('mat-option'));
        options.find((option) => option.textContent.trim() === label)!.click();
        fixture.detectChanges();
    }

    it('updates the alphabet rail buttons and counts when filtering by shelf status', () => {
        function railButtons() {
            return Array.from(page.querySelectorAll('app-alpha-rail button'), (button) => ({
                letter: button.textContent.trim(),
                label: button.getAttribute('aria-label'),
            }));
        }

        expect(railButtons()).toEqual([
            { letter: 'A', label: 'A, 1 items' },
            { letter: 'B', label: 'B, 1 items' },
        ]);

        list.mockReturnValue(
            of([book, { ...book, id: '2', title: 'arrival' }, { ...book, id: '3', title: '1984' }]),
        );
        selectFilter('shelf-status', 'On shelf');
        expect(list).toHaveBeenLastCalledWith({ shelfStatus: ShelfStatusFilters.On });
        expect(railButtons()).toEqual([
            { letter: 'A', label: 'A, 2 items' },
            { letter: '#', label: '#, 1 items' },
        ]);
    });

    it('clears and hides reading status when switching to games', () => {
        selectFilter('status', 'Reading');
        selectFilter('type', 'Game');
        expect(page.querySelector('.status-select')).toBeNull();
        expect(list).toHaveBeenLastCalledWith({ itemType: ItemTypes.Game });
    });

    it('exports with the selected filters', () => {
        const download = vi
            .spyOn(HTMLAnchorElement.prototype, 'click')
            .mockImplementation(() => {});
        selectFilter('type', 'Book');
        selectFilter('status', 'Reading');
        selectFilter('shelf-status', 'On shelf');
        TestBed.inject(LibraryActionsService).requestExport();
        expect(exportCsv).toHaveBeenCalledWith({
            itemType: ItemTypes.Book,
            status: BookStatus.Reading,
            shelfStatus: ShelfStatusFilters.On,
        });
        expect(download).toHaveBeenCalled();
        expect(notification.info).toHaveBeenCalledWith('Library exported successfully');
    });

    it('shows an error without downloading when export fails', () => {
        exportCsv.mockReturnValue(throwError(() => new Error('fail')));
        const download = vi.spyOn(HTMLAnchorElement.prototype, 'click');
        TestBed.inject(LibraryActionsService).requestExport();
        expect(notification.error).toHaveBeenCalledWith('Failed to export library');
        expect(download).not.toHaveBeenCalled();
    });

    it('bounds the alphabetical page and jumps directly to a later letter', () => {
        const c = fixture.componentInstance;
        c.width.set(390);
        c.items.set([
            ...Array.from({ length: 21 }, (_, i) => ({ ...book, id: String(i), title: 'A' + i })),
            { ...book, id: 'last', title: 'Zodiac' },
        ]);
        expect(c.letterCounts()).toEqual([
            { letter: 'A', count: 21 },
            { letter: 'Z', count: 1 },
        ]);
        expect(c.groupedItems()[0].items).toHaveLength(8);
        c.scrollToLetter('Z');
        expect(c.currentPage()).toBe(3);
        expect(c.groupedItems().map((group) => group.items.length)).toEqual([5, 1]);
        expect(c.groupedItems()[1].items[0].title).toBe('Zodiac');
    });

    it('shows a different detail for each reading filter without a repeated status column', async () => {
        const buttons = page.querySelectorAll<HTMLButtonElement>('.tabs button');
        expect(Array.from(buttons, (b) => b.textContent.trim())).toEqual([
            'All books',
            'Reading',
            'Up next',
            'Finished',
        ]);
        for (const [i, heading] of ['Published', 'Progress', 'Length', 'Your rating'].entries()) {
            fixture.componentInstance.page.set(2);
            buttons[i].click();
            await fixture.whenStable();
            expect(fixture.componentInstance.page()).toBe(1);
            expect(buttons[i].getAttribute('aria-pressed')).toBe('true');
            expect(page.querySelector('th.metric')?.textContent.trim()).toBe(heading);
        }
        expect(list).toHaveBeenLastCalledWith({ status: BookStatus.Read });
    });
});
