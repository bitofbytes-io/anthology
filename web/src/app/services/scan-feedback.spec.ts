import { ScanFeedback } from './scan-feedback';

describe('ScanFeedback', () => {
    let feedback: ScanFeedback;

    beforeEach(() => {
        vi.useFakeTimers();
        feedback = new ScanFeedback();
    });

    afterEach(() => {
        vi.useRealTimers();
    });

    it('marks a value as processing and flashes briefly', () => {
        expect(feedback.beginProcessing('9781234567890')).toBe(true);

        expect(feedback.processing()).toBe(true);
        expect(feedback.flash()).toBe(true);
        expect(feedback.status()).toBe('Found 9781234567890. Processing...');

        vi.advanceTimersByTime(ScanFeedback.FLASH_DURATION_MS);
        expect(feedback.flash()).toBe(false);
    });

    it('rejects empty values and detections while one is in flight', () => {
        expect(feedback.beginProcessing('')).toBe(false);
        expect(feedback.beginProcessing('111')).toBe(true);
        expect(feedback.beginProcessing('222')).toBe(false);
    });

    it('debounces repeated detections of the same value', () => {
        expect(feedback.beginProcessing('111')).toBe(true);
        feedback.reportComplete();
        expect(feedback.beginProcessing('111')).toBe(false);

        vi.advanceTimersByTime(ScanFeedback.DETECTION_DEBOUNCE_MS + 1);
        expect(feedback.beginProcessing('111')).toBe(true);
    });

    it('reportComplete clears status, error and processing', () => {
        feedback.beginProcessing('111');
        feedback.reportComplete();

        expect(feedback.processing()).toBe(false);
        expect(feedback.status()).toBeNull();
        expect(feedback.error()).toBeNull();
    });

    it('reset clears messages, hint and flash', () => {
        feedback.beginProcessing('111');
        feedback.hint.set('hint');
        feedback.error.set('error');

        feedback.reset();

        expect(feedback.status()).toBeNull();
        expect(feedback.error()).toBeNull();
        expect(feedback.hint()).toBeNull();
        expect(feedback.flash()).toBe(false);
    });

    it('can preserve the error when resetting after a scanner failure', () => {
        feedback.beginProcessing('111');
        feedback.error.set('error');

        feedback.reset({ preserveError: true });

        expect(feedback.processing()).toBe(false);
        expect(feedback.status()).toBeNull();
        expect(feedback.error()).toBe('error');
    });
});
