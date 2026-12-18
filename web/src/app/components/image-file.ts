const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/gif', 'image/webp', 'image/svg+xml'];
const ALLOWED_IMAGE_EXTENSIONS = ['.jpg', '.jpeg', '.png', '.gif', '.webp', '.svg'];

export function validateImageFile(file: File, maxBytes: number, sizeError: string): string | null {
    const fileName = file.name.toLowerCase();
    const hasValidExtension = ALLOWED_IMAGE_EXTENSIONS.some((ext) => fileName.endsWith(ext));
    if (!hasValidExtension) {
        return 'Only image files (JPEG, PNG, GIF, WebP, SVG) are allowed.';
    }

    if (file.type && !ALLOWED_IMAGE_TYPES.includes(file.type)) {
        return 'Only image files (JPEG, PNG, GIF, WebP, SVG) are allowed.';
    }

    if (file.size > maxBytes) {
        return sizeError;
    }

    return null;
}
