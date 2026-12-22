import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter, Router } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { ItemService } from '../../../services/item.service';
import { ItemLookupService } from '../../../services/item-lookup.service';
import { CsvCommitResult, CsvCommitRow, CsvPreviewRow } from '../../../models/import';
import { CsvImportComponent } from './csv-import.component';
import { isbnList, validISBN } from './import-sources.component';
import { candidate, libraryMatch, rowWithItem } from './csv-import.fixtures';
describe('Import desk', () => {
    const previewCsvImport = vi.fn(),
        commitCsvImport = vi.fn(),
        previewDrafts = vi.fn(),
        lookup = vi.fn();
    function setup() {
        vi.resetAllMocks();
        TestBed.configureTestingModule({
            providers: [
                provideRouter([]),
                { provide: ItemLookupService, useValue: { lookup } },
                {
                    provide: ItemService,
                    useValue: { previewCsvImport, commitCsvImport, previewDrafts },
                },
            ],
        });
        TestBed.inject(ActivatedRoute).snapshot.data = { desk: true };
        const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
        const fixture = TestBed.createComponent(CsvImportComponent);
        fixture.detectChanges();
        return { c: fixture.componentInstance, fixture, navigate };
    }
    it('distinguishes titles, ISBN batches, invalid check digits and ISBN-10 X', () => {
        expect(isbnList('1984')).toBeNull();
        expect(isbnList('A book, a story')).toBeNull();
        expect(isbnList('978-0-261-10221-7\nbad')).toHaveLength(2);
        expect(validISBN('0-8044-2957-X')).toBe(true);
        expect(validISBN('9780261102218')).toBe(false);
    });
    it('clears the scan link when the camera stops without losing the queue', () => {
        const { c, navigate } = setup();
        const route = TestBed.inject(ActivatedRoute);
        route.snapshot.queryParams = { scan: '1' };
        c.append([rowWithItem(2, 'ready', { title: 'One' })]);
        c.sources()!.toggleCamera();
        c.sources()!.stop();
        expect(navigate).toHaveBeenCalledWith([], {
            relativeTo: route,
            queryParams: { scan: null },
            queryParamsHandling: 'merge',
            replaceUrl: true,
        });
        expect(c.rows()).toHaveLength(1);
    });
    it('reviews five rows, resolves an edition and navigates once with saved IDs', () => {
        const { c, fixture, navigate } = setup();
        const rows: CsvPreviewRow[] = ['One', 'Two', 'Three'].map((title, i) =>
            rowWithItem(i + 2, 'ready', { title }),
        );
        rows.push(
            {
                ...rowWithItem(5, 'ready', { title: 'The Hobbit' }),
                status: 'needs_match',
                item: undefined,
                candidates: [candidate({ title: 'The Hobbit' })],
            },
            rowWithItem(
                6,
                'duplicate',
                { title: 'Dune' },
                { libraryMatches: [libraryMatch({ title: 'Dune' })] },
            ),
        );
        previewCsvImport.mockReturnValue(of({ rows }));
        c.addFiles([new File(['csv'], 'library.csv')]);
        expect(c.rows()).toHaveLength(5);
        expect(c.counts().selected).toBe(3);
        c.review();
        fixture.detectChanges();
        expect(fixture.nativeElement.querySelector('.candidate')).toBeTruthy();
        c.handleChoose({ row: 5, index: 0 });
        c.back();
        c.review();
        expect(c.counts().selected).toBe(4);
        expect(commitCsvImport).not.toHaveBeenCalled();
        const result = new Subject<CsvCommitResult>();
        commitCsvImport.mockReturnValue(result);
        c.handleCommit();
        c.handleCommit();
        expect(c.canDeactivate()).toBe(false);
        expect(commitCsvImport).toHaveBeenCalledTimes(1);
        const sent: CsvCommitRow[] = commitCsvImport.mock.calls[0][0];
        expect(sent.map((r) => r.row)).toEqual([2, 3, 4, 5]);
        expect(sent.every((r) => !('source' in r))).toBe(true);
        result.next({
            added: 4,
            skipped: 0,
            failed: 0,
            interrupted: 0,
            unprocessed: 0,
            rows: sent.map((r) => ({
                row: r.row,
                status: 'added',
                itemId: 'b' + r.row,
                title: r.item.title,
                identifier: '',
            })),
        });
        result.complete();
        expect(navigate).toHaveBeenCalledWith(['/'], {
            state: {
                importReport: {
                    added: 4,
                    skipped: 1,
                    unresolved: 0,
                    ids: ['b2', 'b3', 'b4', 'b5'],
                },
            },
        });
    });
    it('keeps unmatched entries after saving and rechecks before continuing review', () => {
        const { c, fixture, navigate } = setup();
        const edition = candidate({ title: 'Two' });
        c.append([
            rowWithItem(2, 'ready', { title: 'One' }),
            {
                ...rowWithItem(3, 'ready', { title: 'Two' }),
                status: 'needs_match',
                item: undefined,
                candidates: [edition],
            },
        ]);
        c.review();
        commitCsvImport.mockReturnValue(
            of({ rows: [{ row: 2, status: 'added', itemId: 'saved', title: 'One' }] }),
        );
        c.handleCommit();
        fixture.detectChanges();
        expect(navigate).not.toHaveBeenCalled();
        expect(c.stage()).toBe('result');
        expect(fixture.nativeElement.textContent).toContain('Continue review');
        // Even if One has since been deleted, continuing must never resubmit it.
        previewDrafts.mockReturnValue(of([edition]));
        c.recheck();
        expect(c.stage()).toBe('review');
        expect(previewDrafts.mock.calls[0][0]).toHaveLength(1);
        expect(c.rows()).toHaveLength(1);
        expect(c.rows()[0].status).toBe('needs_match');
        c.handleChoose({ row: 3, index: 0 });
        expect(
            c
                .rows()
                .filter((r) => r.selected)
                .map((r) => r.item?.title),
        ).toEqual(['Two']);
    });
    it('distinguishes an empty catalog from unavailable draft preview', () => {
        const { c } = setup();
        const sources = c.sources()!;
        const missing = throwError(() => new HttpErrorResponse({ status: 404 }));
        lookup.mockReturnValue(missing);
        sources.query.set('An unknown title');
        sources.search();
        expect(sources.message()).toContain('No books found');
        sources.query.set('9780261102217');
        sources.search();
        expect(c.rows()[0].source.problem).toContain('No edition found');
        lookup.mockReturnValue(of([candidate({ title: 'One' }).item]));
        previewDrafts.mockReturnValue(missing);
        sources.query.set('9780261102217');
        sources.search();
        expect(c.rows()[1].source.problem).toContain('manual entry or upload a CSV');
    });
    it('preserves order and provenance across two files, scans, paste and search', () => {
        const { c } = setup();
        previewCsvImport.mockReturnValue(of({ rows: [rowWithItem(2, 'ready', { title: 'One' })] }));
        c.addFiles(['a.csv', 'b.csv'].map((name) => new File(['csv'], name)));
        expect(c.rows()[1].source.reference).toContain('b.csv · line 2');
        expect(c.counts().duplicate).toBe(1);
        c.remove(2);
        const sources = c.sources()!;
        const suggestion = candidate({ title: 'One', isbn13: '9780261102217' });
        lookup.mockReturnValue(of([suggestion.item]));
        previewDrafts.mockReturnValue(of([suggestion]));
        sources.scan('9780261102217');
        sources.scan('9780261102217');
        sources.query.set('9780261102217\nbad');
        sources.search();
        sources.choose({ title: 'One' });
        expect(c.rows().map((r) => r.source.source)).toEqual([
            'csv',
            'scan',
            'paste',
            'paste',
            'search',
        ]);
        expect(c.counts()).toEqual({ ready: 1, selected: 1, duplicate: 3, needsMatch: 1 });
        c.remove(3);
        expect(c.rows()[0].selected).toBe(true);
        c.review();
        c.handleToggle({ row: 4, selected: false });
        c.back();
        c.review();
        expect(c.counts().selected).toBe(0);
        expect(commitCsvImport).not.toHaveBeenCalled();
    });
    it('rechecks an uncertain save without resubmitting it', () => {
        const { c } = setup();
        c.append([rowWithItem(2, 'ready', { title: 'One' }, { source: 'scan' })]);
        commitCsvImport.mockReturnValue(throwError(() => new Error('lost')));
        c.review();
        c.handleCommit();
        expect(c.stage()).toBe('unknown');
        previewDrafts.mockReturnValue(
            of([candidate({ title: 'One' }, { libraryMatches: [libraryMatch()] })]),
        );
        c.recheck();
        expect(c.counts().duplicate).toBe(1);
        expect(commitCsvImport).toHaveBeenCalledTimes(1);
    });

    it('requires confirmation for a conflicting ISBN and permits correction in place', () => {
        const { c } = setup();
        const sources = c.sources()!;
        sources.query.set('9780261102218');
        sources.search();
        expect(lookup).not.toHaveBeenCalled();
        const entry = c.rows()[0].source;
        const other = candidate({ title: 'Another edition', isbn13: '9780000000002' });
        lookup.mockReturnValue(of([other.item]));
        previewDrafts.mockReturnValue(of([other]));
        sources.retry(entry, '9780261102217');
        expect(c.rows()[0].source.row).toBe(entry.row);
        expect(c.rows()[0].source.candidates).toHaveLength(1);
        expect(c.counts().selected).toBe(0);
        c.review();
        c.handleChoose({ row: entry.row, index: 0 });
        expect(c.counts().selected).toBe(1);
    });
    it('cancels a pending batch before another lookup can start', () => {
        const { c } = setup();
        const sources = c.sources()!;
        const pending = new Subject();
        lookup.mockReturnValue(pending);
        sources.query.set('9780261102217\n9780261102217');
        sources.search();
        expect(c.working()).toBe(true);
        sources.stop();
        pending.next([]);
        pending.complete();
        expect(lookup).toHaveBeenCalledTimes(1);
        expect(c.rows()).toEqual([]);
        expect(c.working()).toBe(false);
    });
    it('rejects excess rows without dropping entries from an existing list', () => {
        const { c } = setup();
        const row = rowWithItem(2, 'ready', { title: 'First' });
        c.append([row]);
        c.append(Array(1000).fill(row));
        expect(c.rows()).toHaveLength(1);
        expect(c.error()).toContain('1,000');
    });
});
