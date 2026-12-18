import { DatePipe, NgClass } from '@angular/common';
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
import { MatTableModule } from '@angular/material/table';

import { Item, ItemType } from '../../../models';
import { LetterGroup } from '../items-page.component';
import { ItemTypeFilter } from '../items-filter-panel/items-filter-panel.component';
import { chipClassFor, labelFor, readingProgress } from '../items.utils';

@Component({
    selector: 'app-items-table-view',
    standalone: true,
    imports: [DatePipe, NgClass, MatButtonModule, MatIconModule, MatTableModule],
    templateUrl: './items-table-view.component.html',
    styleUrl: './items-table-view.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ItemsTableViewComponent {
    @Input({ required: true }) groupedItems!: Signal<LetterGroup[]>;
    @Input({ required: true }) typeFilter!: Signal<ItemTypeFilter>;
    readonly displayedColumns = ['title', 'creator', 'itemType', 'releaseYear', 'updatedAt'];

    @Output() itemSelected = new EventEmitter<Item>();
    @Output() shelfLocationRequested = new EventEmitter<{ item: Item; event: MouseEvent }>();
    @Output() typeFilterRequested = new EventEmitter<ItemType>();
    @Output() seriesRequested = new EventEmitter<string>();

    handleRowKeydown(event: KeyboardEvent, item: Item): void {
        if (event.target !== event.currentTarget) {
            return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            this.itemSelected.emit(item);
        }
    }

    trackById(_: number, item: Item): string {
        return item.id;
    }

    readonly labelFor = labelFor;
    readonly readingProgress = readingProgress;
    readonly chipClassFor = chipClassFor;
}
