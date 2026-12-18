import { itemChanges } from '../../models/item-form';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { ItemFormComponent } from './item-form.component';
import { Item, BookStatus } from '../../models';
import { SeriesService } from '../../services/series.service';

describe(ItemFormComponent.name, () => {
    const mockSeriesService = {
        list: () => of({ series: [] }),
    };

    beforeEach(async () => {
        await TestBed.configureTestingModule({
            imports: [ItemFormComponent],
            providers: [{ provide: SeriesService, useValue: mockSeriesService }],
        }).compileComponents();
    });

    function createComponent() {
        const fixture = TestBed.createComponent(ItemFormComponent);
        fixture.detectChanges();
        return fixture;
    }

    const book: Item = {
        id: '1',
        title: 'Neuromancer',
        creator: 'William Gibson',
        itemType: 'book',
        notes: 'Original',
        coverImage: 'http://example.test/legacy.jpg',
        releaseYear: 1984,
        createdAt: '',
        updatedAt: '',
    };

    it('keeps unsaved changes during a refresh and omits untouched legacy fields', () => {
        const fixture = createComponent();
        fixture.componentRef.setInput('mode', 'edit');
        fixture.componentRef.setInput('item', book);
        fixture.detectChanges();
        const form = fixture.componentInstance;
        const title = fixture.nativeElement.querySelector('input[formControlName=title]');
        expect(title.value).toBe(book.title);
        title.value = 'Changed';
        title.dispatchEvent(new Event('input'));
        form.clearReleaseYear();
        const refreshed = { ...book, notes: 'Updated in another tab', genre: 'FICTION' as const };
        fixture.componentRef.setInput('item', refreshed);
        fixture.detectChanges();
        expect(title.value).toBe('Changed');
        expect(form.form.get('notes')?.value).toBe(refreshed.notes);
        const save = vi.fn();
        form.save.subscribe((value) => save(itemChanges(refreshed, value)));
        form.submit();
        expect(save).toHaveBeenCalledExactlyOnceWith({ title: 'Changed', releaseYear: null });
        form.form.patchValue({ title: book.title, coverImage: '', genre: '' });
        form.submit();
        expect(save).toHaveBeenLastCalledWith({ coverImage: '', genre: '', releaseYear: null });
    });

    it('blocks fractional numbers only while the corresponding control applies', () => {
        const form = createComponent().componentInstance;
        const save = vi.fn();
        form.save.subscribe(save);
        form.form.patchValue({ title: 'Example', rating: 7.5, pageCount: 0 });
        form.submit();
        expect(form.form.get('rating')?.hasError('integer')).toBe(true);
        expect(save).not.toHaveBeenCalled();
        form.form.patchValue({ itemType: 'movie' });
        form.submit();
        expect(save).toHaveBeenCalledOnce();
        form.form.patchValue({ itemType: 'book' });
        expect(form.form.invalid).toBe(true);
    });

    it('marks controls as touched when attempting to submit invalid form', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        component.form.patchValue({ title: '' });
        component.submit();

        expect(component.form.get('title')?.touched).toBe(true);
        expect(component.form.valid).toBe(false);
    });

    it.each([
        ['currentPage', 'pageCount', 'maxPages', 150],
        ['volumeNumber', 'totalVolumes', 'exceedsTotal', null],
    ] as const)('revalidates %s when its total changes', (field, total, error, corrected) => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        const saveSpy = vi.fn();
        component.save.subscribe(saveSpy);
        component.form.patchValue({
            title: 'Test Book',
            readingStatus: BookStatus.Reading,
            [field]: 150,
            [total]: 100,
        });

        component.submit();
        expect(component.form.get(field)?.hasError(error)).toBe(true);
        fixture.detectChanges();
        expect(
            fixture.nativeElement.querySelector(`input[formControlName="${field}"]`),
        ).toBeTruthy();
        expect(saveSpy).not.toHaveBeenCalled();

        component.form.patchValue({ [total]: corrected });
        expect(component.form.valid).toBe(true);

        component.submit();
        expect(saveSpy).toHaveBeenCalledTimes(1);
    });

    it('shows errors from the cover upload control', () => {
        const fixture = createComponent();
        const input = fixture.nativeElement.querySelector('input[type=file]');
        Object.defineProperty(input, 'files', {
            value: [new File(['invalid'], 'not-an-image.txt')],
        });
        input.dispatchEvent(new Event('change'));
        fixture.detectChanges();
        expect(fixture.nativeElement.querySelector('.cover-error')?.textContent).toContain(
            'Only image files',
        );
    });

    it('bounds both series fields at 200', () => {
        const fixture = TestBed.createComponent(ItemFormComponent);
        for (const field of ['volumeNumber', 'totalVolumes']) {
            const control = fixture.componentInstance.form.get(field)!;
            control.setValue(200);
            expect(control.hasError('max')).toBe(false);
            control.setValue(201);
            expect(control.hasError('max')).toBe(true);
        }
    });
});
