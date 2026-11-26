import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { StreamLayoutControlsComponent } from './stream-layout-controls.component';

afterEach(() => TestBed.resetTestingModule());

describe('broadcast layout controls', () => {
  it('waits for the server and reports a stopped portrait feed', async () => {
    const response = new Subject<{ verticalStopped?: boolean }>();
    const post = vi.fn(() => response);
    TestBed.configureTestingModule({
      imports: [StreamLayoutControlsComponent],
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const fixture = TestBed.createComponent(StreamLayoutControlsComponent);
    fixture.componentRef.setInput('code', 'rc8zf4');
    fixture.componentRef.setInput('connected', true);
    fixture.componentRef.setInput('currentLayout', 'automatic');
    const settled = vi.fn();
    fixture.componentInstance.settled.subscribe(settled);
    fixture.detectChanges();
    const speaker = Array.from<HTMLElement>(
      fixture.nativeElement.querySelectorAll('ion-button'),
    ).find((button) => button.textContent?.includes('Speaker focus'));
    expect(speaker?.getAttribute('aria-pressed')).toBe('false');
    speaker?.click();
    fixture.detectChanges();
    expect(post).toHaveBeenCalledOnce();
    expect(post).toHaveBeenCalledWith('qnastage/set_stream_layout', {
      code: 'rc8zf4',
      preset: 'speaker-focus',
    });
    expect(fixture.nativeElement.textContent).toContain(
      'Changing broadcast layout',
    );
    expect(speaker?.getAttribute('aria-pressed')).toBe('false');
    expect(settled).not.toHaveBeenCalled();
    response.next({ verticalStopped: true });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'The portrait feed stopped.',
    );
    expect(settled).toHaveBeenCalledOnce();
    fixture.componentRef.setInput('currentLayout', 'speaker-focus');
    fixture.detectChanges();
    expect(speaker?.getAttribute('aria-pressed')).toBe('true');
  });

  it('offers Question focus only when the broadcast supports it', async () => {
    const post = vi.fn(() => of({}));
    TestBed.configureTestingModule({
      imports: [StreamLayoutControlsComponent],
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const fixture = TestBed.createComponent(StreamLayoutControlsComponent);
    fixture.componentRef.setInput('code', 'rc8zf4');
    fixture.componentRef.setInput('connected', true);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Question focus');

    fixture.componentRef.setInput('questionFocusAvailable', true);
    fixture.detectChanges();
    const questionFocus = Array.from<HTMLElement>(
      fixture.nativeElement.querySelectorAll('ion-button'),
    ).find((button) => button.textContent?.includes('Question focus'));
    questionFocus?.click();
    await fixture.whenStable();
    expect(post).toHaveBeenCalledExactlyOnceWith('qnastage/set_stream_layout', {
      code: 'rc8zf4',
      preset: 'question-focus',
    });
  });

  it('disables the controls while the show desk reconnects', () => {
    const post = vi.fn(() => of({}));
    TestBed.configureTestingModule({
      imports: [StreamLayoutControlsComponent],
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const fixture = TestBed.createComponent(StreamLayoutControlsComponent);
    fixture.componentRef.setInput('code', 'rc8zf4');
    fixture.componentRef.setInput('connected', false);
    fixture.detectChanges();
    const buttons = Array.from<HTMLButtonElement>(
      fixture.nativeElement.querySelectorAll('ion-button'),
    );
    expect(buttons.length).toBe(3);
    for (const button of buttons) {
      expect(button.disabled).toBe(true);
      button.click();
    }
    expect(post).not.toHaveBeenCalled();
  });
});
