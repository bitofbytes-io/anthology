import { inject, Injectable } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { map, Observable } from 'rxjs';

import { environment } from '../config/environment';
import {
    BookStatus,
    DuplicateCheckInput,
    DuplicateMatch,
    Item,
    ItemForm,
    ItemType,
    ShelfStatusFilter,
    ShelfStatusFilters,
} from '../models';
import {
    ImportSource,
    CsvCandidate,
    CsvCommitResult,
    CsvCommitRow,
    CsvImportPreview,
} from '../models/import';

export interface LibraryFilters {
    itemType?: ItemType;
    status?: BookStatus;
    shelfStatus?: ShelfStatusFilter;
}

function libraryParams(filters?: LibraryFilters): HttpParams {
    let params = new HttpParams();
    if (filters?.itemType) {
        params = params.set('type', filters.itemType);
    }
    if (filters?.status) {
        params = params.set('status', filters.status);
    }
    if (filters?.shelfStatus && filters.shelfStatus !== ShelfStatusFilters.All) {
        params = params.set('shelf_status', filters.shelfStatus);
    }
    return params;
}

@Injectable({ providedIn: 'root' })
export class ItemService {
    private readonly http = inject(HttpClient);
    private readonly baseUrl = `${environment.apiUrl}/items`;

    list(
        filters?: LibraryFilters & { letter?: string; query?: string; limit?: number },
    ): Observable<Item[]> {
        let params = libraryParams(filters);
        if (filters?.letter) {
            params = params.set('letter', filters.letter);
        }
        if (filters?.query) {
            params = params.set('query', filters.query);
        }
        if (filters?.limit && filters.limit > 0) {
            params = params.set('limit', filters.limit.toString());
        }

        return this.http
            .get<{
                items: Item[];
            }>(this.baseUrl, { params: params.keys().length ? params : undefined })
            .pipe(map((response) => response.items));
    }

    get(id: string): Observable<Item> {
        return this.http.get<Item>(`${this.baseUrl}/${id}`);
    }

    create(form: ItemForm): Observable<Item> {
        return this.http.post<Item>(this.baseUrl, form);
    }

    update(id: string, form: Partial<ItemForm>): Observable<Item> {
        return this.http.put<Item>(`${this.baseUrl}/${id}`, form);
    }

    delete(id: string): Observable<void> {
        return this.http.delete<void>(`${this.baseUrl}/${id}`);
    }

    resync(id: string): Observable<Item> {
        return this.http.post<Item>(`${this.baseUrl}/${id}/resync`, {});
    }

    /** Reviews a CSV without saving anything. */
    previewCsvImport(file: File): Observable<CsvImportPreview> {
        const formData = new FormData();
        formData.append('file', file);
        return this.http.post<CsvImportPreview>(`${this.baseUrl}/import/preview`, formData);
    }

    /** Saves reviewed rows exactly as previewed; the server does no catalog lookups. */
    previewDrafts(
        rows: { row: number; source: ImportSource; item: object }[],
    ): Observable<CsvCandidate[]> {
        return this.http.post<CsvCandidate[]>(`${this.baseUrl}/import/drafts`, { rows });
    }

    commitCsvImport(rows: CsvCommitRow[]): Observable<CsvCommitResult> {
        return this.http.post<CsvCommitResult>(`${this.baseUrl}/import/commit`, { rows });
    }

    exportCsv(filters?: LibraryFilters): Observable<Blob> {
        const params = libraryParams(filters);
        return this.http.get(`${this.baseUrl}/export`, {
            params: params.keys().length ? params : undefined,
            responseType: 'blob',
        });
    }

    checkDuplicates(input: DuplicateCheckInput): Observable<DuplicateMatch[]> {
        let params = new HttpParams();
        if (input.title) {
            params = params.set('title', input.title);
        }
        if (input.isbn13) {
            params = params.set('isbn13', input.isbn13);
        }
        if (input.isbn10) {
            params = params.set('isbn10', input.isbn10);
        }

        return this.http
            .get<{
                duplicates: DuplicateMatch[];
            }>(`${this.baseUrl}/duplicates`, { params: params.keys().length ? params : undefined })
            .pipe(map((response) => response.duplicates));
    }
}
