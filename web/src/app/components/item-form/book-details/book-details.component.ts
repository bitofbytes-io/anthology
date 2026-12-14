import {
    Component,
    DestroyRef,
    inject,
    Input,
    OnInit,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';
import { FormGroup, ReactiveFormsModule } from '@angular/forms';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatButtonModule } from '@angular/material/button';
import { MatNativeDateModule } from '@angular/material/core';
import { MatDatepickerModule } from '@angular/material/datepicker';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatSlideToggleModule } from '@angular/material/slide-toggle';
import { debounceTime, distinctUntilChanged, finalize, map, startWith } from 'rxjs';

import { BookStatus, BOOK_STATUS_LABELS, FORMAT_LABELS, GENRE_LABELS } from '../../../models';
import { SeriesService } from '../../../services/series.service';

@Component({
    selector: 'app-book-details',
    standalone: true,
    imports: [
        MatAutocompleteModule,
        MatButtonModule,
        MatDatepickerModule,
        MatFormFieldModule,
        MatIconModule,
        MatInputModule,
        MatNativeDateModule,
        MatSelectModule,
        MatSlideToggleModule,
        ReactiveFormsModule,
    ],
    templateUrl: './book-details.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './book-details.component.scss',
})
export class BookDetailsComponent implements OnInit {
    private readonly seriesService = inject(SeriesService);
    private readonly destroyRef = inject(DestroyRef);

    @Input({ required: true }) form!: FormGroup;
    @Input() hasSeriesData = false;

    readonly bookStatusOptions = Object.entries(BOOK_STATUS_LABELS);
    readonly formatOptions = Object.entries(FORMAT_LABELS);
    readonly genreOptions = Object.entries({ '': 'None', ...GENRE_LABELS });

    readonly seriesExpanded = signal(false);
    readonly allSeriesNames = signal<string[]>([]);
    readonly filteredSeriesNames = signal<string[]>([]);
    readonly loadingSeriesNames = signal(false);

    ngOnInit(): void {
        if (this.hasSeriesData) {
            this.seriesExpanded.set(true);
        }
        this.loadSeriesNames();
        this.initializeSeriesAutocomplete();
    }

    private loadSeriesNames(): void {
        this.loadingSeriesNames.set(true);
        this.seriesService
            .list()
            .pipe(
                finalize(() => this.loadingSeriesNames.set(false)),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe({
                next: (seriesList) => {
                    const names = seriesList.series
                        .map((s) => s.seriesName)
                        .filter(Boolean)
                        .sort((a, b) => a.localeCompare(b));
                    this.allSeriesNames.set(names);
                    this.filteredSeriesNames.set(names);
                },
                error: (error) => {
                    console.error('Failed to load series names.', error);
                },
            });
    }

    private initializeSeriesAutocomplete(): void {
        const seriesNameControl = this.form.get('seriesName');
        if (!seriesNameControl) return;

        seriesNameControl.valueChanges
            .pipe(
                startWith((seriesNameControl.value as string) ?? ''),
                debounceTime(150),
                distinctUntilChanged(),
                map((value: string) => this.filterSeriesNames(value ?? '')),
                takeUntilDestroyed(this.destroyRef),
            )
            .subscribe((filtered) => {
                this.filteredSeriesNames.set(filtered);
            });
    }

    private filterSeriesNames(query: string): string[] {
        const filterValue = query.toLowerCase().trim();
        if (!filterValue) {
            return this.allSeriesNames();
        }
        return this.allSeriesNames().filter((name) => name.toLowerCase().includes(filterValue));
    }

    get isReadStatus(): boolean {
        return this.form.get('readingStatus')?.value === BookStatus.Read;
    }

    get isReadingStatus(): boolean {
        return this.form.get('readingStatus')?.value === BookStatus.Reading;
    }

    onStatusChange(status: BookStatus): void {
        if (status !== BookStatus.Read) {
            this.form.patchValue({ readAt: null });
        }
        if (status !== BookStatus.Reading) {
            this.form.patchValue({ currentPage: null });
        }
    }
}
