import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';
import { of } from 'rxjs';

import { SeriesDetailPageComponent } from './series-detail-page.component';
import { SeriesService } from '../../services/series.service';

describe(SeriesDetailPageComponent.name, () => {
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
