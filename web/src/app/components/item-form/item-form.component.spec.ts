import { SimpleChange } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { ItemFormComponent } from './item-form.component';
import { Item, BookStatus, Formats } from '../../models';
import { SeriesService } from '../../services/series.service';

describe(ItemFormComponent.name, () => {
    const mockSeriesService = {
        list: () => of({ series: [], standaloneItems: [] }),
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

    it('populates form fields when an item input is provided', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        const existing: Item = {
            id: '1',
            title: 'Neuromancer',
            creator: 'William Gibson',
            itemType: 'book',
            releaseYear: 1984,
            pageCount: 271,
            isbn13: '9780441569595',
            isbn10: '0441569595',
            description: 'Cyberpunk classic',
            coverImage: 'https://example.com/cover.jpg',
            notes: 'Cyberpunk classic',
            createdAt: new Date().toISOString(),
            updatedAt: new Date().toISOString(),
        };

        component.item = existing;
        component.ngOnChanges({
            item: new SimpleChange(null, existing, false),
        });

        expect(component.form.value).toEqual(
            expect.objectContaining({
                title: 'Neuromancer',
                creator: 'William Gibson',
                itemType: 'book',
                releaseYear: 1984,
                pageCount: 271,
                isbn13: '9780441569595',
                isbn10: '0441569595',
                description: 'Cyberpunk classic',
                coverImage: 'https://example.com/cover.jpg',
                notes: 'Cyberpunk classic',
            }),
        );
    });

    it('marks controls as touched when attempting to submit invalid form', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        component.form.patchValue({ title: '' });
        component.submit();

        expect(component.form.get('title')?.touched).toBe(true);
        expect(component.form.valid).toBe(false);
    });

    it('emits normalized form values on submit', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        const saveSpy = vi.fn();
        component.save.subscribe(saveSpy);

        component.form.setValue({
            title: 'Arrival',
            creator: 'Denis Villeneuve',
            itemType: 'movie',
            releaseYear: null,
            pageCount: null,
            currentPage: null,
            isbn13: '',
            isbn10: '',
            description: '',
            coverImage: '',
            format: Formats.Unknown,
            genre: '',
            rating: null,
            retailPriceUsd: null,
            googleVolumeId: '',
            platform: '',
            ageGroup: '',
            playerCount: '',
            readingStatus: BookStatus.None,
            readAt: null,
            notes: '',
            seriesName: '',
            volumeNumber: null,
            totalVolumes: null,
        });

        component.submit();

        expect(saveSpy).toHaveBeenCalledWith(
            expect.objectContaining({
                title: 'Arrival',
                releaseYear: null,
                pageCount: null,
            }),
        );
    });

    it('includes the cleared genre when saving a book', () => {
        const component = createComponent().componentInstance;
        component.mode = 'edit';
        const saveSpy = vi.fn();
        component.save.subscribe(saveSpy);
        component.form.patchValue({ title: 'Neuromancer', genre: 'FICTION' });

        component.form.patchValue({ genre: '' });
        component.submit();

        expect(saveSpy).toHaveBeenCalledWith(expect.objectContaining({ genre: '' }));
    });

    it('clears the release year field when requested', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        component.form.patchValue({ releaseYear: 2020 });

        component.clearReleaseYear();

        expect(component.form.get('releaseYear')?.value).toBeNull();
    });

    it.each([
        ['currentPage', 'pageCount', 'maxPages', 150],
        ['volumeNumber', 'totalVolumes', 'exceedsTotal', null],
    ] as const)('revalidates %s when its total changes', (field, total, error, corrected) => {
        const component = createComponent().componentInstance;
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
        expect(saveSpy).not.toHaveBeenCalled();

        component.form.patchValue({ [total]: corrected });
        expect(component.form.valid).toBe(true);

        component.submit();
        expect(saveSpy).toHaveBeenCalledTimes(1);
    });

    it('sets cover error when onCoverErrorSet is called', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        component.onCoverErrorSet('Test error');

        expect(component.coverImageError).toBe('Test error');
    });

    it('clears cover error when onCoverErrorCleared is called', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        component.coverImageError = 'Some error';

        component.onCoverErrorCleared();

        expect(component.coverImageError).toBeNull();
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
