import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { of, throwError } from 'rxjs';

import { LoginPageComponent } from './login-page.component';
import { AuthService } from '../../services/auth.service';

describe(LoginPageComponent.name, () => {
    let authServiceSpy: {
        loginWithGoogle: ReturnType<typeof vi.fn>;
        logout: ReturnType<typeof vi.fn>;
    };

    beforeEach(() => {
        authServiceSpy = { loginWithGoogle: vi.fn(), logout: vi.fn() };
    });

    function createComponent(params: Record<string, string> = {}) {
        TestBed.configureTestingModule({
            imports: [LoginPageComponent],
            providers: [
                { provide: AuthService, useValue: authServiceSpy },
                {
                    provide: ActivatedRoute,
                    useValue: { snapshot: { queryParamMap: convertToParamMap(params) } },
                },
            ],
        });
        const fixture = TestBed.createComponent(LoginPageComponent);
        fixture.detectChanges();
        return fixture;
    }

    it.each(['/items', undefined])('starts Google login with redirect %s', (redirectTo) => {
        const fixture = createComponent(redirectTo ? { redirectTo } : {});
        fixture.nativeElement.querySelector('.google-button').click();
        expect(authServiceSpy.loginWithGoogle).toHaveBeenCalledWith(redirectTo);
        expect(fixture.componentInstance.submitting()).toBe(true);
    });

    it('shows the error message from the query parameters', () => {
        const fixture = createComponent({
            error: 'access_denied',
            message: 'Your account is not authorized.',
        });
        expect(fixture.componentInstance.errorMessage()).toBe('Your account is not authorized.');
    });

    it('shows a default error message without a custom message', () => {
        const fixture = createComponent({ error: 'unknown_error' });
        expect(fixture.componentInstance.errorMessage()).toContain('An error occurred');
    });

    it('clears the session when clearSession is called', () => {
        authServiceSpy.logout.mockReturnValue(of(void 0));
        const fixture = createComponent();
        const component = fixture.componentInstance;

        component.clearSession();

        expect(authServiceSpy.logout).toHaveBeenCalled();
        expect(component.submitting()).toBe(false);
    });

    it('shows error when logout fails', () => {
        authServiceSpy.logout.mockReturnValue(throwError(() => new Error('Network error')));
        const fixture = createComponent();
        const component = fixture.componentInstance;

        component.clearSession();

        expect(component.errorMessage()).toContain('could not clear');
        expect(component.submitting()).toBe(false);
    });
});
