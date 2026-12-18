import {
    Component,
    EventEmitter,
    Input,
    OnChanges,
    OnInit,
    Output,
    SimpleChanges,
    viewChild,
    inject,
    ChangeDetectionStrategy,
} from '@angular/core';
import {
    AbstractControl,
    FormBuilder,
    FormGroup,
    ReactiveFormsModule,
    Validators,
} from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';

import {
    BookStatus,
    Format,
    Formats,
    Genre,
    Item,
    ItemForm,
    ItemType,
    ITEM_TYPE_LABELS,
} from '../../models';
import { BookDetailsComponent } from './book-details/book-details.component';
import { CoverSectionComponent } from './cover-section/cover-section.component';
import { GameDetailsComponent } from './game-details/game-details.component';
import {
    BOOK_FIELDS,
    GAME_FIELDS,
    INTEGER_FIELDS,
    normalizeDateOutput,
    parseInteger,
    seriesLength,
    toFormValue,
} from '../../models/item-form';

function wholeNumber(control: AbstractControl) {
    const value = control.value;
    return value == null || value === '' || parseInteger(value) !== null ? null : { integer: true };
}

@Component({
    selector: 'app-item-form',
    standalone: true,
    imports: [
        BookDetailsComponent,
        CoverSectionComponent,
        GameDetailsComponent,
        MatButtonModule,
        MatFormFieldModule,
        MatIconModule,
        MatInputModule,
        MatSelectModule,
        ReactiveFormsModule,
    ],
    templateUrl: './item-form.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './item-form.component.scss',
})
export class ItemFormComponent implements OnChanges, OnInit {
    private readonly fb = inject(FormBuilder);

    @Input() item: Item | null = null;
    @Input() draft: Partial<ItemForm> | null = null;
    @Input() mode: 'create' | 'edit' = 'create';
    @Input() busy = false;

    @Input() resyncing = false;

    @Output() readonly save = new EventEmitter<ItemForm>();
    @Output() readonly cancelled = new EventEmitter<void>();
    @Output() readonly deleteRequested = new EventEmitter<void>();
    @Output() readonly resyncRequested = new EventEmitter<void>();

    private readonly bookDetails = viewChild(BookDetailsComponent);
    readonly itemTypeOptions = Object.entries(ITEM_TYPE_LABELS) as [ItemType, string][];
    coverImageError: string | null = null;

    readonly form: FormGroup = this.fb.group({
        title: ['', [Validators.required, Validators.maxLength(120)]],
        creator: ['', [Validators.maxLength(120)]],
        itemType: ['book' as ItemType, Validators.required],
        releaseYear: [null, [Validators.min(0)]],
        pageCount: [null, [Validators.min(1)]],
        currentPage: [null, [Validators.min(0)]],
        isbn13: ['', [Validators.maxLength(20)]],
        isbn10: ['', [Validators.maxLength(20)]],
        description: ['', [Validators.maxLength(2000)]],
        coverImage: [''],
        format: [Formats.Unknown as Format],
        genre: ['' as Genre | ''],
        rating: [null, [Validators.min(1), Validators.max(10)]],
        retailPriceUsd: [null, [Validators.min(0)]],
        googleVolumeId: [''],
        platform: ['', [Validators.maxLength(200)]],
        ageGroup: ['', [Validators.maxLength(100)]],
        playerCount: ['', [Validators.maxLength(100)]],
        readingStatus: [BookStatus.None],
        readAt: [null],
        notes: ['', [Validators.maxLength(500)]],
        seriesName: [
            '',
            [
                (control: AbstractControl) =>
                    seriesLength(control.value) > 200 && control.value !== this.item?.seriesName
                        ? { maxlength: true }
                        : null,
            ],
        ],
        volumeNumber: [null, [Validators.min(1), Validators.max(200)]],
        totalVolumes: [null, [Validators.min(1), Validators.max(200)]],
    });

    get isBook(): boolean {
        return this.form.get('itemType')?.value === 'book';
    }

    get isGame(): boolean {
        return this.form.get('itemType')?.value === 'game';
    }

    get hasSeriesData(): boolean {
        const seriesName = this.form.get('seriesName')?.value;
        const volumeNumber = this.form.get('volumeNumber')?.value;
        const totalVolumes = this.form.get('totalVolumes')?.value;
        return !!(seriesName?.trim() || volumeNumber !== null || totalVolumes !== null);
    }

    ngOnInit(): void {
        // Keep validation on submit, but clear a reported error as soon as the total allows it.
        this.form.valueChanges.subscribe(() => this.validateBookTotals('change'));
        for (const key of INTEGER_FIELDS) {
            const field = this.form.get(key)!;
            field.addValidators(wholeNumber);
            field.updateValueAndValidity({ emitEvent: false });
        }
        this.form.get('itemType')!.valueChanges.subscribe(() => this.syncActiveFields());
        this.form.get('readingStatus')!.valueChanges.subscribe(() => this.syncActiveFields());
        this.syncActiveFields();
    }

