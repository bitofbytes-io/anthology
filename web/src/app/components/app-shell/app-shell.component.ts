import { ChangeDetectionStrategy, Component, DestroyRef, inject, computed } from '@angular/core';
import { Router, RouterLink, RouterOutlet } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { MatIcon } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';
import { ThemeService } from '../../services/theme.service';
import { AuthService } from '../../services/auth.service';
import { NotificationService } from '../../services/notification.service';
import { LibraryActionsService } from '../../services/library-actions.service';

@Component({
    selector: 'app-shell',
    standalone: true,
    imports: [RouterOutlet, RouterLink, MatIcon, MatButtonModule],
    templateUrl: './app-shell.component.html',
    styleUrl: './app-shell.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AppShellComponent {
    private readonly router = inject(Router);
    private readonly authService = inject(AuthService);
    private readonly notification = inject(NotificationService);
    private readonly libraryActions = inject(LibraryActionsService);
    private readonly destroyRef = inject(DestroyRef);

    readonly theme = inject(ThemeService);
    readonly user = this.authService.currentUser;
    readonly initial = (this.user?.name || this.user?.email || '').trim().charAt(0).toUpperCase();
    readonly modes = [
        { label: 'System', icon: 'devices', value: null },
        { label: 'Light', icon: 'light_mode', value: 'light' },
        { label: 'Dark', icon: 'dark_mode', value: 'dark' },
    ] as const;
    readonly active = computed(() => {
        const url = this.router.lastSuccessfulNavigation()?.finalUrl?.toString() ?? this.router.url;
        if (url.startsWith('/shelves')) return 'shelves';
        if (url.startsWith('/items/add')) return url.includes('scan=1') ? 'scan' : 'import';
        return 'library';
    });
    // Each route starts at the top. Library restores its saved offset after
    // loading the matching page when the reader uses Back.
    onPageOpened(): void {
        if (document.scrollingElement) document.scrollingElement.scrollTop = 0;
    }

    handleAction(actionId: string): void {
        if (actionId === 'logout') {
            this.logout();
            return;
        }

        if (actionId === 'export-library') {
            this.exportLibrary();
            return;
        }
    }

    private exportLibrary(): void {
        const currentRoute = this.router.url.split('?')[0];
        const navigation =
            currentRoute === '/' ? Promise.resolve(true) : this.router.navigateByUrl('/');
        navigation.then((navigated) => {
            if (navigated) {
                this.libraryActions.requestExport();
            }
        });
    }

    private logout(): void {
        this.authService
            .logout()
            .pipe(takeUntilDestroyed(this.destroyRef))
            .subscribe({
                next: () => {
                    this.router.navigate(['/login']);
                },
                error: () => {
                    this.notification.error('We could not clear your session; please try again.');

                    this.router.navigate(['/login']);
                },
            });
    }
}
