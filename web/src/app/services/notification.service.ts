import { Injectable, inject } from '@angular/core';
import { MatSnackBar } from '@angular/material/snack-bar';

interface NotificationOptions {
    duration?: number;
}

@Injectable({ providedIn: 'root' })
export class NotificationService {
    private readonly snackBar = inject(MatSnackBar);

    success(message: string, options: NotificationOptions = {}) {
        return this.show(message, options.duration, ['notification-success']);
    }

    error(message: string, options: NotificationOptions = {}) {
        return this.show(message, options.duration ?? 5000, ['notification-error']);
    }

    info(message: string, options: NotificationOptions = {}) {
        return this.show(message, options.duration);
    }

    warn(message: string, options: NotificationOptions = {}) {
        return this.show(message, options.duration, ['notification-warn']);
    }

    private show(message: string, duration = 4000, panelClass?: string[]) {
        return this.snackBar.open(message, 'Dismiss', {
            duration,
            horizontalPosition: 'center',
            verticalPosition: 'bottom',
            panelClass,
        });
    }
}
