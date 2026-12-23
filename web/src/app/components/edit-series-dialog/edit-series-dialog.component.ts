import { seriesLength } from '../../models/item-form';
import {
    ChangeDetectionStrategy,
    Component,
    Directive,
    ElementRef,
    forwardRef,
    inject,
} from '@angular/core';

import {
    FormControl,
    NG_VALIDATORS,
    ReactiveFormsModule,
    Validator,
    Validators,
} from '@angular/forms';
import { A11yModule } from '@angular/cdk/a11y';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule, MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

import { SeriesSummary, SeriesUpdate } from '../../models';

export type EditSeriesDialogData = SeriesSummary;
export type EditSeriesDialogResult = ({ action: 'save' } & SeriesUpdate) | { action: 'cancel' };

function volumeControl(initial?: number | null) {
    return new FormControl<number | null>(initial ?? null, [
        Validators.min(1),
        Validators.max(200),
        (control) =>
            control.value == null || Number.isInteger(control.value) ? null : { integer: true },
    ]);
}

// Number inputs expose incomplete text such as "-" as an empty value. Only
// an intentional blank should clear a previously saved number.
@Directive({
    selector: 'input[type=number]',
    providers: [
        {
            provide: NG_VALIDATORS,
            useExisting: forwardRef(() => VolumeInputValidator),
            multi: true,
        },
    ],
})
class VolumeInputValidator implements Validator {
    private readonly input = inject<ElementRef<HTMLInputElement>>(ElementRef);

    validate() {
        return this.input.nativeElement.validity.badInput ? { badInput: true } : null;
    }
}

@Component({
    selector: 'app-edit-series-dialog',
    standalone: true,
    imports: [
        ReactiveFormsModule,
        VolumeInputValidator,
        A11yModule,
        MatButtonModule,
        MatDialogModule,
        MatFormFieldModule,
        MatInputModule,
    ],
    templateUrl: './edit-series-dialog.component.html',
    styleUrl: './edit-series-dialog.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EditSeriesDialogComponent {
    private readonly dialogRef = inject(
        MatDialogRef<EditSeriesDialogComponent, EditSeriesDialogResult>,
    );
    readonly data = inject<EditSeriesDialogData>(MAT_DIALOG_DATA);

    readonly nameControl = new FormControl(this.data.seriesName, {
        nonNullable: true,
        validators: [
            Validators.required,
            (control) => (seriesLength(control.value) > 200 ? { maxlength: true } : null),
        ],
    });

    readonly total = volumeControl(this.data.totalVolumes);
    readonly books = (this.data.items ?? []).map((item) => ({
        item,
        number: volumeControl(item.volumeNumber),
    }));

    get numberingChanged(): boolean {
        return (
            this.total.hasError('badInput') ||
            this.total.value !== (this.data.totalVolumes ?? null) ||
            this.books.some(
                ({ item, number }) =>
                    number.hasError('badInput') || number.value !== (item.volumeNumber ?? null),
            )
        );
    }

    get replaceTotal(): boolean {
        return this.total.dirty || this.total.value !== (this.data.totalVolumes ?? null);
    }

    volumeLimit(stored?: number | null): number {
        if (!this.replaceTotal && stored != null) return stored;
        return this.total.value ?? 200;
    }

    get exceedsTotal(): boolean {
        return this.books.some(
            ({ item, number }) => (number.value ?? 0) > this.volumeLimit(item.totalVolumes),
        );
    }

    get invalid(): boolean {
        return (
            this.nameControl.invalid ||
            (this.numberingChanged &&
                (this.total.invalid ||
                    this.books.some(({ number }) => number.invalid) ||
                    this.exceedsTotal))
        );
    }

    handleSave(): void {
        const newName = this.nameControl.value.trim();
        if (!newName) {
            this.nameControl.setErrors({ required: true });
            this.nameControl.markAsTouched();
            return;
        }
        if (this.invalid) return;
        const changes: SeriesUpdate = { newName };
        if (this.numberingChanged) {
            changes.volumes = {
                ...(this.replaceTotal ? { totalVolumes: this.total.value } : {}),
                books: this.books.map(({ item, number }) => ({
                    id: item.id,
                    volumeNumber: number.value,
                    updatedAt: item.updatedAt,
                })),
            };
        }
        this.dialogRef.close({ action: 'save', ...changes });
    }

    handleCancel(): void {
        this.dialogRef.close({ action: 'cancel' });
    }
}
