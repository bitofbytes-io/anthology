import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { EditSeriesDialogComponent } from './edit-series-dialog.component';

describe(EditSeriesDialogComponent.name, () => {
    function render(totalVolumes = 3) {
        const close = vi.fn();
        const items = [
            { id: 'one', title: 'First', volumeNumber: 1, updatedAt: '2025-01-01T00:00:00Z' },
            { id: 'two', title: 'Second', volumeNumber: 3, updatedAt: '2025-01-02T00:00:00Z' },
        ];
        TestBed.configureTestingModule({
            providers: [
                {
                    provide: MAT_DIALOG_DATA,
                    useValue: { seriesName: 'Islands', totalVolumes, items },
                },
                { provide: MatDialogRef, useValue: { close } },
            ],
        });
        const fixture = TestBed.createComponent(EditSeriesDialogComponent);
        fixture.detectChanges();
        return {
            close,
            dialog: fixture.componentInstance,
            page: fixture.nativeElement as HTMLElement,
        };
    }

    it('submits just the name for a rename', () => {
        const { close, dialog } = render();
        dialog.nameControl.setValue('  Earthsea  ');
        dialog.handleSave();
        expect(close).toHaveBeenCalledWith({ action: 'save', newName: 'Earthsea' });
    });

    it('allows a rename when existing numbers exceed a total recorded on another book', () => {
        const { close, dialog } = render(2);
        dialog.nameControl.setValue('Earthsea');
        expect(dialog.invalid).toBe(false);
        dialog.handleSave();
        expect(close).toHaveBeenCalledWith({ action: 'save', newName: 'Earthsea' });
        dialog.books[0].number.setValue(2);
        expect(dialog.invalid).toBe(true);
        dialog.books[0].number.setValue(1);
        expect(dialog.invalid).toBe(false);
    });

    it('edits the total and book numbers together and rejects impossible values', () => {
        const { close, dialog, page } = render();
        expect(page.querySelectorAll('label input[aria-label]')).toHaveLength(2);
        dialog.total.setValue(2);
        dialog.handleSave();
        for (const invalid of [0, 1.5, 201]) {
            dialog.books[1].number.setValue(invalid);
            dialog.handleSave();
        }
        expect(close).not.toHaveBeenCalled();
        dialog.books[1].number.setValue(2);
        dialog.handleSave();
        expect(close).toHaveBeenCalledWith({
            action: 'save',
            newName: 'Islands',
            volumes: {
                totalVolumes: 2,
                books: [
                    { id: 'one', volumeNumber: 1, updatedAt: '2025-01-01T00:00:00Z' },
                    { id: 'two', volumeNumber: 2, updatedAt: '2025-01-02T00:00:00Z' },
                ],
            },
        });
    });

    it('rejects incomplete numeric input even when the browser reports an empty value', () => {
        const { close, dialog, page } = render();
        const input = page.querySelector<HTMLInputElement>('label input')!;
        input.value = '';
        Object.defineProperty(input, 'validity', { value: { badInput: true } });
        input.dispatchEvent(new Event('input'));
        expect(dialog.books[0].number.hasError('badInput')).toBe(true);
        dialog.handleSave();
        expect(close).not.toHaveBeenCalled();
    });

    it('leaves individual totals alone when renumbering unless the total is edited', () => {
        const { close, dialog } = render();
        dialog.books[1].number.setValue(2);
        dialog.handleSave();
        expect(close.mock.calls[0][0].volumes).not.toHaveProperty('totalVolumes');
        dialog.total.markAsDirty();
        dialog.handleSave();
        expect(close.mock.calls[1][0].volumes.totalVolumes).toBe(3);
    });

    it('can clear total and individual volume numbers', () => {
        const { close, dialog } = render();
        dialog.total.setValue(null);
        dialog.books[0].number.setValue(null);
        dialog.handleSave();
        expect(close.mock.calls[0][0].volumes.totalVolumes).toBeNull();
        expect(close.mock.calls[0][0].volumes.books[0].volumeNumber).toBeNull();
    });
});
