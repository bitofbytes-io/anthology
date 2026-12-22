import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { ItemService } from '../../services/item.service';
import { BookDetailsComponent } from './book-details.component';

describe('Book details', () => {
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
