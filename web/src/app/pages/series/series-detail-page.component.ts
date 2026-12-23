import { Location } from '@angular/common';
import { openShelf } from '../items/items.utils';
import {
    Component,
    DestroyRef,
    inject,
    OnInit,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { catchError, EMPTY, filter, finalize, Subject, switchMap, takeUntil, tap } from 'rxjs';

import { Item, SeriesSummary, seriesStatusLabel } from '../../models';
import { SeriesService } from '../../services/series.service';
import { NotificationService } from '../../services/notification.service';
import { ItemCardComponent } from '../items/item-card/item-card.component';
import {
    EditSeriesDialogComponent,
    EditSeriesDialogData,
    EditSeriesDialogResult,
} from '../../components/edit-series-dialog/edit-series-dialog.component';
import {
    ConfirmDeleteDialogComponent,
    ConfirmDeleteDialogData,
    ConfirmDeleteDialogResult,
} from '../../components/confirm-delete-dialog/confirm-delete-dialog.component';

@Component({
    selector: 'app-series-detail-page',
    standalone: true,
    imports: [MatButtonModule, MatIconModule, MatProgressBarModule, ItemCardComponent],
    templateUrl: './series-detail-page.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './series-detail-page.component.scss',
})
export class SeriesDetailPageComponent implements OnInit {
    private readonly location = inject(Location);
    private readonly route = inject(ActivatedRoute);
    private readonly router = inject(Router);
    private readonly seriesService = inject(SeriesService);
    private readonly notification = inject(NotificationService);
    private readonly dialog = inject(MatDialog);
    private readonly destroyRef = inject(DestroyRef);

    private readonly seriesSaved = new Subject<void>();

    readonly statusLabel = seriesStatusLabel;
    readonly series = signal<SeriesSummary | null>(null);
    readonly loading = signal(true);
    readonly busy = signal(false);

    ngOnInit(): void {
        this.route.queryParamMap
            .pipe(
                switchMap((params) => {
                    const name = params.get('name')?.trim();
                    if (!name) {
                        this.router.navigate(['/']);
                        return EMPTY;
                    }
                    if (this.series()?.seriesName === name) return EMPTY;
                    this.series.set(null);
                    this.loading.set(true);
                    return this.seriesService.get(name).pipe(
                        takeUntil(this.seriesSaved),
                        tap((series) => this.showSeries(series)),
                        catchError(() => {
                            this.notification.error('Unable to load series details.');
                            this.loading.set(false);
                            return EMPTY;
                        }),
                    );
                }),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe();
    }

    goBack(): void {
        if (history.state?.fromLibrary) this.location.back();
        else this.router.navigate(['/']);
    }

    viewShelf(item: Item): void {
        openShelf(this.router, item);
    }

    editItem(item: Item): void {
        this.router.navigate(['/items', item.id]);
    }

    addMissingVolume(volumeNumber: number): void {
        const seriesName = this.series()?.seriesName;
        if (!seriesName) return;

        this.router.navigate(['/items/add'], {
            queryParams: {
                prefill: 'series',
                seriesName,
                volumeNumber,
            },
        });
    }

    private showSeries(series: SeriesSummary): void {
        this.series.set(series);
        this.loading.set(false);
    }

    private isCurrentSeries(series: SeriesSummary): boolean {
        return this.route.snapshot.queryParamMap.get('name')?.trim() === series.seriesName;
    }

    openEditDialog(): void {
        const currentSeries = this.series();
        if (!currentSeries) return;

        const dialogRef = this.dialog.open<
            EditSeriesDialogComponent,
            EditSeriesDialogData,
            EditSeriesDialogResult
        >(EditSeriesDialogComponent, {
            data: currentSeries,
            width: '540px',
            maxWidth: 'calc(100vw - 24px)',
            maxHeight: '90dvh',
        });

        dialogRef
            .afterClosed()
            .pipe(
                filter(
                    (result): result is Extract<EditSeriesDialogResult, { action: 'save' }> =>
                        result?.action === 'save',
                ),
                tap(() => this.busy.set(true)),
                switchMap(({ newName, volumes }) =>
                    this.seriesService.update(currentSeries.seriesName, { newName, volumes }).pipe(
                        tap((updated) => {
                            if (!this.isCurrentSeries(currentSeries)) return;
                            this.seriesSaved.next();
                            this.showSeries(updated);
                            this.notification.success('Series updated.');
                            if (
                                updated.seriesName === this.route.snapshot.queryParamMap.get('name')
                            )
                                return;
                            // Update URL without reloading
                            this.router.navigate([], {
                                relativeTo: this.route,
                                queryParams: { name: updated.seriesName },
                                queryParamsHandling: 'merge',
                                replaceUrl: true,
                                state: { fromLibrary: history.state?.fromLibrary },
                            });
                        }),
                        catchError((error) => {
                            this.notification.error(
                                error.error?.error || 'Unable to update series.',
                            );
                            return EMPTY;
                        }),
                    ),
                ),
                finalize(() => this.busy.set(false)),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe();
    }

    openDeleteDialog(): void {
        const currentSeries = this.series();
        if (!currentSeries) return;

        const dialogRef = this.dialog.open<
            ConfirmDeleteDialogComponent,
            ConfirmDeleteDialogData,
            ConfirmDeleteDialogResult
        >(ConfirmDeleteDialogComponent, {
            data: {
                title: 'Delete Series',
                message: `This will remove the series association from all items in "${currentSeries.seriesName}". The items themselves will not be deleted.`,
                itemCount: currentSeries.ownedCount,
                confirmLabel: 'Delete Series',
            },
            width: '400px',
        });

        dialogRef
            .afterClosed()
            .pipe(
                filter((result): result is ConfirmDeleteDialogResult => result === 'confirm'),
                tap(() => this.busy.set(true)),
                switchMap(() =>
                    this.seriesService.delete(currentSeries.seriesName).pipe(
                        tap((response) => {
                            if (!this.isCurrentSeries(currentSeries)) return;
                            this.seriesSaved.next();
                            this.notification.success(
                                `Series deleted. ${response.itemsUpdated} item${response.itemsUpdated === 1 ? '' : 's'} updated.`,
                            );
                            this.router.navigate(['/']);
                        }),
                        catchError(() => {
                            this.notification.error('Unable to delete series.');
                            return EMPTY;
                        }),
                        finalize(() => this.busy.set(false)),
                    ),
                ),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe();
    }
}
