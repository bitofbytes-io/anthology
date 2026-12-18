import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, Router } from '@angular/router';
import { MatDialog } from '@angular/material/dialog';
import { BehaviorSubject, of, Subject } from 'rxjs';

import { SeriesDetailPageComponent } from './series-detail-page.component';
import { SeriesService } from '../../services/series.service';

describe(SeriesDetailPageComponent.name, () => {
    it.each([
        ['Earthsea', 'New name'],
        [' Earthsea ', 'Earthsea'],
        ['Dune', 'New name'],
    ])('handles a pending rename after returning to %s with result %s', (current, renamed) => {
        const sameSeries = current.trim() === 'Earthsea';
        const navigate = vi.fn();
        const update = new Subject<{ seriesName: string }>();
        const queryParamMap = new BehaviorSubject(convertToParamMap({ name: ' Earthsea ' }));
        const route = {
            queryParamMap,
            get snapshot() {
                return { queryParamMap: queryParamMap.value };
            },
        };
        const pending = new Subject<{ seriesName: string }>();
        const get = vi
            .fn()
            .mockReturnValueOnce(of({ seriesName: 'Earthsea' }))
            .mockReturnValueOnce(of({ seriesName: 'Dune' }))
            .mockReturnValue(pending);
        TestBed.configureTestingModule({
            providers: [
                { provide: ActivatedRoute, useValue: route },
                { provide: Router, useValue: { navigate } },
                {
                    provide: MatDialog,
                    useValue: {
                        open: () => ({
                            afterClosed: () => of({ action: 'save', newName: renamed }),
                        }),
                    },
                },
                { provide: SeriesService, useValue: { get, update: () => update } },
            ],
        });
        const page = TestBed.createComponent(SeriesDetailPageComponent).componentInstance;
        page.ngOnInit();
        page.openEditDialog();
        expect(get).toHaveBeenCalledWith('Earthsea');
        queryParamMap.next(convertToParamMap({ name: 'Dune' }));
        if (sameSeries) {
            queryParamMap.next(convertToParamMap({ name: current }));
            expect(page.loading()).toBe(true);
        }
        update.next({ seriesName: renamed });
        update.complete();
        if (sameSeries) {
            pending.next({ seriesName: 'Stale' });
            if (renamed !== current.trim())
                queryParamMap.next(convertToParamMap({ name: renamed }));
            expect(get).toHaveBeenCalledTimes(3);
        }
        expect(page.loading()).toBe(false);
        expect(page.series()?.seriesName).toBe(sameSeries ? renamed : current);
        expect(navigate).toHaveBeenCalledTimes(sameSeries ? 1 : 0);
    });

    it('renders the series status and opens the add form for the missing volume', () => {
        const navigate = vi.fn();
        const series = {
            seriesName: 'Earthsea',
            status: 'incomplete',
            ownedCount: 1,
            missingVolumes: [2],
        };
        TestBed.configureTestingModule({
            providers: [
                {
                    provide: ActivatedRoute,
                    useValue: { queryParamMap: of(convertToParamMap({ name: 'Earthsea' })) },
                },
                { provide: Router, useValue: { navigate } },
                { provide: SeriesService, useValue: { get: () => of(series) } },
            ],
        });
        const fixture = TestBed.createComponent(SeriesDetailPageComponent);
        fixture.detectChanges();
        const page = fixture.nativeElement as HTMLElement;
        expect(page.querySelector('.status-incomplete')?.textContent).toContain('Incomplete');
        page.querySelector<HTMLButtonElement>('.missing-volume-card button')!.click();
        expect(navigate).toHaveBeenCalledWith(['/items/add'], {
            queryParams: { prefill: 'series', seriesName: 'Earthsea', volumeNumber: 2 },
        });
    });
});
