import { TestBed } from '@angular/core/testing';
import { FormBuilder, FormGroup } from '@angular/forms';

import { GameDetailsComponent } from './game-details.component';

describe(GameDetailsComponent.name, () => {
    let form: FormGroup;

    beforeEach(async () => {
        const fb = new FormBuilder();
        form = fb.group({
            platform: [''],
            ageGroup: [''],
            playerCount: [''],
            description: [''],
        });

        await TestBed.configureTestingModule({
            imports: [GameDetailsComponent],
        }).compileComponents();
    });

    function createComponent() {
        const fixture = TestBed.createComponent(GameDetailsComponent);
        fixture.componentInstance.form = form;
        fixture.detectChanges();
        return fixture;
    }

    it('binds to the form group provided', () => {
        const fixture = createComponent();
        const input: HTMLInputElement = fixture.nativeElement.querySelector(
            '[formControlName="platform"]',
        );
        input.value = 'Nintendo Switch';
        input.dispatchEvent(new Event('input'));

        expect(form.get('platform')?.value).toBe('Nintendo Switch');
    });
});
