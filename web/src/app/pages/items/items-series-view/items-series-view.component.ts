import {
    ChangeDetectionStrategy,
    Component,
    EventEmitter,
    Input,
    Output,
    Signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatExpansionModule } from '@angular/material/expansion';
import { MatIconModule } from '@angular/material/icon';
import { MatChipsModule } from '@angular/material/chips';

import { Item, MissingVolume, SeriesSummary, SERIES_STATUS_LABELS } from '../../../models';
import { ItemCardComponent } from '../item-card/item-card.component';

@Component({
    selector: 'app-items-series-view',
    standalone: true,
    imports: [
        MatButtonModule,
        MatExpansionModule,
        MatIconModule,
        MatChipsModule,
        ItemCardComponent,
    ],
    templateUrl: './items-series-view.component.html',
    styleUrl: './items-series-view.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ItemsSeriesViewComponent {
    @Input({ required: true }) seriesData!: Signal<SeriesSummary[]>;
    @Input({ required: true }) expandedSeries!: Signal<Set<string>>;

    @Output() seriesToggled = new EventEmitter<{ name: string; expanded: boolean }>();
    @Output() shelfLocationRequested = new EventEmitter<Item>();
    @Output() itemSelected = new EventEmitter<Item>();
    @Output() addMissingVolume = new EventEmitter<MissingVolume>();
    @Output() viewSeriesDetail = new EventEmitter<string>();

    readonly statusLabels = SERIES_STATUS_LABELS;
}
