import { ImageFileReader, validateImageFile } from '../../image-file';
import {
    Component,
    EventEmitter,
    Input,
    Output,
    signal,
    ChangeDetectionStrategy,
} from '@angular/core';

import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

export interface PhotoUploadResult {
    dataUrl: string;
    fileName: string;
}

@Component({
    selector: 'app-photo-upload',
    standalone: true,
    imports: [MatButtonModule, MatIconModule],
    templateUrl: './photo-upload.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './photo-upload.component.scss',
})
export class PhotoUploadComponent {
    private readonly reader = new ImageFileReader();
    private static readonly MAX_PHOTO_BYTES = 5 * 1024 * 1024;
    @Input() label = 'Photo';
    @Input() hint = 'Upload a JPG or PNG up to 5MB.';
    @Input() disabled = false;
    @Input() required = false;
    @Input() touched = false;

    @Output() photoSelected = new EventEmitter<PhotoUploadResult>();
    @Output() photoCleared = new EventEmitter<void>();

    readonly uploadError = signal<string | null>(null);
    readonly selectedFileName = signal<string | null>(null);

    get hasError(): boolean {
        return this.required && this.touched && !this.selectedFileName() && !this.uploadError();
    }

    openFilePicker(input: HTMLInputElement): void {
        this.uploadError.set(null);
        input.click();
    }

    handleFileChange(input: HTMLInputElement): void {
        const file = input.files?.[0];
        if (!file) {
            return;
        }

        const validationError = validateImageFile(
            file,
            PhotoUploadComponent.MAX_PHOTO_BYTES,
            'Photos must be under 5MB.',
        );
        if (validationError) {
            this.clearSelection(false, input);
            this.uploadError.set(validationError);
            return;
        }

        this.reader.read(
            file,
            (dataUrl) => {
                this.uploadError.set(null);
                this.selectedFileName.set(file.name);
                this.photoSelected.emit({ dataUrl, fileName: file.name });
            },
            () => {
                this.clearSelection(false, input);
                this.uploadError.set('Could not read the photo.');
            },
        );
    }

    clearSelection(clearError = true, input?: HTMLInputElement): void {
        this.reader.cancel();
        if (clearError) {
            this.uploadError.set(null);
        }
        this.selectedFileName.set(null);
        if (input) {
            input.value = '';
        }
        this.photoCleared.emit();
    }
}
