import { BookStatus, Formats, Item } from '../../models';
import { toFormValue } from './item-form.utils';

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
