import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RoomCallHub } from '../captions/room-call';
import { ShowRoomPanelComponent } from './show-room-panel.component';

afterEach(() => TestBed.resetTestingModule());

describe('the room while camera and microphone are held off (L68)', () => {
  it('says why the toggles do nothing, and stops saying it once released', () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        {
          provide: MEETING_MEDIA_ADAPTER_FACTORY,
          useValue: () => new FakeMeetingMediaAdapter(),
        },
      ],
    });
    const hub = TestBed.inject(RoomCallHub);
    const fixture = TestBed.createComponent(ShowRoomPanelComponent);
    fixture.componentRef.setInput('requestEntry', vi.fn());
    fixture.componentRef.setInput('showCode', 'bcdf23');
    fixture.detectChanges();
    const note = () =>
      fixture.nativeElement.querySelector('[data-test="media-held"]');
    expect(note()).toBeNull();
    hub.holdMediaOff('k7f2xm', 'withdrawal');
    fixture.detectChanges();
    expect(note()?.textContent).toContain(
      'stay off until your broadcast withdrawal is confirmed',
    );
    expect(note()?.getAttribute('role')).toBe('status');
    hub.releaseMedia('k7f2xm', 'withdrawal');
    fixture.detectChanges();
    expect(note()).toBeNull();
  });

  it("ends another show's holds when it mounts, and keeps its own (minor 5)", () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        {
          provide: MEETING_MEDIA_ADAPTER_FACTORY,
          useValue: () => new FakeMeetingMediaAdapter(),
        },
      ],
    });
    const hub = TestBed.inject(RoomCallHub);
    hub.holdMediaOff('k7f2xm', 'withdrawal'); // held on show k7f2xm
    const mount = (code: string) => {
      const fixture = TestBed.createComponent(ShowRoomPanelComponent);
      fixture.componentRef.setInput('requestEntry', vi.fn());
      fixture.componentRef.setInput('showCode', code);
      fixture.detectChanges();
      return fixture;
    };
    const same = mount('k7f2xm');
    expect(hub.mediaHeld()).toBe(true); // its own show: still held
    same.destroy();
    const other = mount('bcdf23');
    expect(hub.mediaHeld()).toBe(false); // another show's room: no leak
    expect(
      other.nativeElement.querySelector('[data-test="media-held"]'),
    ).toBeNull();
  });
});
