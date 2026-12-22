import {
    Component,
    DestroyRef,
    computed,
    inject,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';

import { CoverComponent } from '../../../components/cover.component';
import { ItemService } from '../../../services/item.service';
import { Item } from '../../../models';
import { Subscription, finalize } from 'rxjs';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { RouterModule } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';

import { ShelfService } from '../../../services/shelf.service';
import { ShelfSummary, ShelfWithLayout } from '../../../models/shelf';
import { NotificationService } from '../../../services/notification.service';

@Component({
    selector: 'app-shelves-page',
    standalone: true,
    imports: [CoverComponent, MatIconModule, MatProgressBarModule, RouterModule, MatButtonModule],
    templateUrl: './shelves-page.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './shelves-page.component.scss',
})
export class ShelvesPageComponent {
    private readonly shelfService = inject(ShelfService);
    private readonly notification = inject(NotificationService);
    private readonly destroyRef = inject(DestroyRef);

    readonly loading = signal(false);
    readonly shelves = signal<ShelfSummary[]>([]);
    readonly hasShelves = computed(() => this.shelves().length > 0);

    private readonly items = inject(ItemService);
    readonly search = signal('');
    readonly list = signal(false);
    readonly visible = computed(() =>
        this.shelves().filter((s) =>
            s.shelf.name.toLowerCase().includes(this.search().trim().toLowerCase()),
        ),
    );
    readonly books = signal<Item[] | null>(null);
    readonly placing = signal(false);
    readonly bookSearch = signal('');
    readonly filteredBooks = computed(() =>
        this.books()?.filter((b) =>
            (b.title + ' ' + b.creator)
                .toLowerCase()
                .includes(this.bookSearch().trim().toLowerCase()),
        ),
    );
    readonly destination = signal<ShelfWithLayout | null>(null);
    readonly selectedSlot = signal('');
    readonly saving = signal(false);
    readonly error = signal('');
    private request?: Subscription;

    canDeactivate() {
        return !this.saving();
    }
    togglePlacement() {
        if (this.saving()) return;
        this.chooseShelf('');
        this.placing.update((open) => !open);
    }
    chooseShelf(id: string) {
        this.request?.unsubscribe();
        this.selectedSlot.set('');
        this.destination.set(null);
        if (!id) return;
        this.request = this.shelfService
            .get(id)
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: (shelf) => this.destination.set(shelf),
                error: () =>
                    this.notification.error(
                        'Could not load this shelf. Choose a shelf to try again.',
                    ),
            });
    }
    place(book: Item) {
        const shelf = this.destination();
        const slot = this.selectedSlot();
        if (!shelf?.slots.some((s) => s.id === slot) || this.saving()) return;
        this.saving.set(true);
        this.shelfService
            .assignItem(shelf.shelf.id, slot, book.id, { requireUnshelved: true })
            .pipe(
                takeUntilDestroyed(this.destroyRef),
                finalize(() => this.saving.set(false)),
            )
            .subscribe({
                next: (updated) => {
                    this.destination.set(updated);
                    this.books.update(
                        (books) => books?.filter((item) => item.id !== book.id) ?? null,
                    );
                    this.notification.success('Placed ' + book.title + ' on ' + updated.shelf.name);
                    this.loadShelves();
                },
                error: (error) => {
                    if (error.status === 409) {
                        this.notification.warn(
                            'This book was already placed. Its location has been kept.',
                        );
                        this.loadUnplaced();
                        this.loadShelves();
                        return;
                    }
                    this.notification.error(
                        'Unable to place this book. Check the shelf and try again.',
                    );
                },
            });
    }

    constructor() {
        this.loadUnplaced();
        this.loadShelves();
    }

    private loadUnplaced() {
        this.books.set(null);
        this.items
            .list({ itemType: 'book', shelfStatus: 'off' })
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: (books) => this.books.set(books),
                error: () => this.error.set('Unable to load unshelved books.'),
            });
    }

    loadShelves(): void {
        this.loading.set(true);
        this.shelfService
            .list()
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: (shelves) => {
                    this.shelves.set(shelves);
                    this.loading.set(false);
                },
                error: () => {
                    this.loading.set(false);
                    this.notification.error('Unable to load shelves right now.');
                },
            });
    }
}
