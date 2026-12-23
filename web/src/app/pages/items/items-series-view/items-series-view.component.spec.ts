import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { ItemsSeriesViewComponent } from './items-series-view.component';
import { Item, SeriesSummary } from '../../../models';

describe(ItemsSeriesViewComponent.name, () => {
    const item = { id: '1', title: 'Book One', seriesName: 'Islands' } as Item;
    const series: SeriesSummary = {
        seriesName: 'Islands',
        ownedCount: 1,
        status: 'incomplete',
        items: [item],
        missingVolumes: [2],
    };

    function render(expanded = false, data = series) {
        const fixture = TestBed.createComponent(ItemsSeriesViewComponent);
        const component = fixture.componentInstance;
        component.seriesData = signal([data]);
        component.expandedSeries = signal(new Set(expanded ? [series.seriesName] : []));
        fixture.detectChanges();
        return { fixture, component, page: fixture.nativeElement as HTMLElement };
    }

    it('shows status and offers details and missing volumes on expansion', () => {
        const { fixture, component, page } = render();
        const toggle = vi.fn();
        const details = vi.fn();
        const add = vi.fn();
        component.seriesToggled.subscribe(toggle);
        component.viewSeriesDetail.subscribe(details);
        component.addMissingVolume.subscribe(add);

        expect(page.querySelector('.status-incomplete')?.textContent).toContain('Incomplete');
        expect(page.querySelector('.item-card')).toBeNull();
        page.querySelector<HTMLElement>('mat-expansion-panel-header')!.click();
        fixture.detectChanges();
        expect(toggle).toHaveBeenCalledWith({ name: 'Islands', expanded: true });
        page.querySelector<HTMLButtonElement>('.series-actions button')!.click();
        expect(details).toHaveBeenCalledWith('Islands');
        page.querySelector<HTMLButtonElement>('.add-button')!.click();
        expect(add).toHaveBeenCalledWith({ seriesName: 'Islands', volumeNumber: 2 });
        expect(toggle).toHaveBeenCalledTimes(1);
    });

    it('explains gap-free numbering without guessing the total or counting extra copies', () => {
        const { page } = render(false, {
            ...series,
            ownedCount: 3,
            missingCount: 0,
            missingVolumes: [],
            status: 'unknown',
            items: [
                { ...item, volumeNumber: 2 },
                { ...item, id: '2', volumeNumber: 1 },
                { ...item, id: '3', volumeNumber: 1 },
            ],
        });
        expect(page.textContent).toContain('3 owned');
        expect(page.textContent).toContain('No gaps through Vol. 2');
        expect(page.textContent).not.toContain('0 missing');
        expect(page.querySelector('.status-complete')).toBeNull();
    });

    it('selects the volume on Enter only when the card itself is activated', () => {
        const { component, page } = render(true);
        const selected = vi.fn();
        component.itemSelected.subscribe(selected);
        const card = page.querySelector<HTMLElement>('.item-card')!;
        const nestedEnter = new KeyboardEvent('keydown', {
            key: 'Enter',
            bubbles: true,
            cancelable: true,
        });
        card.querySelector('button')!.dispatchEvent(nestedEnter);
        expect(nestedEnter.defaultPrevented).toBe(false);
        expect(selected).not.toHaveBeenCalled();
        card.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
        expect(selected).toHaveBeenCalledWith(item);
    });
});
