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

    function render(expanded = false) {
        const fixture = TestBed.createComponent(ItemsSeriesViewComponent);
        const component = fixture.componentInstance;
        component.seriesData = signal([series]);
        component.expandedSeries = signal(new Set(expanded ? [series.seriesName] : []));
        fixture.detectChanges();
        return { component, page: fixture.nativeElement as HTMLElement };
    }

    it('shows status and offers details and missing volumes on expansion', () => {
        const { component, page } = render();
        const toggle = vi.fn();
        const details = vi.fn();
        const add = vi.fn();
        component.seriesToggled.subscribe(toggle);
        component.viewSeriesDetail.subscribe(details);
        component.addMissingVolume.subscribe(add);

        expect(page.querySelector('.status-incomplete')?.textContent).toContain('Incomplete');
        page.querySelector<HTMLElement>('mat-expansion-panel-header')!.click();
        expect(toggle).toHaveBeenCalledWith({ name: 'Islands', expanded: true });
        page.querySelector<HTMLButtonElement>('.series-actions button')!.click();
        expect(details).toHaveBeenCalledWith('Islands');
        page.querySelector<HTMLButtonElement>('.add-button')!.click();
        expect(add).toHaveBeenCalledWith({ seriesName: 'Islands', volumeNumber: 2 });
        expect(toggle).toHaveBeenCalledTimes(1);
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
