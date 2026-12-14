import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { ItemsSeriesViewComponent } from './items-series-view.component';
import { Item, SeriesSummary } from '../../../models';

describe(ItemsSeriesViewComponent.name, () => {
    beforeEach(async () => {
        await TestBed.configureTestingModule({
            imports: [ItemsSeriesViewComponent],
        }).compileComponents();
    });

    function createComponent() {
        const fixture = TestBed.createComponent(ItemsSeriesViewComponent);
        fixture.componentInstance.seriesData = signal<SeriesSummary[]>([]);
        fixture.componentInstance.expandedSeries = signal<Set<string>>(new Set());
        fixture.detectChanges();
        return fixture;
    }

    it('creates the component', () => {
        const fixture = createComponent();
        expect(fixture.componentInstance).toBeTruthy();
    });

    it('emits seriesToggled when panel is toggled', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        const spy = vi.fn();
        component.seriesToggled.subscribe(spy);

        component.onPanelToggle('Harry Potter');

        expect(spy).toHaveBeenCalledWith('Harry Potter');
    });

    it('selects the volume on Enter only when the card itself is activated', () => {
        const item = { id: 'hp-1', title: 'Book One', seriesName: 'Harry Potter' } as Item;
        const fixture = TestBed.createComponent(ItemsSeriesViewComponent);
        const component = fixture.componentInstance;
        component.seriesData = signal<SeriesSummary[]>([
            { seriesName: 'Harry Potter', ownedCount: 1, status: 'unknown', items: [item] },
        ]);
        component.expandedSeries = signal<Set<string>>(new Set(['Harry Potter']));
        fixture.detectChanges();
        const spy = vi.fn();
        component.itemSelected.subscribe(spy);

        const card = fixture.nativeElement.querySelector('.item-card') as HTMLElement;
        const button = card.querySelector('.series-button') as HTMLButtonElement;
        button.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
        expect(spy).not.toHaveBeenCalled();

        card.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
        expect(spy).toHaveBeenCalledWith(item);
    });

    it('emits addMissingVolume with series name and volume number', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;
        const spy = vi.fn();
        component.addMissingVolume.subscribe(spy);

        component.onAddMissingVolume('Harry Potter', 3);

        expect(spy).toHaveBeenCalledWith({ seriesName: 'Harry Potter', volumeNumber: 3 });
    });

    it('returns correct status class for complete', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusClass('complete')).toBe('status-complete');
    });

    it('returns correct status class for incomplete', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusClass('incomplete')).toBe('status-incomplete');
    });

    it('returns correct status class for unknown', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusClass('unknown')).toBe('status-unknown');
    });

    it('returns correct status label for complete', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusLabel('complete')).toBe('Complete');
    });

    it('returns correct status label for incomplete', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusLabel('incomplete')).toBe('Incomplete');
    });

    it('returns correct status label for unknown', () => {
        const fixture = createComponent();
        const component = fixture.componentInstance;

        expect(component.getStatusLabel('unknown')).toBe('Unknown');
    });
});