    ngOnChanges(changes: SimpleChanges): void {
        if (!changes['item'] && !changes['draft']) return;
        const previous: Item | undefined = changes['item']?.previousValue;
        const next = toFormValue(this.item, this.draft);
        if (this.item && previous?.id === this.item.id && this.mode === 'edit') {
            // Re-sync can finish after the user starts typing. Only replace untouched values.
            const before = toFormValue(previous, null);
            const draft: ItemForm = this.form.getRawValue();
            for (const key of Object.keys(next) as (keyof ItemForm)[]) {
                const unchanged =
                    key === 'readAt'
                        ? normalizeDateOutput(draft[key]) === normalizeDateOutput(before[key])
                        : draft[key] === before[key];
                if (unchanged) this.form.get(key)?.setValue(next[key]);
            }
        } else {
            this.form.reset(next);
            this.coverImageError = null;
        }
        this.syncActiveFields();
    }

    private syncActiveFields(): void {
        const status = this.form.get('readingStatus')!.value;
        const toggle = (key: string, active: boolean) => {
            const control = this.form.get(key)!;
            if (active && control.disabled) control.enable({ emitEvent: false });
            if (!active && control.enabled) control.disable({ emitEvent: false });
        };
        for (const key of BOOK_FIELDS) {
            toggle(
                key,
                this.isBook &&
                    (key !== 'readAt' || status === BookStatus.Read) &&
                    (key !== 'currentPage' || status === BookStatus.Reading),
            );
        }
        for (const key of GAME_FIELDS) toggle(key, this.isGame);
        toggle('description', this.isGame || this.isBook);
    }

    submit(): void {
        if (this.form.invalid) {
            this.form.markAllAsTouched();
            this.revealSeriesErrors();
            return;
        }

        const value = this.form.getRawValue() as ItemForm;

        // Validate cover image URL
        const coverImageError =
            this.mode === 'edit' && value.coverImage === this.item?.coverImage
                ? null
                : this.validateCoverImageUrl(value.coverImage);
        if (coverImageError) {
            this.coverImageError = coverImageError;
            return;
        }

        if (value.itemType === 'book' && value.readingStatus === BookStatus.Read && !value.readAt) {
            this.form.get('readAt')?.setErrors({ required: true });
            this.form.get('readAt')?.markAsTouched();
            return;
        }

        if (!this.validateBookTotals('submit')) {
            this.revealSeriesErrors();
            return;
        }

        this.save.emit(value);
    }

    private revealSeriesErrors(): void {
        if (
            ['seriesName', 'volumeNumber', 'totalVolumes'].some(
                (key) => this.form.get(key)?.invalid,
            )
        ) {
            this.bookDetails()?.expandSeries(true);
        }
    }

    clearReleaseYear(): void {
        this.form.patchValue({ releaseYear: null });
    }

    requestResync(): void {
        this.resyncRequested.emit();
    }

    onCoverErrorSet(error: string): void {
        this.coverImageError = error;
    }

    onCoverErrorCleared(): void {
        this.coverImageError = null;
    }

    private validateBookTotals(mode: 'submit' | 'change'): boolean {
        const value = this.form.value as ItemForm;
        for (const [field, total, error] of [
            ['currentPage', 'pageCount', 'maxPages'],
            ['volumeNumber', 'totalVolumes', 'exceedsTotal'],
        ] as const) {
            const control = this.form.get(field)!;
            if (mode === 'change' && !control.hasError(error)) {
                continue;
            }

            const applies =
                this.isBook &&
                (field !== 'currentPage' || value.readingStatus === BookStatus.Reading);
            const current = parseInteger(value[field]);
            const limit = parseInteger(value[total]);
            const exceeds = applies && current !== null && limit !== null && current > limit;
            if (exceeds && mode === 'submit') {
                control.setErrors({ ...control.errors, [error]: true });
                control.markAsTouched();
                return false;
            }
            if (!exceeds && control.hasError(error)) {
                const errors = { ...control.errors };
                delete errors[error];
                control.setErrors(Object.keys(errors).length ? errors : null);
            }
        }
        return true;
    }

    private validateCoverImageUrl(coverImage: string | null | undefined): string | null {
        if (!coverImage || coverImage.trim() === '') {
            return null;
        }

        const trimmed = coverImage.trim();

        // Allow data URIs - MIME type validated by handleCoverFileChange for uploads,
        // server-side validation handles manually entered data URIs
        if (trimmed.startsWith('data:')) {
            return null;
        }

        // Block dangerous schemes
        const lowerTrimmed = trimmed.toLowerCase();
        if (lowerTrimmed.startsWith('javascript:') || lowerTrimmed.startsWith('vbscript:')) {
            return 'Invalid image URL scheme.';
        }

        // Validate URL format and require HTTPS
        try {
            const url = new URL(trimmed);
            if (url.protocol !== 'https:') {
                return 'Cover image URL must use HTTPS.';
            }
        } catch {
            return 'Cover image must be a valid URL or data URI.';
        }

        return null;
    }
}
