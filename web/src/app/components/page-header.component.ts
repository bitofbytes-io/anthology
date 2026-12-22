import { ChangeDetectionStrategy, Component, input } from '@angular/core';

@Component({
    selector: 'app-page-header',
    changeDetection: ChangeDetectionStrategy.OnPush,
    template: `<header>
        <h1 tabindex="-1">{{ title() }}</h1>
        <ng-content />
    </header>`,
    styles: `
        header {
            padding: clamp(26px, 3.6vw, 55px) 0 22px;
            overflow-wrap: anywhere;
        }
        h1 {
            margin: 0;
            font: 540 clamp(36px, 4.45vw, 64px)/1.08 var(--serif);
            letter-spacing: -0.05em;
        }
    `,
})
export class PageHeaderComponent {
    readonly title = input.required<string>();
}
