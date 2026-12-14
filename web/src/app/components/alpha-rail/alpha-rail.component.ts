import { ChangeDetectionStrategy, Component, EventEmitter, Input, Output } from '@angular/core';

@Component({
    selector: 'app-alpha-rail',
    standalone: true,
    imports: [],
    templateUrl: './alpha-rail.component.html',
    styleUrl: './alpha-rail.component.scss',
    changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AlphaRailComponent {
    @Input({ required: true }) letters!: { letter: string; count: number }[];
    @Input() activeLetter: string | null = null;
    @Output() readonly letterSelected = new EventEmitter<string>();

    handleKeydown(event: KeyboardEvent, index: number): void {
        const last = this.letters.length - 1;
        let target: number;
        switch (event.key) {
            case 'ArrowDown':
                target = index === last ? 0 : index + 1;
                break;
            case 'ArrowUp':
                target = index === 0 ? last : index - 1;
                break;
            case 'Home':
                target = 0;
                break;
            case 'End':
                target = last;
                break;
            default:
                return;
        }

        event.preventDefault();
        const button = event.currentTarget as HTMLButtonElement;
        button.parentElement?.querySelectorAll('button')[target]?.focus();
    }
}
