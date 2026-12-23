import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { BookDetailsComponent } from '../../items/book-details.component';
import { of, Subject, throwError } from 'rxjs';
import { ItemService } from '../../../services/item.service';
import { ShelfService } from '../../../services/shelf.service';
import { NotificationService } from '../../../services/notification.service';
import { ShelvesPageComponent } from './shelves-page.component';

describe('Shelf placement', () => {
    const book = { id: 'book', title: 'The Hobbit', creator: 'Tolkien', itemType: 'book' };
    const other = { ...book, id: 'other', title: 'Dune', creator: 'Herbert' };
    const shelf = { id: 'shelf', name: 'Living room', photoUrl: 'living.jpg' };
    const slot = {
        id: 'slot',
        rowIndex: 1,
        colIndex: 1,
        xStartNorm: 0.4,
        xEndNorm: 1,
        yStartNorm: 0.5,
        yEndNorm: 1,
    };
    const destination = { shelf, slots: [{ ...slot, id: 'first', rowIndex: 0 }, slot] };

    function setup() {
        const list = vi.fn().mockReturnValue(of([other, book]));
        const get = vi.fn().mockReturnValue(of(destination));
        const pending = new Subject<typeof destination>();
        const assignItem = vi.fn().mockReturnValue(pending);
        const notification = { success: vi.fn(), warn: vi.fn(), error: vi.fn() };
        const listShelves = vi.fn().mockReturnValue(of([{ shelf, slotCount: 2, itemCount: 0 }]));
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                { provide: ItemService, useValue: { list } },
                { provide: NotificationService, useValue: notification },
                { provide: ShelfService, useValue: { list: listShelves, get, assignItem } },
            ],
        });
        const fixture = TestBed.createComponent(ShelvesPageComponent);
        const page = fixture.componentInstance;
        const root: HTMLElement = fixture.nativeElement;
        fixture.detectChanges();
        function click(selector: string) {
            root.querySelector<HTMLElement>(selector)!.click();
            fixture.detectChanges();
        }
        click('.desk-action');
        page.bookSearch.set('Tolkien');
        fixture.detectChanges();
        click('.book button');
        function loadPhoto() {
            root.querySelector('app-shelf-canvas img')!.dispatchEvent(new Event('load'));
            fixture.detectChanges();
        }
        return {
            loadPhoto,
            page,
            root,
            click,
            list,
            get,
            assignItem,
            pending,
            notification,
            listShelves,
            fixture,
        };
    }

    it('opens the room picker from an off-shelf book and rejects stale links', async () => {
        const notification = { warn: vi.fn() };
        const list = vi
            .fn()
            .mockReturnValueOnce(of([other, book]))
            .mockReturnValueOnce(of([other]));
        TestBed.configureTestingModule({
            providers: [
                provideRouter([
                    { path: 'items/:id', component: BookDetailsComponent },
                    { path: 'shelves', component: ShelvesPageComponent },
                ]),
                { provide: ItemService, useValue: { get: () => of(book), list } },
                { provide: ShelfService, useValue: { list: () => of([{ shelf }]) } },
                { provide: NotificationService, useValue: notification },
            ],
        });
        const harness = await RouterTestingHarness.create('/items/book');
        const link = harness.routeNativeElement!.querySelector('a[href="/shelves?place=book"]')!;
        const url = link.getAttribute('href')!;
        const page = await harness.navigateByUrl(url, ShelvesPageComponent);
        await harness.fixture.whenStable();
        expect(page.selectedBook()).toEqual(book);
        expect(page.booksOpen()).toBe(true);
        expect(TestBed.inject(Router).url).toBe('/shelves');
        await harness.navigateByUrl('/items/book');
        const stale = await harness.navigateByUrl(url, ShelvesPageComponent);
        expect(stale.selectedBook()).toBeNull();
        expect(notification.warn).toHaveBeenCalledOnce();
    });

    it('picks the book first, then places it only in the clicked photo box', () => {
        const {
            page,
            root,
            click,
            list,
            get,
            assignItem,
            pending,
            listShelves,
            fixture,
            loadPhoto,
        } = setup();
        expect(list).toHaveBeenCalledWith({ itemType: 'book', shelfStatus: 'off' });
        expect(root.querySelector('h1')?.textContent).toContain('Choose a room');
        expect(root.querySelector('.placement')?.textContent).toContain(book.title);
        expect(get).not.toHaveBeenCalled();
        click('button.shelf-card');
        expect(get).toHaveBeenCalledWith('shelf');
        expect(root.querySelector('select')).toBeNull();
        expect(root.querySelector('app-shelf-canvas img')?.getAttribute('src')).toBe(
            shelf.photoUrl,
        );
        expect(root.querySelector('button.slot')).toBeNull();
        loadPhoto();
        page.place('removed');
        expect(assignItem).not.toHaveBeenCalled();
        click('button[aria-label="Place book in row 2, column 2"]');
        page.place('first');
        root.querySelector('app-shelf-canvas img')!.dispatchEvent(new Event('error'));
        expect(TestBed.inject(NotificationService).error).not.toHaveBeenCalled();
        page.cancelPlacement();
        expect(page.selectedBook()?.id).toBe(book.id);
        expect(assignItem).toHaveBeenCalledTimes(1);
        expect(assignItem).toHaveBeenCalledWith('shelf', 'slot', 'book', {
            requireUnshelved: true,
        });
        expect(page.canDeactivate()).toBe(false);
        pending.next(destination);
        pending.complete();
        fixture.detectChanges();
        expect(page.canDeactivate()).toBe(true);
        expect(page.books()).toEqual([other]);
        expect(listShelves).toHaveBeenCalledTimes(2);
        expect(root.querySelectorAll('.book')).toHaveLength(1);
        expect(root.querySelector('.book')?.textContent).toContain('Dune');
        expect(root.querySelector('a.shelf-card')?.getAttribute('href')).toBe('/shelves/shelf');
    });

    it('keeps the book when changing rooms and cancels a pending room load without writing', () => {
        const { click, get, page, assignItem, root } = setup();
        get.mockReturnValueOnce(of({ shelf, slots: [] }));
        click('button.shelf-card');
        expect(root.querySelector('app-shelf-canvas')).toBeNull();
        expect(root.textContent).toContain('Edit layout');
        click('.placement button');
        expect(page.selectedBook()?.id).toBe(book.id);
        const late = new Subject<typeof destination>();
        get.mockReturnValueOnce(late);
        click('button.shelf-card');
        click('.shelf-heading button');
        late.next(destination);
        expect(page.destination()).toBeNull();
        expect(page.selectedBook()).toBeNull();
        expect(page.bookSearch()).toBe('Tolkien');
        expect(assignItem).not.toHaveBeenCalled();
    });

    it('allows retry after load or write failure without losing the book', () => {
        const { click, get, page, assignItem, notification, root, fixture, loadPhoto } = setup();
        get.mockReturnValueOnce(throwError(() => new Error('offline')));
        click('button.shelf-card');
        click('button.shelf-card');
        root.querySelector('app-shelf-canvas img')!.dispatchEvent(new Event('error'));
        fixture.detectChanges();
        expect(root.querySelector('button.slot')).toBeNull();
        click('button.shelf-card');
        loadPhoto();
        assignItem.mockReturnValueOnce(throwError(() => ({ status: 500 })));
        click('button.slot');
        expect(page.canDeactivate()).toBe(true);
        expect(notification.error).toHaveBeenCalledTimes(3);
        click('button.slot');
        expect(assignItem).toHaveBeenCalledTimes(2);
        expect(page.selectedBook()?.id).toBe(book.id);
    });

    it('refreshes both lists after a conflict instead of moving an already placed book', () => {
        const {
            click,
            page,
            assignItem,
            notification,
            list,
            listShelves,
            fixture,
            root,
            loadPhoto,
        } = setup();
        const refreshed = new Subject<(typeof other)[]>();
        list.mockReturnValueOnce(refreshed);
        assignItem.mockReturnValueOnce(throwError(() => ({ status: 409 })));
        click('button.shelf-card');
        loadPhoto();
        click('button.slot');
        expect(root.querySelector('h2')).toBeNull();
        refreshed.next([other]);
        fixture.detectChanges();
        expect(document.activeElement).toBe(root.querySelector('h2'));
        expect(notification.warn).toHaveBeenCalledOnce();
        expect(assignItem).toHaveBeenCalledOnce();
        expect(listShelves).toHaveBeenCalledTimes(2);
        expect(page.books()).toEqual([other]);
        expect(page.selectedBook()).toBeNull();
        expect(page.destination()).toBeNull();
    });
});
