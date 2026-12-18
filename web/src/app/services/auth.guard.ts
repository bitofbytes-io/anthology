import { inject } from '@angular/core';
import { CanActivateFn, Router, UrlTree } from '@angular/router';
import { catchError, map, Observable, of } from 'rxjs';

import { AuthService } from './auth.service';

export const authGuard: CanActivateFn = (_route, state): Observable<boolean | UrlTree> => {
    const authService = inject(AuthService);
    const router = inject(Router);

    const login = (error?: string) =>
        router.createUrlTree(['/login'], {
            queryParams: { redirectTo: state.url || undefined, error },
        });
    return authService.ensureSession().pipe(
        map((isAuthed) => isAuthed || login()),
        catchError(() => of(login('internal_error'))),
    );
};
