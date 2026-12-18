import { BookStatus, Formats, Item, ItemForm } from './index';

const EMPTY_FORM: ItemForm = {
    title: '',
    creator: '',
    itemType: 'book',
    releaseYear: null,
    pageCount: null,
    currentPage: null,
    isbn13: '',
    isbn10: '',
    description: '',
    coverImage: '',
    format: Formats.Unknown,
    genre: '',
    rating: null,
    retailPriceUsd: null,
    googleVolumeId: '',
    platform: '',
    ageGroup: '',
    playerCount: '',
    readingStatus: BookStatus.None,
    readAt: null,
    notes: '',
    seriesName: '',
    volumeNumber: null,
    totalVolumes: null,
};

// Draft fields copied as-is when present; the remaining fields need parsing.
const DRAFT_PASSTHROUGH_FIELDS = [
    'title',
    'creator',
    'itemType',
    'notes',
    'isbn13',
    'isbn10',
    'description',
    'coverImage',
    'format',
    'genre',
    'googleVolumeId',
    'platform',
    'ageGroup',
    'playerCount',
    'seriesName',
] as const;

export function parseInteger(value: unknown): number | null {
    if (value === null || value === undefined || value === '') {
        return null;
    }
    const parsed = parseNumber(value);
    return Number.isSafeInteger(parsed) ? parsed : null;
}

export function parseNumber(value: unknown): number | null {
    if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : null;
}

export function normalizeStatus(value: unknown): BookStatus | null {
    return Object.values(BookStatus).includes(value as BookStatus) ? (value as BookStatus) : null;
}

export function normalizeDateInput(value: string | Date | null | undefined): Date | null {
    if (!value) {
        return null;
    }
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? null : date;
}

export function normalizeDateOutput(value: ItemForm['readAt']): string | null {
    return normalizeDateInput(value)?.toISOString() ?? null;
}

/**
 * Builds the form value from the empty defaults, then the draft, then the item
 * (item values win). A missing or invalid item readingStatus / readAt falls back to the
 * draft (or empty default) value. Only then are readAt / currentPage cleared, unless the
 * resulting status is Read / Reading.
 */
export function toFormValue(item: Item | null, draft: Partial<ItemForm> | null): ItemForm {
    let next: ItemForm = { ...EMPTY_FORM };

    if (draft) {
        const present = DRAFT_PASSTHROUGH_FIELDS.filter((field) => draft[field] != null);
        Object.assign(next, Object.fromEntries(present.map((field) => [field, draft[field]])));
        next = {
            ...next,
            releaseYear: parseInteger(draft.releaseYear),
            pageCount: parseInteger(draft.pageCount),
            currentPage: parseInteger(draft.currentPage),
            rating: parseInteger(draft.rating),
            retailPriceUsd: parseNumber(draft.retailPriceUsd),
            readingStatus: normalizeStatus(draft.readingStatus) ?? next.readingStatus,
            readAt: normalizeDateInput(draft.readAt),
            volumeNumber: parseInteger(draft.volumeNumber),
            totalVolumes: parseInteger(draft.totalVolumes),
        };
    }

    if (item) {
        next = {
            ...next,
            title: item.title,
            creator: item.creator,
            itemType: item.itemType,
            releaseYear: item.releaseYear ?? null,
            pageCount: item.pageCount ?? null,
            currentPage: item.currentPage ?? null,
            isbn13: item.isbn13 ?? '',
            isbn10: item.isbn10 ?? '',
            description: item.description ?? '',
            coverImage: item.coverImage ?? '',
            format: item.format || Formats.Unknown,
            genre: item.genre ?? '',
            rating: item.rating ?? null,
            retailPriceUsd: item.retailPriceUsd ?? null,
            googleVolumeId: item.googleVolumeId ?? '',
            platform: item.platform ?? '',
            ageGroup: item.ageGroup ?? '',
            playerCount: item.playerCount ?? '',
            notes: item.notes,
            readingStatus: normalizeStatus(item.readingStatus) ?? next.readingStatus,
            readAt: normalizeDateInput(item.readAt) ?? next.readAt,
            seriesName: item.seriesName ?? '',
            volumeNumber: item.volumeNumber ?? null,
            totalVolumes: item.totalVolumes ?? null,
        };
    }

    if (next.readingStatus !== BookStatus.Read) {
        next.readAt = null;
    }
    if (next.readingStatus !== BookStatus.Reading) {
        next.currentPage = null;
    }

    return next;
}

export const INTEGER_FIELDS = [
    'releaseYear',
    'pageCount',
    'currentPage',
    'rating',
    'volumeNumber',
    'totalVolumes',
] as const satisfies readonly (keyof ItemForm)[];

export const BOOK_FIELDS = [
    'pageCount',
    'isbn13',
    'isbn10',
    'format',
    'genre',
    'rating',
    'retailPriceUsd',
    'googleVolumeId',
    'readingStatus',
    'seriesName',
    'volumeNumber',
    'totalVolumes',
    'currentPage',
    'readAt',
] as const;
export const GAME_FIELDS = ['platform', 'ageGroup', 'playerCount'] as const;

export function normalizeForm(form: ItemForm): ItemForm {
    const payload = { ...form };
    for (const key of INTEGER_FIELDS) {
        if (form[key] !== undefined) payload[key] = parseInteger(form[key]);
    }
    if (form.retailPriceUsd !== undefined)
        payload.retailPriceUsd = parseNumber(form.retailPriceUsd);
    if (form.itemType === 'book') {
        payload.readAt =
            form.readingStatus === BookStatus.Read ? normalizeDateOutput(form.readAt) : null;
        if (form.readingStatus !== BookStatus.Reading) payload.currentPage = null;
    } else {
        for (const field of BOOK_FIELDS) delete payload[field];
    }
    if (form.itemType !== 'game') for (const field of GAME_FIELDS) delete payload[field];
    return payload;
}

// Include programmatic clears even when a control is still pristine.
export function itemChanges(item: Item, form: ItemForm): Partial<ItemForm> {
    const before = normalizeForm(toFormValue(item, null));
    const changes: Partial<ItemForm> = normalizeForm(form);
    for (const key of Object.keys(changes) as (keyof ItemForm)[]) {
        if (changes[key] === before[key]) delete changes[key];
    }
    return changes;
}

// The server normalizes dependent fields against the latest stored item. A
// concurrent status or type change can make a requested field inapplicable.
export function editConflict(item: Item, changes: Partial<ItemForm>): boolean {
    const saved = toFormValue(item, null);
    const discarded = (key: keyof ItemForm) => {
        const value = changes[key];
        return (
            value !== undefined && (typeof value === 'string' ? value.trim() : value) !== saved[key]
        );
    };
    return (
        (item.itemType !== 'book' && BOOK_FIELDS.some(discarded)) ||
        (item.itemType !== 'game' && GAME_FIELDS.some(discarded)) ||
        (changes.currentPage != null && item.readingStatus !== BookStatus.Reading) ||
        (changes.readAt != null && item.readingStatus !== BookStatus.Read)
    );
}

export function seriesLength(name: string | null): number {
    return Array.from(name?.trim() ?? '').length;
}
