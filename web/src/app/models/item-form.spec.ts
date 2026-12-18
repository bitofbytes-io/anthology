import { BookStatus, Formats, Item } from './index';
import { editConflict, seriesLength, toFormValue } from './item-form';

describe('toFormValue', () => {
    const item: Item = {
        id: '1',
        title: 'Neuromancer',
        creator: 'William Gibson',
        itemType: 'book',
        releaseYear: 1984,
        pageCount: 271,
        currentPage: 40,
        notes: 'Classic',
        readingStatus: BookStatus.Reading,
        createdAt: '2024-01-01T00:00:00Z',
        updatedAt: '2024-01-01T00:00:00Z',
    };

    it('counts trimmed series names in Unicode code points like the API', () => {
        expect(seriesLength('  ' + '📚'.repeat(200) + '  ')).toBe(200);
        expect(seriesLength('📚'.repeat(201))).toBe(201);
    });

    it('recognizes edits discarded by concurrent type or status changes', () => {
        const read = { ...item, readingStatus: BookStatus.Read, currentPage: null };
        expect(editConflict(read, { currentPage: 30 })).toBe(true);
        expect(editConflict(read, { title: 'New title' })).toBe(false);
        const game: Item = {
            ...item,
            itemType: 'game',
            pageCount: null,
            readingStatus: BookStatus.None,
            currentPage: null,
        };
        expect(editConflict(game, { isbn13: '9780306406157' })).toBe(true);
        expect(
            editConflict(game, { isbn13: '', pageCount: null, readingStatus: BookStatus.None }),
        ).toBe(false);
        expect(editConflict(item, { platform: '', ageGroup: '  ' })).toBe(false);
        expect(editConflict(item, { platform: 'PC' })).toBe(true);
        expect(editConflict(item, { currentPage: 30 })).toBe(false);
    });

    it('returns empty defaults when neither item nor draft is given', () => {
        expect(toFormValue(null, null)).toEqual(
            expect.objectContaining({
                title: '',
                itemType: 'book',
                releaseYear: null,
                format: Formats.Unknown,
                readingStatus: BookStatus.None,
                readAt: null,
            }),
        );
    });

    it('applies a draft, parsing string numbers', () => {
        const value = toFormValue(null, {
            title: 'Dune',
            releaseYear: '1965' as unknown as number,
            pageCount: 'abc' as unknown as number,
            rating: '8' as unknown as number,
            readingStatus: BookStatus.Reading,
            currentPage: '12' as unknown as number,
        });

        expect(value).toEqual(
            expect.objectContaining({
                title: 'Dune',
                creator: '',
                releaseYear: 1965,
                pageCount: null,
                rating: 8,
                currentPage: 12,
            }),
        );
    });

    it('applies an item', () => {
        expect(toFormValue(item, null)).toEqual(
            expect.objectContaining({
                title: 'Neuromancer',
                releaseYear: 1984,
                pageCount: 271,
                currentPage: 40,
                isbn13: '',
                readingStatus: BookStatus.Reading,
            }),
        );
    });

    it('lets the item win over the draft', () => {
        const value = toFormValue(item, { title: 'Draft title', platform: 'PC', pageCount: 999 });

        expect(value.title).toBe('Neuromancer');
        expect(value.pageCount).toBe(271);
        expect(value.platform).toBe('');
    });

    it('keeps the draft readingStatus and readAt when the item lacks valid values for both', () => {
        const readAt = '2024-05-01T00:00:00.000Z';
        const draft = { readingStatus: BookStatus.Read, readAt };

        const missing = toFormValue(
            { ...item, readingStatus: undefined, readAt: undefined },
            draft,
        );
        expect(missing.readingStatus).toBe(BookStatus.Read);
        expect(missing.readAt).toEqual(new Date(readAt));

        const invalid = toFormValue(
            { ...item, readingStatus: 'bogus' as BookStatus, readAt: 'not-a-date' },
            draft,
        );
        expect(invalid.readingStatus).toBe(BookStatus.Read);
        expect(invalid.readAt).toEqual(new Date(readAt));
    });

    it('clears readAt and currentPage unless the status is Read / Reading', () => {
        const readAt = '2024-05-01T00:00:00.000Z';

        const finished = toFormValue(null, {
            readingStatus: BookStatus.Read,
            readAt,
            currentPage: 5,
        });
        expect(finished.readAt).toEqual(new Date(readAt));
        expect(finished.currentPage).toBeNull();

        const unread = toFormValue({ ...item, readingStatus: BookStatus.None, readAt }, null);
        expect(unread.readAt).toBeNull();
        expect(unread.currentPage).toBeNull();
    });
});
