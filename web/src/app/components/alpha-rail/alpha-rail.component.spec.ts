import { TestBed } from '@angular/core/testing';
import { AlphaRailComponent } from './alpha-rail.component';

describe(AlphaRailComponent.name, () => {
    it('marks the active letter, wraps keyboard focus and selects the clicked letter', () => {
        const fixture = TestBed.createComponent(AlphaRailComponent);
        fixture.componentRef.setInput(
            'letters',
            ['A', 'C', '#'].map((letter) => ({ letter, count: 1 })),
        );
        fixture.componentRef.setInput('activeLetter', 'C');
        const selected = vi.fn();
        fixture.componentInstance.letterSelected.subscribe(selected);
        fixture.detectChanges();

        const [first, middle, last] = (fixture.nativeElement as HTMLElement).querySelectorAll(
            'button',
        );
        expect(middle.getAttribute('aria-pressed')).toBe('true');
        expect(first.getAttribute('aria-pressed')).toBe('false');
        middle.focus();
        for (const [key, target] of [
            ['Home', first],
            ['ArrowUp', last],
            ['ArrowDown', first],
            ['End', last],
        ] as const) {
            document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key }));
            expect(document.activeElement).toBe(target);
        }
        last.click();
        expect(selected).toHaveBeenCalledWith('#');
    });
});
