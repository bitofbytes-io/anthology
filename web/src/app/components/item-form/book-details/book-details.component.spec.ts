import { TestBed } from '@angular/core/testing';
import { FormBuilder, FormGroup, Validators } from '@angular/forms';
import { of, Subject } from 'rxjs';

import { BookDetailsComponent } from './book-details.component';
import { BookStatus, Formats, SeriesSummary } from '../../../models';
import { SeriesService } from '../../../services/series.service';

describe(BookDetailsComponent.name, () => {
    let form: FormGroup;

    const mockSeriesService = {
        list: () => of({ series: [] as SeriesSummary[] }),
    };

    beforeEach(async () => {
        const fb = new FormBuilder();
        form = fb.group({
            title: ['', [Validators.required]],
            pageCount: [null, [Validators.min(1)]],
            currentPage: [null, [Validators.min(0)]],
            isbn13: [''],
            isbn10: [''],
            description: [''],
            format: [Formats.Unknown],
            genre: [''],
            rating: [null],
            retailPriceUsd: [null],
            googleVolumeId: [''],
            readingStatus: [BookStatus.None],
            readAt: [null],
            seriesName: [''],
            volumeNumber: [null],
            totalVolumes: [null],
        });

        await TestBed.configureTestingModule({
            imports: [BookDetailsComponent],
            providers: [{ provide: SeriesService, useValue: mockSeriesService }],
        }).compileComponents();
    });

    function createComponent(hasSeriesData = false) {
        const fixture = TestBed.createComponent(BookDetailsComponent);
        fixture.componentInstance.form = form;
        fixture.componentInstance.hasSeriesData = hasSeriesData;
        fixture.detectChanges();
        return fixture;
    }

    it.each([
        ['pageCount', 'page count', 400, null],
        ['currentPage', 'current page', 0, null],
        ['rating', 'rating', 8, null],
        ['retailPriceUsd', 'retail price', 19.99, null],
        ['seriesName', 'series name', 'Earthsea', ''],
        ['volumeNumber', 'volume number', 3, null],
        ['totalVolumes', 'total volumes', 7, null],
    ] as const)('clears %s', (field, label, value, cleared) => {
        form.patchValue({ readingStatus: BookStatus.Reading, [field]: value });
        const fixture = createComponent(true);
        fixture.nativeElement
            .querySelector(`button[aria-label="Clear ${label}"]`)
            .dispatchEvent(new Event('click'));
        expect(form.get(field)?.value).toBe(cleared);
    });

    it('clears readAt when status changes from Read', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        form.patchValue({ readingStatus: BookStatus.Read, readAt: new Date() });

        component.onStatusChange(BookStatus.None);

        expect(form.get('readAt')?.value).toBeNull();
    });

    it('clears currentPage when status changes from Reading', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        form.patchValue({ readingStatus: BookStatus.Reading, currentPage: 50 });

        component.onStatusChange(BookStatus.Read);

        expect(form.get('currentPage')?.value).toBeNull();
    });

    it('filters names against the current query when the list arrives late', () => {
        const pending = new Subject<{ series: SeriesSummary[] }>();
        const list = vi.spyOn(mockSeriesService, 'list').mockReturnValueOnce(pending);
        const fixture = createComponent();
        expect(list).not.toHaveBeenCalled();
        fixture.componentInstance.expandSeries(true);
        form.patchValue({ seriesName: 'dune' });
        pending.next({
            series: ['Dune', 'Other'].map((seriesName) => ({
                seriesName,
                ownedCount: 1,
                status: 'unknown',
            })),
        });
        expect(fixture.componentInstance.filteredSeriesNames()).toEqual(['Dune']);
        list.mockRestore();
    });
    it('shows and hides the series fields with the toggle', () => {
        const fixture = createComponent();
        const toggle = fixture.nativeElement.querySelector('[role="switch"]');
        const seriesName = () =>
            fixture.nativeElement.querySelector('[formControlName="seriesName"]');

        expect(seriesName()).toBeNull();
        toggle.click();
        fixture.detectChanges();
        expect(seriesName()).toBeTruthy();
        toggle.click();
        fixture.detectChanges();
        expect(seriesName()).toBeNull();
    });
});
