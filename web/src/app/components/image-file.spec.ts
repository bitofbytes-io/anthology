import { ImageFileReader } from './image-file';

it('ignores stale successes and errors after an image is replaced or cleared', () => {
    const reads: DelayedReader[] = [];
    class DelayedReader {
        onload?: () => void;
        onerror?: () => void;
        result = '';
        abort = vi.fn();
        readAsDataURL(file: File) {
            this.result = file.name;
            reads.push(this);
        }
    }
    vi.stubGlobal('FileReader', DelayedReader);
    try {
        const load = vi.fn();
        const fail = vi.fn();
        const reader = new ImageFileReader();
        const pick = (name: string) => reader.read(new File([name], name), load, fail);
        pick('first.jpg');
        pick('second.jpg');
        reads[1].onload!();
        reads[0].onerror!();
        pick('third.jpg');
        reader.cancel();
        reads[2].onload!();
        expect(load).toHaveBeenCalledExactlyOnceWith('second.jpg');
        expect(fail).not.toHaveBeenCalled();
    } finally {
        vi.unstubAllGlobals();
    }
});
