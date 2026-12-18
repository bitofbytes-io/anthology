import { parseInteger, parseNumber } from '../../../components/item-form/item-form.utils';
import { ItemForm } from '../../../models';
import { SearchCategoryConfig } from './search-categories';

/** Normalizes a partial lookup result into a complete item draft for the given category. */
export function composeLookupDraft(
    partial: Partial<ItemForm>,
    category: SearchCategoryConfig,
): ItemForm {
    return {
        title: partial.title ?? '',
        creator: partial.creator ?? '',
        itemType: category.itemType,
        releaseYear: parseInteger(partial.releaseYear),
        pageCount: parseInteger(partial.pageCount),
        isbn13: partial.isbn13 ?? '',
        isbn10: partial.isbn10 ?? '',
        description: partial.description ?? '',
        coverImage: partial.coverImage ?? '',
        genre: partial.genre,
        retailPriceUsd: parseNumber(partial.retailPriceUsd),
        googleVolumeId: partial.googleVolumeId ?? '',
        platform: partial.platform ?? '',
        ageGroup: partial.ageGroup ?? '',
        playerCount: partial.playerCount ?? '',
        notes: partial.notes ?? '',
        seriesName: partial.seriesName ?? '',
        volumeNumber: partial.volumeNumber ?? null,
        totalVolumes: partial.totalVolumes ?? null,
    };
}
