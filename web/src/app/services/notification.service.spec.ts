import { TestBed } from '@angular/core/testing';
import { MatSnackBar } from '@angular/material/snack-bar';

import { NotificationService } from './notification.service';

describe('NotificationService', () => {
    let service: NotificationService;
    let open: ReturnType<typeof vi.fn>;

    beforeEach(() => {
        open = vi.fn();
        TestBed.configureTestingModule({
            providers: [{ provide: MatSnackBar, useValue: { open } }],
        });
        service = TestBed.inject(NotificationService);
    });

    it.each([
        ['success', 4000, ['notification-success']],
        ['error', 5000, ['notification-error']],
        ['warn', 4000, ['notification-warn']],
        ['info', 4000, undefined],
    ] as const)('uses the default duration and styling for %s', (kind, duration, panelClass) => {
        service[kind]('Test message');

        expect(open).toHaveBeenCalledWith('Test message', 'Dismiss', {
            duration,
            horizontalPosition: 'center',
            verticalPosition: 'bottom',
            panelClass,
        });
    });

    it('honors a custom duration', () => {
        service.error('Test message', { duration: 2000 });

        expect(open).toHaveBeenCalledWith(
            'Test message',
            'Dismiss',
            expect.objectContaining({ duration: 2000 }),
        );
    });
});
