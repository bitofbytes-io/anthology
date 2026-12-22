import { Component, ChangeDetectionStrategy } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withDisabledInitialNavigation } from '@angular/router';
import { MatSnackBar } from '@angular/material/snack-bar';
import { of } from 'rxjs';

import { AppShellComponent } from './app-shell.component';
import { AuthService } from '../../services/auth.service';

@Component({
    selector: 'app-test-page',
    standalone: true,
    changeDetection: ChangeDetectionStrategy.Eager,
    template: '<p>Test Page</p>',
})
class TestPageComponent {}

describe(AppShellComponent.name, () => {
    let authServiceSpy: { logout: ReturnType<typeof vi.fn> };
    let snackBarSpy: { open: ReturnType<typeof vi.fn> };

    beforeEach(async () => {
        authServiceSpy = {
            logout: vi.fn().mockName('AuthService.logout'),
        };
        snackBarSpy = {
            open: vi.fn().mockName('MatSnackBar.open'),
        };
        authServiceSpy.logout.mockReturnValue(of(void 0));

        await TestBed.configureTestingModule({
            imports: [AppShellComponent],
            providers: [
                provideRouter(
                    [
                        {
                            path: '',
                            component: TestPageComponent,
                        },
                    ],
                    withDisabledInitialNavigation(),
                ),
                {
                    provide: AuthService,
                    useValue: {
                        ...authServiceSpy,
                        currentUser: { name: 'Reader', email: 'reader@example.test' },
                    },
                },
                { provide: MatSnackBar, useValue: snackBarSpy },
            ],
        }).compileComponents();
    });

    it('keeps destinations, settings and the routed page accessible', () => {
        const fixture = TestBed.createComponent(AppShellComponent);
        fixture.detectChanges();
        const root = fixture.nativeElement as HTMLElement;
        expect(
            Array.from(root.querySelectorAll('nav a'), (link) => link.getAttribute('href')),
        ).toEqual(['/', '/shelves', '/items/add?scan=1']);
        expect(root.querySelector('router-outlet')).toBeTruthy();
        root.querySelector<HTMLButtonElement>('button.profile')!.click();
        fixture.detectChanges();
        expect(root.querySelector('dialog[open]')?.textContent).toContain('Log out');
    });

    it('shows the signed-in reader and lets them return to the system appearance', () => {
        const fixture = TestBed.createComponent(AppShellComponent);
        fixture.detectChanges();
        const root = fixture.nativeElement as HTMLElement;
        expect(root.querySelector('button.profile')?.textContent.trim()).toBe('R');
        expect(root.querySelector('.identity')?.textContent).toContain('reader@example.test');
        expect(root.querySelector('dialog a')?.getAttribute('href')).toBe('/items/add');
        const modes = root.querySelectorAll<HTMLButtonElement>('.modes button');
        modes[2].click();
        expect(fixture.componentInstance.theme.effectiveTheme()).toBe('dark');
        modes[0].click();
        expect(fixture.componentInstance.theme.selectedTheme()).toBeNull();
    });
});
