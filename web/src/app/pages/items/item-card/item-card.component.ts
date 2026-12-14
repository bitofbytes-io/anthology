import { DatePipe, NgClass } from '@angular/common';
import { ChangeDetectionStrategy, Component, EventEmitter, Input, Output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { BookStatus, Item } from '../../../models';
import { ThumbnailPipe } from '../../../pipes/thumbnail.pipe';
import { chipClassFor, labelFor, readingProgress, readingStatusLabel } from '../items.utils';

@Component({
    selector: 'app-item-card',
    standalone: true,
    imports: [DatePipe, NgClass, MatButtonModule, MatIconModule, ThumbnailPipe],
    templateUrl: './item-card.component.html',
    styleUrl: './item-card.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ItemCardComponent {
    @Input({ required: true }) item!: Item;

    @Output() cardClicked = new EventEmitter<Item>();
    @Output() shelfLocationClicked = new EventEmitter<{ item: Item; event: MouseEvent }>();
    @Output() seriesClicked = new EventEmitter<string>();

    handleCardKeydown(event: KeyboardEvent): void {
        if (event.target !== event.currentTarget) {
            return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            this.cardClicked.emit(this.item);
        }
    }

    readonly labelFor = labelFor;
    readonly readingStatusLabel = readingStatusLabel;
    readonly readingProgress = readingProgress;
    readonly chipClassFor = chipClassFor;
    readonly BookStatus = BookStatus;
}
