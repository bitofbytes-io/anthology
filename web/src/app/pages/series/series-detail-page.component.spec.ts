import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { MatDialog } from '@angular/material/dialog';
import { BehaviorSubject, of, Subject } from 'rxjs';

import { SeriesDetailPageComponent } from './series-detail-page.component';
import { SeriesService } from '../../services/series.service';

describe(SeriesDetailPageComponent.name, () => {
    it.each(['Earthsea', 'Dune'])('handles a pending rename after returning to %s', (current) => {
        const navigate = vi.fn();
        const update = new Subject<{ seriesName: string }>();
        const queryParams = new BehaviorSubject({ name: 'Earthsea' });
        const route = {
            queryParams,
            snapshot: { queryParamMap: { get: () => queryParams.value.name } },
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
                            afterClosed: () => of({ action: 'save', newName: 'New name' }),
                        }),
                    },
                },
                { provide: SeriesService, useValue: { get, update: () => update } },
            ],
        });
        const page = TestBed.createComponent(SeriesDetailPageComponent).componentInstance;
        page.ngOnInit();
        page.openEditDialog();
        queryParams.next({ name: 'Dune' });
        if (current === 'Earthsea') {
            queryParams.next({ name: current });
            expect(page.loading()).toBe(true);
        }
        update.next({ seriesName: 'New name' });
        update.complete();
        if (current === 'Earthsea') {
            queryParams.next({ name: 'New name' });
            pending.next({ seriesName: 'Earthsea' });
            expect(get).toHaveBeenCalledTimes(3);
        }
        expect(page.loading()).toBe(false);
        expect(page.series()?.seriesName).toBe(current === 'Earthsea' ? 'New name' : current);
        expect(navigate).toHaveBeenCalledTimes(current === 'Earthsea' ? 1 : 0);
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
                { provide: ActivatedRoute, useValue: { queryParams: of({ name: 'Earthsea' }) } },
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
