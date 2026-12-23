import { Item } from './item';

export type SeriesStatus = 'complete' | 'incomplete' | 'unknown';

export interface SeriesSummary {
    seriesName: string;
    ownedCount: number;
    totalVolumes?: number | null;
    missingCount?: number | null;
    status: SeriesStatus;
    items?: Item[];
    missingVolumes?: number[];
}

export interface SeriesListResponse {
    series: SeriesSummary[];
}

export interface MissingVolume {
    seriesName: string;
    volumeNumber: number;
}

export const SERIES_STATUS_LABELS: Record<SeriesStatus, string> = {
    complete: 'Complete',
    incomplete: 'Incomplete',
    unknown: 'Total not set',
};

export function seriesStatusLabel(series: SeriesSummary): string {
    if (series.status === 'unknown' && series.missingCount === 0) {
        const highest = series.items?.reduce((n, item) => Math.max(n, item.volumeNumber ?? 0), 0);
        if (highest) return `No gaps through Vol. ${highest}`;
    }
    return SERIES_STATUS_LABELS[series.status];
}

export interface SeriesUpdate {
    newName: string;
    volumes?: {
        totalVolumes?: number | null;
        books: { id: string; volumeNumber: number | null; updatedAt: string }[];
    };
}
