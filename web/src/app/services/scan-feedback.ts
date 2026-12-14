import { signal } from '@angular/core';

/** Barcode scanner UI state and duplicate-detection debounce. */
export class ScanFeedback {
    static readonly DETECTION_DEBOUNCE_MS = 3000;
    static readonly FLASH_DURATION_MS = 640;

    readonly status = signal<string | null>(null);
    readonly error = signal<string | null>(null);
    readonly hint = signal<string | null>(null);
    readonly processing = signal(false);
    readonly flash = signal(false);

    private lastDetectedValue: string | null = null;
    private lastDetectedAt = 0;
    private flashTimer: number | null = null;

    /**
     * Marks a detected value as being processed. Returns false when the value is
     * empty, a recent duplicate, or another detection is already in flight.
     */
    beginProcessing(value: string): boolean {
        if (!value) {
            return false;
        }

        const now = Date.now();
        if (
            this.lastDetectedValue === value &&
            now - this.lastDetectedAt < ScanFeedback.DETECTION_DEBOUNCE_MS
        ) {
            return false;
        }

        if (this.processing()) {
            return false;
        }

        this.lastDetectedValue = value;
        this.lastDetectedAt = now;
        this.processing.set(true);
        this.triggerFlash();
        this.error.set(null);
        this.status.set(`Found ${value}. Processing...`);
        return true;
    }

    reportComplete(): void {
        this.processing.set(false);
        this.error.set(null);
        this.status.set(null);
    }

    reset(options: { preserveError?: boolean } = {}): void {
        this.clearFlashTimer();
        this.processing.set(false);
        this.status.set(null);
        this.hint.set(null);
        if (!options.preserveError) {
            this.error.set(null);
        }
    }

    private triggerFlash(): void {
        this.clearFlashTimer();

        if (typeof window === 'undefined') {
            return;
        }

        this.flash.set(true);
        this.flashTimer = window.setTimeout(() => {
            this.flashTimer = null;
            this.flash.set(false);
        }, ScanFeedback.FLASH_DURATION_MS);
    }

    private clearFlashTimer(): void {
        if (this.flashTimer !== null) {
            if (typeof window !== 'undefined') {
                window.clearTimeout(this.flashTimer);
            }
            this.flashTimer = null;
        }
        this.flash.set(false);
    }
}
