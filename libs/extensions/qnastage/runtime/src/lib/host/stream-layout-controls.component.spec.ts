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
    fixture.detectChanges();
    const speaker = Array.from<HTMLElement>(
      fixture.nativeElement.querySelectorAll('ion-button'),
    ).find((button) => button.textContent?.includes('Speaker focus'));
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
    response.next({ verticalStopped: true });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'The portrait feed stopped.',
    );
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
