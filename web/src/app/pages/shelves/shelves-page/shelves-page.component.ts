import {
    afterNextRender,
    Component,
    ElementRef,
    Injector,
    viewChild,
    DestroyRef,
    computed,
    inject,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';

import { NgTemplateOutlet } from '@angular/common';
import { ShelfCanvasComponent } from '../../../components/shelves/shelf-canvas/shelf-canvas.component';
import { CoverComponent } from '../../../components/cover.component';
import { ItemService } from '../../../services/item.service';
import { Item } from '../../../models';
import { Subscription, finalize } from 'rxjs';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';

import { ShelfService } from '../../../services/shelf.service';
import { ShelfSummary, ShelfWithLayout } from '../../../models/shelf';
import { NotificationService } from '../../../services/notification.service';

@Component({
    selector: 'app-shelves-page',
    standalone: true,
    imports: [
        ShelfCanvasComponent,
        NgTemplateOutlet,
        CoverComponent,
        MatIconModule,
        MatProgressBarModule,
        RouterModule,
        MatButtonModule,
    ],
    templateUrl: './shelves-page.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './shelves-page.component.scss',
})
export class ShelvesPageComponent {
    private readonly injector = inject(Injector);
    private readonly items = inject(ItemService);
    private readonly router = inject(Router);
    private readonly shelfService = inject(ShelfService);
    private readonly notification = inject(NotificationService);
    private readonly destroyRef = inject(DestroyRef);

    readonly loading = signal(false);
    readonly shelves = signal<ShelfSummary[]>([]);
    readonly hasShelves = computed(() => this.shelves().length > 0);

    readonly search = signal('');
    readonly list = signal(false);
    readonly visible = computed(() =>
        this.shelves().filter((s) =>
            s.shelf.name.toLowerCase().includes(this.search().trim().toLowerCase()),
        ),
    );
    readonly books = signal<Item[] | null>(null);
    readonly booksOpen = signal(false);
    readonly bookSearch = signal('');
    readonly filteredBooks = computed(() =>
        this.books()?.filter((b) =>
            (b.title + ' ' + b.creator)
                .toLowerCase()
                .includes(this.bookSearch().trim().toLowerCase()),
        ),
    );
    readonly selectedBook = signal<Item | null>(null);
    readonly loadingRoom = signal(false);
    readonly destination = signal<ShelfWithLayout | null>(null);
    readonly savingSlot = signal<string | null>(null);
    readonly error = signal('');
    private roomRequest?: Subscription;

    private readonly step = viewChild<ElementRef<HTMLElement>>('step');

    private focusStep() {
        afterNextRender(
            () => {
                const heading = this.step()?.nativeElement;
                heading?.focus({ preventScroll: true });
                heading?.scrollIntoView({ block: 'start' });
            },
            { injector: this.injector },
        );
    }

    canDeactivate() {
        return !this.savingSlot();
    }

    selectBook(book: Item) {
        this.selectedBook.set(book);
        this.focusStep();
    }

    changeRoom() {
        if (!this.savingSlot()) this.resetRoom();
    }

    private resetRoom() {
        this.roomRequest?.unsubscribe();
        this.destination.set(null);
        this.focusStep();
    }

    roomUnavailable() {
        if (this.savingSlot()) return;
        this.resetRoom();
        this.notification.error('Could not load this room. Choose a room to try again.');
    }

    cancelPlacement() {
        if (this.savingSlot()) return;
        this.finishPlacement();
    }

    chooseShelf(id: string) {
        if (!this.selectedBook() || this.savingSlot()) return;
        this.resetRoom();
        this.loadingRoom.set(true);
        this.roomRequest = this.shelfService
            .get(id)
            .pipe(
                takeUntilDestroyed(this.destroyRef),
                finalize(() => this.loadingRoom.set(false)),
            )
            .subscribe({
                next: (shelf) => this.destination.set(shelf),
                error: () => this.roomUnavailable(),
            });
    }

    place(slot: string) {
        const book = this.selectedBook();
        const shelf = this.destination();
        if (!book || !shelf?.slots.some((s) => s.id === slot) || this.savingSlot()) return;
        this.savingSlot.set(slot);
        this.shelfService
            .assignItem(shelf.shelf.id, slot, book.id, { requireUnshelved: true })
            .pipe(
                takeUntilDestroyed(this.destroyRef),
                finalize(() => this.savingSlot.set(null)),
            )
            .subscribe({
                next: (updated) => {
                    this.finishPlacement();
                    this.books.update(
                        (books) => books?.filter((item) => item.id !== book.id) ?? null,
                    );
                    if (!this.filteredBooks()?.length) this.bookSearch.set('');
                    this.notification.success('Placed ' + book.title + ' in ' + updated.shelf.name);
                    this.loadShelves();
                },
                error: (error) => {
                    if (error.status === 409) {
                        this.finishPlacement();
                        this.notification.warn(
                            'This book was already placed. Its location has been kept.',
                        );
                        this.bookSearch.set('');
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

    private finishPlacement() {
        this.selectedBook.set(null);
        this.resetRoom();
    }

    constructor() {
        this.loadUnplaced(inject(ActivatedRoute).snapshot.queryParamMap.get('place'));
        this.loadShelves();
    }

    private loadUnplaced(bookId: string | null = null) {
        this.books.set(null);
        this.items
            .list({ itemType: 'book', shelfStatus: 'off' })
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: (books) => {
                    this.books.set(books);
                    // A placement conflict hides the open list until its refresh completes.
                    if (this.booksOpen()) this.focusStep();
                    if (!bookId) return;
                    // Consume the shortcut once, and only for a book that is still off shelf.
                    void this.router.navigate(['/shelves'], { replaceUrl: true });
                    const book = books.find((item) => item.id === bookId);
                    if (book) {
                        this.booksOpen.set(true);
                        this.selectBook(book);
                    } else {
                        this.notification.warn('This book is no longer available to place.');
                    }
                },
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
