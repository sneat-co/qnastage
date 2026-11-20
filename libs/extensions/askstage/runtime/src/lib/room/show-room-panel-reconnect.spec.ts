import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ShowRoomPanelComponent } from './show-room-panel.component';

type PanelApi = { onExited(cause: string): void };

function mount(viewOnly: boolean) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      {
        provide: MEETING_MEDIA_ADAPTER_FACTORY,
        useValue: () => new FakeMeetingMediaAdapter(),
      },
    ],
  });
  const fixture = TestBed.createComponent(ShowRoomPanelComponent);
  fixture.componentRef.setInput('requestEntry', vi.fn());
  fixture.componentRef.setInput('showCode', 'bcdf23');
  fixture.componentRef.setInput('viewOnly', viewOnly);
  fixture.detectChanges();
  const exit = (cause: string) => {
    (fixture.componentInstance as unknown as PanelApi).onExited(cause);
    fixture.detectChanges();
  };
  const banner = () =>
    fixture.nativeElement.querySelector('[data-test="room-reconnecting"]');
  return { fixture, exit, banner };
}

afterEach(() => TestBed.resetTestingModule());

describe('viewer room after an eject', () => {
  it('says Reconnecting… when the provider ejects a viewer', () => {
    const { exit, banner } = mount(true);
    expect(banner()).toBeNull();
    exit('ended-for-you');
    expect(banner()?.textContent).toContain('Reconnecting…');
    expect(banner()?.getAttribute('role')).toBe('status');
  });

  it('mounts a fresh room for the reconnect', () => {
    const { fixture, exit } = mount(true);
    const before = fixture.nativeElement.querySelector('sneat-meeting-room');
    exit('ended-for-you');
    expect(fixture.nativeElement.querySelector('sneat-meeting-room')).not.toBe(
      before,
    );
  });

  it('does not reconnect on Exit, an ended show or a removal', () => {
    const { exit, banner } = mount(true);
    for (const cause of ['user', 'ended', 'removed', 'displaced', 'failed'])
      exit(cause);
    expect(banner()).toBeNull();
  });

  it('never reconnects a non-viewer room by itself', () => {
    const { exit, banner } = mount(false);
    exit('ended-for-you');
    expect(banner()).toBeNull();
  });
});
