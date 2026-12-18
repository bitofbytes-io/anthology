import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { environment } from '../config/environment';
import { ItemService, LibraryFilters } from './item.service';

describe(ItemService.name, () => {
    it('uses the same library filters for list and export and keeps search options local to list', () => {
        TestBed.configureTestingModule({
            providers: [provideHttpClient(), provideHttpClientTesting()],
        });
        const service = TestBed.inject(ItemService);
        const http = TestBed.inject(HttpTestingController);
        const base = `${environment.apiUrl}/items`;
        const filters: LibraryFilters = { itemType: 'book', status: 'reading', shelfStatus: 'on' };

        for (const [scope, query] of [
            [filters, '?type=book&status=reading&shelf_status=on'],
            [{ shelfStatus: 'all' }, ''],
        ] as const) {
            service.list({ ...scope, query: 'two words', limit: 5 }).subscribe();
            service.exportCsv(scope).subscribe();
            http.expectOne(`${base}${query}${query ? '&' : '?'}query=two%20words&limit=5`).flush({
                items: [],
            });
            http.expectOne(`${base}/export${query}`).flush(new Blob());
        }
        http.verify();
    });
});
