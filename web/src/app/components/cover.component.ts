import { ChangeDetectionStrategy, Component, input, signal } from '@angular/core';
@Component({
    selector: 'app-cover',
    changeDetection: ChangeDetectionStrategy.OnPush,
    template: `@if (src() && failed() !== src()) {
            <img [src]="src()" alt="" loading="lazy" (error)="failed.set(src())" />
        } @else {
            <span>{{ title() }}</span>
        }`,
    styles: `
        :host {
            display: grid;
            place-items: center;
            aspect-ratio: 2/3;
            overflow: hidden;
            position: relative;
            border-radius: 3px;
            background: linear-gradient(95deg, #49261b, #92513c 8%, #683220);
            color: #fff7df;
            box-shadow:
                0 4px 9px #26140725,
                0 1px 2px #0002;
        }
        img {
            width: 100%;
            height: 100%;
            object-fit: cover;
            position: absolute;
        }
        span {
            padding: 8%;
            text-align: center;
            font: 550 1.15em var(--serif);
            overflow-wrap: anywhere;
            max-height: 85%;
            overflow: hidden;
        }
    `,
})
export class CoverComponent {
    readonly src = input<string | null>();
    readonly title = input.required<string>();
    readonly failed = signal<string | null | undefined>(undefined);
}
