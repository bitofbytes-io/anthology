const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/gif', 'image/webp', 'image/svg+xml'];
const ALLOWED_IMAGE_EXTENSIONS = ['.jpg', '.jpeg', '.png', '.gif', '.webp', '.svg'];

export function validateImageFile(file: File, maxBytes: number, sizeError: string): string | null {
    const fileName = file.name.toLowerCase();
    const hasValidExtension = ALLOWED_IMAGE_EXTENSIONS.some((ext) => fileName.endsWith(ext));
    if (!hasValidExtension || (file.type && !ALLOWED_IMAGE_TYPES.includes(file.type))) {
        return 'Only image files (JPEG, PNG, GIF, WebP, SVG) are allowed.';
    }

    if (file.size > maxBytes) {
        return sizeError;
    }

    return null;
}

/** Keep a single active selection, including when a file is replaced or cleared. */
export class ImageFileReader {
    private current?: FileReader;

    cancel(): void {
        this.current?.abort();
        this.current = undefined;
    }

    read(file: File, onLoad: (dataUrl: string) => void, onError: () => void): void {
        this.cancel();
        const reader = new FileReader();
        this.current = reader;
        reader.onload = () => {
            if (reader !== this.current) return;
            this.current = undefined;
            onLoad(reader.result as string);
        };
        reader.onerror = () => {
            if (reader !== this.current) return;
            this.current = undefined;
            onError();
        };
        reader.readAsDataURL(file);
    }
}
