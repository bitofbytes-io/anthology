import { inject, Injectable } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { map, Observable } from 'rxjs';

import {
    normalizeDateOutput,
    parseInteger,
    parseNumber,
} from '../components/item-form/item-form.utils';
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
import { CsvCommitResult, CsvCommitRow, CsvImportPreview } from '../models/import';

const INTEGER_FIELDS = [
    'releaseYear',
    'pageCount',
    'currentPage',
    'rating',
    'volumeNumber',
    'totalVolumes',
] as const satisfies readonly (keyof ItemForm)[];

@Injectable({ providedIn: 'root' })
export class ItemService {
    private readonly http = inject(HttpClient);
    private readonly baseUrl = `${environment.apiUrl}/items`;

    list(filters?: {
        itemType?: ItemType;
        letter?: string;
        status?: BookStatus;
        shelfStatus?: ShelfStatusFilter;
        query?: string;
        limit?: number;
    }): Observable<Item[]> {
        let params = new HttpParams();
        if (filters?.itemType) {
            params = params.set('type', filters.itemType);
        }
        if (filters?.letter) {
            params = params.set('letter', filters.letter);
        }
        if (filters?.status) {
            params = params.set('status', filters.status);
        }
        if (filters?.shelfStatus && filters.shelfStatus !== ShelfStatusFilters.All) {
            params = params.set('shelf_status', filters.shelfStatus);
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
        const payload = this.normalizeForm(form);
        return this.http.post<Item>(this.baseUrl, payload);
    }

    update(id: string, form: Partial<ItemForm>): Observable<Item> {
        const payload = this.normalizeForm(form);
        return this.http.put<Item>(`${this.baseUrl}/${id}`, payload);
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
    commitCsvImport(rows: CsvCommitRow[]): Observable<CsvCommitResult> {
        return this.http.post<CsvCommitResult>(`${this.baseUrl}/import/commit`, { rows });
    }

    exportCsv(filters?: {
        itemType?: ItemType;
        status?: BookStatus;
        shelfStatus?: ShelfStatusFilter;
    }): Observable<Blob> {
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

    private normalizeForm(form: Partial<ItemForm>): Partial<ItemForm> {
        const payload = { ...form };
        const { itemType } = form;

        // Undefined fields stay omitted from JSON. Empty inputs explicitly clear the value.
        for (const field of INTEGER_FIELDS) {
            if (form[field] !== undefined) {
                payload[field] = parseInteger(form[field]);
            }
        }
        if (form.retailPriceUsd !== undefined) {
            payload.retailPriceUsd = parseNumber(form.retailPriceUsd);
        }
        if (form.readAt !== undefined) {
            payload.readAt = normalizeDateOutput(form.readAt);
        }
        if (form.readingStatus === undefined) {
            delete payload.readingStatus;
        }

        // Strip book-specific fields for non-books
        if (itemType && itemType !== 'book') {
            delete payload.pageCount;
            delete payload.currentPage;
            delete payload.isbn13;
            delete payload.isbn10;
            delete payload.format;
            delete payload.genre;
            delete payload.rating;
            delete payload.retailPriceUsd;
            delete payload.googleVolumeId;
            delete payload.readingStatus;
            delete payload.readAt;
            delete payload.seriesName;
            delete payload.volumeNumber;
            delete payload.totalVolumes;
        }

        // Strip game-specific fields for non-games
        if (itemType && itemType !== 'game') {
            delete payload.platform;
            delete payload.ageGroup;
            delete payload.playerCount;
        }

        return payload;
    }
}
