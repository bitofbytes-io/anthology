import { DatePipe, Location } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { MatIcon } from '@angular/material/icon';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { finalize, switchMap } from 'rxjs';
import { PageHeaderComponent } from '../../components/page-header.component';
import { CoverComponent } from '../../components/cover.component';
import {
    BookStatus,
    BOOK_STATUS_LABELS,
    FORMAT_LABELS,
    GENRE_LABELS,
    Item,
    ItemForm,
} from '../../models';
import { ItemService } from '../../services/item.service';
import { editConflict } from '../../models/item-form';
import { readingProgress } from './items.utils';

@Component({
    selector: 'app-book-details',
    imports: [PageHeaderComponent, CoverComponent, DatePipe, RouterLink, MatButtonModule, MatIcon],
    changeDetection: ChangeDetectionStrategy.OnPush,
    templateUrl: './book-details.component.html',
    styleUrl: './book-details.component.scss',
    host: { '(window:beforeunload)': 'beforeUnload($event)' },
})
export class BookDetailsComponent {
    private readonly service = inject(ItemService);
    private readonly router = inject(Router);
    private readonly location = inject(Location);
    private readonly destroy = inject(DestroyRef);
    readonly statuses = Object.values(BookStatus);
    readonly labels = BOOK_STATUS_LABELS;
    readonly formats = FORMAT_LABELS;
    readonly genres = GENRE_LABELS;
    readonly ratings = Array.from({ length: 10 }, (_, i) => i + 1);
    readonly progress = readingProgress;
    readonly book = signal<Item | null>(null);
    readonly busy = signal(false);
    readonly error = signal('');
    readonly notes = signal('');
    readonly page = signal('');
    readonly status = signal<BookStatus>(BookStatus.None);
    readonly rating = signal('');
    constructor() {
        inject(ActivatedRoute)
            .paramMap.pipe(
                switchMap((params) => this.service.get(params.get('id')!)),
                takeUntilDestroyed(),
            )
            .subscribe({
                next: (item) => {
                    if (item.itemType !== 'book') {
                        void this.router.navigate(['/items', item.id, 'edit'], {
                            replaceUrl: true,
                        });
                        return;
                    }
                    this.book.set(item);
                    this.notes.set(item.notes || '');
                    this.status.set(item.readingStatus ?? BookStatus.None);
                    this.page.set(String(item.currentPage ?? ''));
                    this.rating.set(String(item.rating ?? ''));
                },
                error: () =>
                    this.error.set(
                        'Unable to load this book. Check your connection or return to the library.',
                    ),
            });
    }
    back() {
        if (this.router.lastSuccessfulNavigation()?.previousNavigation) this.location.back();
        else void this.router.navigate(['/']);
    }
    private hasUnsavedChanges(): boolean {
        const item = this.book();
        return (
            !!item &&
            (this.notes() !== (item.notes ?? '') ||
                this.page() !== String(item.currentPage ?? '') ||
                this.rating() !== String(item.rating ?? '') ||
                this.status() !== (item.readingStatus ?? BookStatus.None))
        );
    }
    canDeactivate() {
        if (this.busy()) return false;
        return !this.hasUnsavedChanges() || window.confirm('Discard unsaved book changes?');
    }
    beforeUnload(event: BeforeUnloadEvent) {
        if (this.busy() || this.hasUnsavedChanges()) event.preventDefault();
    }
    changeStatus(value: string) {
        const status = this.statuses.find((v) => v === value);
        if (!status) return;
        this.status.set(status);
        this.save({
            readingStatus: status,
            readAt:
                status === BookStatus.Read ? this.book()?.readAt || new Date().toISOString() : null,
            ...(status === BookStatus.Reading ? {} : { currentPage: null }),
        });
    }
    updatePage() {
        const currentPage = Number(this.page());
        const total = this.book()?.pageCount;
        if (
            !this.page() ||
            !Number.isInteger(currentPage) ||
            currentPage < 0 ||
            (total && currentPage > total)
        ) {
            this.error.set(
                total
                    ? 'Enter a page from 0 to ' + total + '.'
                    : 'Enter a whole page number of 0 or more.',
            );
            return;
        }
        this.save({ currentPage });
    }
    setRating(value: string) {
        this.rating.set(value);
        this.save({ rating: value ? Number(value) : null });
    }
    save(changes: Partial<ItemForm>) {
        const book = this.book();
        if (!book || this.busy()) return;
        this.busy.set(true);
        this.error.set('');
        this.service
            .update(book.id, changes)
            .pipe(
                takeUntilDestroyed(this.destroy),
                finalize(() => this.busy.set(false)),
            )
            .subscribe({
                next: (saved) => {
                    // A partial update returns the latest full book, including changes
                    // from other tabs. Keep any other fields the reader is editing.
                    const conflict = editConflict(saved, changes);
                    if (
                        this.page() === String(book.currentPage ?? '') ||
                        ('currentPage' in changes && !conflict)
                    )
                        this.page.set(String(saved.currentPage ?? ''));
                    if ('notes' in changes || this.notes() === (book.notes ?? ''))
                        this.notes.set(saved.notes ?? '');
                    if ('rating' in changes || this.rating() === String(book.rating ?? ''))
                        this.rating.set(String(saved.rating ?? ''));
                    if (
                        this.status() === (book.readingStatus ?? BookStatus.None) ||
                        ('readingStatus' in changes && !conflict)
                    )
                        this.status.set(saved.readingStatus ?? BookStatus.None);
                    this.book.set(saved);
                    if (conflict)
                        this.error.set(
                            'The reading status or book type changed elsewhere. Your change was not saved.',
                        );
                },
                error: () =>
                    this.error.set(
                        'Could not save your change. Your entry is still here. Please try again.',
                    ),
            });
    }
}
