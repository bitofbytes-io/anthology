import { TestBed } from '@angular/core/testing';
import { HttpClientTestingModule, HttpTestingController } from '@angular/common/http/testing';
import { firstValueFrom } from 'rxjs';

import { AuthService } from './auth.service';
import { environment } from '../config/environment';

describe(AuthService.name, () => {
    let service: AuthService;
    let httpMock: HttpTestingController;
    let redirectSpy: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
        TestBed.configureTestingModule({
            imports: [HttpClientTestingModule],
        });

        service = TestBed.inject(AuthService);
        httpMock = TestBed.inject(HttpTestingController);

        redirectSpy = vi.spyOn(service as any, 'redirectTo');
    });

    afterEach(() => {
        httpMock.verify();
    });

    function loadSession() {
        const result = firstValueFrom(service.ensureSession());
        const req = httpMock.expectOne(`${environment.apiUrl}/session`);
        expect(req.request.withCredentials).toBe(true);
        req.flush({
            authenticated: true,
            user: { id: '1', email: 'user@example.com', name: 'User', avatarUrl: 'avatar.png' },
        });
        return result;
    }

    it('redirects to Google OAuth without redirectTo when none is provided', () => {
        service.loginWithGoogle();

        expect(redirectSpy).toHaveBeenCalledWith(`${environment.apiUrl}/auth/google`);
    });

    it('redirects to Google OAuth with redirectTo when provided', () => {
        service.loginWithGoogle('/items');

        expect(redirectSpy).toHaveBeenCalledWith(
            `${environment.apiUrl}/auth/google?redirectTo=%2Fitems`,
        );
    });

    it('omits redirectTo when it points back to login', () => {
        service.loginWithGoogle('/login');

        expect(redirectSpy).toHaveBeenCalledWith(`${environment.apiUrl}/auth/google`);
    });

    it('caches the session after the first request', async () => {
        expect(await loadSession()).toBe(true);
        expect(service.isAuthenticated()).toBe(true);

        const cachedResult = firstValueFrom(service.ensureSession());
        httpMock.expectNone(`${environment.apiUrl}/session`);
        expect(await cachedResult).toBe(true);
    });

    it('retries after the session store recovers', async () => {
        const result = firstValueFrom(service.ensureSession());
        httpMock
            .expectOne(`${environment.apiUrl}/session`)
            .flush({}, { status: 503, statusText: 'Unavailable' });
        await expect(result).rejects.toMatchObject({ status: 503 });
        expect(await loadSession()).toBe(true);
    });
    it('caches a 401 as unauthenticated', async () => {
        const result = firstValueFrom(service.ensureSession());
        const req = httpMock.expectOne(`${environment.apiUrl}/session`);
        req.flush({ message: 'unauthorized' }, { status: 401, statusText: 'Unauthorized' });

        expect(await result).toBe(false);
        expect(service.isAuthenticated()).toBe(false);

        const cachedResult = firstValueFrom(service.ensureSession());
        httpMock.expectNone(`${environment.apiUrl}/session`);
        expect(await cachedResult).toBe(false);
    });

    it('clears session state on logout success', async () => {
        await loadSession();

        service.logout().subscribe();

        const req = httpMock.expectOne(`${environment.apiUrl}/session`);
        expect(req.request.method).toBe('DELETE');
        expect(req.request.withCredentials).toBe(true);
        req.flush(null);

        expect(service.isAuthenticated()).toBe(false);
    });

    it('does not throw on 401 logout responses', () => {
        let error: unknown;
        service.logout().subscribe({
            error: (err) => {
                error = err;
            },
        });

        const req = httpMock.expectOne(`${environment.apiUrl}/session`);
        req.flush({ message: 'unauthorized' }, { status: 401, statusText: 'Unauthorized' });

        expect(error).toBeUndefined();
        expect(service.isAuthenticated()).toBe(false);
    });
});
