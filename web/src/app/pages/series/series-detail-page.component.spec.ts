import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { MatDialog } from '@angular/material/dialog';
import { of, Subject } from 'rxjs';

import { SeriesDetailPageComponent } from './series-detail-page.component';
import { SeriesService } from '../../services/series.service';

describe(SeriesDetailPageComponent.name, () => {
    it.each(['Earthsea', 'Dune'])('handles a pending rename after returning to %s', (current) => {
        const navigate = vi.fn();
        const update = new Subject<{ seriesName: string }>();
        const route = { snapshot: { queryParamMap: { get: () => current } } };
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
                { provide: SeriesService, useValue: { update: () => update } },
            ],
        });
        const page = TestBed.createComponent(SeriesDetailPageComponent).componentInstance;
        const original = { seriesName: 'Earthsea', status: 'unknown' as const, ownedCount: 1 };
        page.series.set(original);
        page.openEditDialog();
        page.series.set({ ...original, seriesName: current });
        update.next({ seriesName: 'New name' });
        update.complete();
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
