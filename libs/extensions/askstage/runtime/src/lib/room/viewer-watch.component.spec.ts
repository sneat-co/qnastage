import { TestBed } from '@angular/core/testing';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/ext-meeting';
import { FakeMeetingMediaAdapter } from '@sneat/ext-meeting/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SneatRoomAdmissionSource } from './room-admission-source';
import { ViewerWatchComponent } from './viewer-watch.component';

function mount(signedIn: boolean) {
  const enter = vi.fn();
  TestBed.configureTestingModule({
    imports: [ViewerWatchComponent],
    providers: [
      { provide: SneatRoomAdmissionSource, useValue: { enter } },
      {
        provide: MEETING_MEDIA_ADAPTER_FACTORY,
        useValue: () => new FakeMeetingMediaAdapter(),
      },
    ],
  });
  const fixture = TestBed.createComponent(ViewerWatchComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('signedIn', signedIn);
  fixture.detectChanges();
  return { fixture, enter };
}
const text = (f: { nativeElement: HTMLElement }) =>
  f.nativeElement.textContent ?? '';

afterEach(() => TestBed.resetTestingModule());

describe('Watch for a show with no stream', () => {
  it('tells everyone the show is only for invited viewers and offers Watch to a signed-in person', () => {
    const { fixture, enter } = mount(true);
    expect(text(fixture)).toContain('This show is only for invited viewers');
    expect(
      fixture.nativeElement.querySelector('[data-test="watch"]'),
    ).toBeTruthy();
    // Mounting never asks for a pass.
    expect(enter).not.toHaveBeenCalled();
  });
  it('offers no Watch button when signed out', () => {
    const { fixture } = mount(false);
    expect(text(fixture)).toContain('This show is only for invited viewers');
    expect(
      fixture.nativeElement.querySelector('[data-test="watch"]'),
    ).toBeNull();
    expect(text(fixture)).toContain('Sign in');
  });
  it('opens the room view-only, with camera and microphone off', () => {
    const { fixture } = mount(true);
    fixture.nativeElement.querySelector('[data-test="watch"]').click();
    fixture.detectChanges();
    const room = fixture.nativeElement.querySelector(
      '[data-test="viewer-room"]',
    );
    expect(room).toBeTruthy();
    expect(text(fixture)).toContain('muted and with your camera off');
  });
});
