import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { ItemService } from '../../services/item.service';
import { BookDetailsComponent } from './book-details.component';

describe('Book details', () => {
    it('refreshes untouched fields and shelf placement while preserving local drafts', () => {
        const book = {
            id: 'book',
            itemType: 'book',
            title: 'One',
            notes: 'Original',
            readingStatus: 'reading',
            currentPage: 5,
        };
        const update = vi
            .fn()
            .mockReturnValueOnce(of({ ...book, notes: 'Another tab', currentPage: 8, rating: 9 }))
            .mockReturnValueOnce(of({ ...book, notes: 'Another tab', currentPage: 10, rating: 8 }));
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                {
                    provide: ItemService,
                    useValue: {
                        get: () => of({ ...book, shelfPlacement: { shelfName: 'Office' } }),
                        update,
                    },
                },
            ],
        });
        const page = TestBed.createComponent(BookDetailsComponent).componentInstance;
        page.setRating('9');
        expect(page.notes()).toBe('Another tab');
        expect(page.page()).toBe('8');
        expect(page.book()?.shelfPlacement).toBeUndefined();
        expect(page.canDeactivate()).toBe(true);
        page.notes.set('Typed here');
        page.page.set('12');
        page.setRating('8');
        expect(page.notes()).toBe('Typed here');
        expect(page.page()).toBe('12');
    });

    it('keeps a rejected page visible when the book was finished elsewhere', () => {
        const book = {
            id: 'book',
            itemType: 'book',
            title: 'One',
            notes: '',
            readingStatus: 'reading',
            currentPage: 5,
        };
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                {
                    provide: ItemService,
                    useValue: {
                        get: () => of(book),
                        update: () => of({ ...book, readingStatus: 'read', currentPage: null }),
                    },
                },
            ],
        });
        const fixture = TestBed.createComponent(BookDetailsComponent);
        const page = fixture.componentInstance;
        page.page.set('65');
        page.updatePage();
        fixture.detectChanges();
        expect(page.status()).toBe('read');
        expect(page.page()).toBe('65');
        expect(page.error()).toContain('changed elsewhere');
        expect(fixture.nativeElement.textContent).toContain('Page 65 is unsaved');
    });

    it('protects unsaved notes when navigating away or reloading', () => {
        const book = { id: '1', itemType: 'book', title: 'A book', notes: 'Original' };
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                { provide: ItemService, useValue: { get: () => of(book) } },
            ],
        });
        const page = TestBed.createComponent(BookDetailsComponent).componentInstance;
        const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
        try {
            expect(page.canDeactivate()).toBe(true);
            page.notes.set('Another thought');
            expect(page.canDeactivate()).toBe(false);
            const event = new Event('beforeunload', { cancelable: true }) as BeforeUnloadEvent;
            page.beforeUnload(event);
            expect(event.defaultPrevented).toBe(true);
            page.notes.set(book.notes);
            expect(page.canDeactivate()).toBe(true);
            expect(confirm).toHaveBeenCalledTimes(1);
        } finally {
            confirm.mockRestore();
        }
    });

    it('sends only the changed page and retains the typed value after a failed save', () => {
        const book = {
            id: 'book',
            itemType: 'book',
            title: 'The Hobbit',
            creator: 'J. R. R. Tolkien',
            pageCount: 310,
            currentPage: 124,
            readingStatus: 'reading',
            notes: 'note',
            rating: 9,
            seriesName: 'Middle-earth',
        };
        const update = vi
            .fn()
            .mockReturnValueOnce(throwError(() => new Error('offline')))
            .mockReturnValueOnce(of({ ...book, currentPage: 150 }));
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                { provide: ItemService, useValue: { get: () => of(book), update } },
            ],
        });
        const fixture = TestBed.createComponent(BookDetailsComponent);
        fixture.detectChanges();
        expect(fixture.nativeElement.textContent).toContain('40%');
        const [rating, status] = fixture.nativeElement.querySelectorAll('select');
        expect(rating.value).toBe('9');
        expect(status.value).toBe('reading');
        const page = fixture.componentInstance;
        page.page.set('150');
        page.updatePage();
        expect(page.error()).toBeTruthy();
        expect(page.page()).toBe('150');
        expect(page.book()?.currentPage).toBe(124);
        page.updatePage();
        expect(update).toHaveBeenLastCalledWith('book', { currentPage: 150 });
        expect(page.book()).toEqual({ ...book, currentPage: 150 });
    });
});
