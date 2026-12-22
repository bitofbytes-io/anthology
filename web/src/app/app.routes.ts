import { inject } from '@angular/core';
import { Router, Routes } from '@angular/router';

import { pendingWritesGuard } from './services/pending-writes.guard';
import { authGuard } from './services/auth.guard';

export const routes: Routes = [
    {
        path: '',
        canActivate: [authGuard],
        loadComponent: () =>
            import('./components/app-shell/app-shell.component').then((m) => m.AppShellComponent),
        children: [
            {
                path: '',
                loadComponent: () =>
                    import('./pages/items/items-page.component').then((m) => m.ItemsPageComponent),
            },
            {
                path: 'shelves',
                canDeactivate: [pendingWritesGuard],
                loadComponent: () =>
                    import('./pages/shelves/shelves-page/shelves-page.component').then(
                        (m) => m.ShelvesPageComponent,
                    ),
            },
            {
                path: 'shelves/add',
                loadComponent: () =>
                    import('./pages/shelves/add-shelf-page/add-shelf-page.component').then(
                        (m) => m.AddShelfPageComponent,
                    ),
            },
            {
                path: 'shelves/:id',
                canDeactivate: [pendingWritesGuard],
                loadComponent: () =>
                    import('./pages/shelves/shelf-detail-page/shelf-detail-page.component').then(
                        (m) => m.ShelfDetailPageComponent,
                    ),
            },
            {
                path: 'items/add',
                pathMatch: 'full',
                data: { desk: true },
                canMatch: [
                    () => {
                        const router = inject(Router);
                        const queryParams = router.currentNavigation()?.initialUrl.queryParams;
                        return queryParams?.['prefill'] === 'series'
                            ? router.createUrlTree(['/items/add/single'], { queryParams })
                            : true;
                    },
                ],
                canDeactivate: [pendingWritesGuard],
                loadComponent: () =>
                    import('./pages/add-item/csv-import/csv-import.component').then(
                        (m) => m.CsvImportComponent,
                    ),
            },
            {
                path: 'items/add/single',
                canDeactivate: [pendingWritesGuard],
                loadComponent: () =>
                    import('./pages/add-item/add-item-page.component').then(
                        (m) => m.AddItemPageComponent,
                    ),
            },
            {
                path: 'items/:id/edit',
                loadComponent: () =>
                    import('./pages/edit-item/edit-item-page.component').then(
                        (m) => m.EditItemPageComponent,
                    ),
            },
            {
                path: 'items/:id',
                canDeactivate: [pendingWritesGuard],
                loadComponent: () =>
                    import('./pages/items/book-details.component').then(
                        (m) => m.BookDetailsComponent,
                    ),
            },
            {
                path: 'series',
                loadComponent: () =>
                    import('./pages/series/series-detail-page.component').then(
                        (m) => m.SeriesDetailPageComponent,
                    ),
            },
        ],
    },
    {
        path: 'login',
        loadComponent: () =>
            import('./pages/login/login-page.component').then((m) => m.LoginPageComponent),
    },
    { path: '**', redirectTo: '' },
];
