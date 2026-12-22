import { inject, Injectable } from '@angular/core';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Observable, of, throwError } from 'rxjs';
import { catchError, map, tap } from 'rxjs/operators';

import { environment } from '../config/environment';

export interface User {
    id: string;
    email: string;
    name: string;
    avatarUrl: string;
}

export interface SessionStatus {
    authenticated: boolean;
    user?: User;
}

@Injectable({ providedIn: 'root' })
export class AuthService {
    private readonly http = inject(HttpClient);
    private readonly sessionUrl = `${environment.apiUrl}/session`;
    private readonly authUrl = `${environment.apiUrl}/auth`;

    private session: SessionStatus | null = null;

    get currentUser(): User | undefined {
        return this.session?.user;
    }

    isAuthenticated(): boolean {
        return this.session?.authenticated === true;
    }

    ensureSession(): Observable<boolean> {
        if (this.session) {
            return of(this.session.authenticated);
        }

        return this.http.get<SessionStatus>(this.sessionUrl, { withCredentials: true }).pipe(
            tap((status) => {
                this.session = status;
            }),
            map((status) => status.authenticated),
            catchError((error: HttpErrorResponse) => {
                if (error.status === 401) {
                    this.markUnauthenticated();
                    return of(false);
                }
                return throwError(() => error);
            }),
        );
    }

    loginWithGoogle(redirectTo?: string): void {
        const params = new URLSearchParams();
        if (redirectTo && redirectTo !== '/login') {
            params.set('redirectTo', redirectTo);
        }
        const url = `${this.authUrl}/google${params.toString() ? '?' + params.toString() : ''}`;
        this.redirectTo(url);
    }

    logout(): Observable<void> {
        return this.http.delete<void>(this.sessionUrl, { withCredentials: true }).pipe(
            tap(() => this.markUnauthenticated()),
            catchError((error: HttpErrorResponse) => {
                this.markUnauthenticated();
                if (error.status === 401) {
                    return of(void 0);
                }
                return throwError(() => error);
            }),
        );
    }

    markUnauthenticated(): void {
        this.session = { authenticated: false };
    }

    private redirectTo(url: string): void {
        window.location.href = url;
    }
}
