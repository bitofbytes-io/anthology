import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject } from 'rxjs';
import { ItemService } from '../../../services/item.service';
import { ShelfService } from '../../../services/shelf.service';
import { NotificationService } from '../../../services/notification.service';
import { ShelvesPageComponent } from './shelves-page.component';

describe('Shelf placement', () => {
    it('offers unshelved books and prevents duplicate placement while the chosen slot saves', () => {
        const book = { id: 'book', title: 'The Hobbit', itemType: 'book' };
        const shelf = { id: 'shelf', name: 'Living room' };
        const destination = { shelf, slots: [{ id: 'slot', rowIndex: 1, colIndex: 1 }] };
        const list = vi.fn().mockReturnValue(of([book]));
        const pending = new Subject<typeof destination>();
        const assignItem = vi.fn().mockReturnValue(pending);
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                { provide: ItemService, useValue: { list } },
                { provide: NotificationService, useValue: { success: vi.fn() } },
                {
                    provide: ShelfService,
                    useValue: {
                        list: () => of([{ shelf }]),
                        get: () => of(destination),
                        assignItem,
                    },
                },
            ],
        });
        const fixture = TestBed.createComponent(ShelvesPageComponent);
        const page = fixture.componentInstance;
        fixture.detectChanges();
        expect(list).toHaveBeenCalledWith({ itemType: 'book', shelfStatus: 'off' });
        page.togglePlacement();
        page.chooseShelf('shelf');
        page.selectedSlot.set('removed');
        page.place(page.books()![0]);
        expect(assignItem).not.toHaveBeenCalled();
        page.selectedSlot.set('slot');
        page.place(page.books()![0]);
        page.place(page.books()![0]);
        expect(assignItem).toHaveBeenCalledTimes(1);
        expect(assignItem).toHaveBeenCalledWith('shelf', 'slot', 'book', {
            requireUnshelved: true,
        });
        expect(page.canDeactivate()).toBe(false);
        pending.next(destination);
        pending.complete();
        expect(page.canDeactivate()).toBe(true);
        expect(page.books()).toEqual([]);
        page.togglePlacement();
        expect(page.selectedSlot()).toBe('');
    });
});
