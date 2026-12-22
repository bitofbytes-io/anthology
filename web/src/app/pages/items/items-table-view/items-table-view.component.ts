import { CoverComponent } from '../../../components/cover.component';
import { ThumbnailPipe } from '../../../pipes/thumbnail.pipe';
import {
    ChangeDetectionStrategy,
    Component,
    EventEmitter,
    Input,
    Output,
    Signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { Item, ItemType, BookStatusFilter, BookStatusFilters } from '../../../models';
import { LetterGroup } from '../items-page.component';
import { ItemTypeFilter } from '../items-filter-panel/items-filter-panel.component';
import { shelfLabel, progressLabel, activateItem, labelFor, readingProgress } from '../items.utils';

@Component({
    selector: 'app-items-table-view',
    standalone: true,
    imports: [CoverComponent, ThumbnailPipe, MatButtonModule, MatIconModule],
    templateUrl: './items-table-view.component.html',
    styleUrl: './items-table-view.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ItemsTableViewComponent {
    @Input({ required: true }) groupedItems!: Signal<LetterGroup[]>;
    @Input({ required: true }) typeFilter!: Signal<ItemTypeFilter>;
    @Input() status: BookStatusFilter = BookStatusFilters.All;
    readonly statuses = BookStatusFilters;
    readonly heading = {
        [BookStatusFilters.All]: 'Published',
        [BookStatusFilters.None]: 'Published',
        [BookStatusFilters.WantToRead]: 'Length',
        [BookStatusFilters.Read]: 'Your rating',
        [BookStatusFilters.Reading]: 'Progress',
    };

    @Output() itemSelected = new EventEmitter<Item>();
    @Output() shelfLocationRequested = new EventEmitter<Item>();
    @Output() typeFilterRequested = new EventEmitter<ItemType>();
    @Output() seriesRequested = new EventEmitter<string>();

    handleRowKeydown(event: KeyboardEvent, item: Item): void {
        if (activateItem(event)) this.itemSelected.emit(item);
    }
    readonly shelfLabel = shelfLabel;
    readonly progressLabel = progressLabel;
    readonly labelFor = labelFor;
    readonly readingProgress = readingProgress;
}
