import { TestBed } from '@angular/core/testing';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import { FakeMeetingMediaAdapter } from '@sneat/extension-meetingus-ui/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SneatRoomAdmissionSource } from './room-admission-source';
import { ViewerRoleSource } from './viewer-role-source';
import { ViewerWatchComponent } from './viewer-watch.component';

async function mount(opts: {
  signedIn: boolean;
  viewer?: boolean;
  streamMode?: 'rtmp' | 'none';
  onAir?: boolean;
}) {
  const enter = vi.fn();
  const isViewer = vi.fn().mockResolvedValue(opts.viewer === true);
  TestBed.configureTestingModule({
    imports: [ViewerWatchComponent],
    providers: [
      { provide: SneatRoomAdmissionSource, useValue: { enter } },
      { provide: ViewerRoleSource, useValue: { isViewer } },
      {
        provide: MEETING_MEDIA_ADAPTER_FACTORY,
        useValue: () => new FakeMeetingMediaAdapter(),
      },
    ],
  });
  const fixture = TestBed.createComponent(ViewerWatchComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('signedIn', opts.signedIn);
  fixture.componentRef.setInput('streamMode', opts.streamMode);
  fixture.componentRef.setInput('onAir', opts.onAir);
  fixture.detectChanges();
  TestBed.tick();
  await Promise.resolve();
  await Promise.resolve();
  fixture.detectChanges();
  return { fixture, enter, isViewer };
}
const text = (f: { nativeElement: HTMLElement }) =>
  f.nativeElement.textContent ?? '';
const watch = (f: { nativeElement: HTMLElement }) =>
  f.nativeElement.querySelector('[data-test="watch"]') as HTMLElement | null;

afterEach(() => TestBed.resetTestingModule());

describe('Watch on a live show', () => {
  it('offers Watch to a viewer of a show with no stream, without the private text', async () => {
    const { fixture, enter, isViewer } = await mount({
      signedIn: true,
      viewer: true,
      streamMode: 'none',
    });
    expect(isViewer).toHaveBeenCalledWith('rc8zf4');
    expect(watch(fixture)).toBeTruthy();
    expect(text(fixture)).not.toContain('This show is private');
    expect(enter).not.toHaveBeenCalled();
  });
  it('offers Watch to a viewer of a streamed show too', async () => {
    const { fixture } = await mount({
      signedIn: true,
      viewer: true,
      streamMode: 'rtmp',
    });
    expect(watch(fixture)).toBeTruthy();
  });
  it('says "This show is private" with no Watch for a non-viewer on a none show', async () => {
    const { fixture } = await mount({
      signedIn: true,
      viewer: false,
      streamMode: 'none',
    });
    expect(text(fixture)).toContain('This show is private');
    expect(watch(fixture)).toBeNull();
  });
  it('shows nothing for a non-viewer on a streamed show', async () => {
    const { fixture } = await mount({
      signedIn: true,
      viewer: false,
      streamMode: 'rtmp',
    });
    expect(fixture.nativeElement.querySelector('ion-card')).toBeNull();
  });
  it('asks signed-out people to sign in and does not read the role', async () => {
    const { fixture, isViewer } = await mount({
      signedIn: false,
      streamMode: 'none',
    });
    expect(isViewer).not.toHaveBeenCalled();
    expect(text(fixture)).toContain('This show is private');
    expect(text(fixture)).toContain('Sign in');
    expect(watch(fixture)).toBeNull();
  });
  it('opens the room view-only', async () => {
    const { fixture } = await mount({
      signedIn: true,
      viewer: true,
      streamMode: 'none',
    });
    watch(fixture)?.click();
    fixture.detectChanges();
    expect(
      fixture.nativeElement.querySelector('[data-test="viewer-room"]'),
    ).toBeTruthy();
  });
  it('shows a Starting soon placeholder while nobody is on air', async () => {
    const { fixture } = await mount({
      signedIn: true,
      viewer: true,
      streamMode: 'rtmp',
      onAir: false,
    });
    expect(
      fixture.nativeElement.querySelector('[data-test="starting-soon"]'),
    ).toBeTruthy();
    expect(text(fixture)).toContain('Starting soon');
  });
  it('shows no placeholder when someone is on air or it is not known', async () => {
    for (const onAir of [true, undefined]) {
      const { fixture } = await mount({
        signedIn: true,
        viewer: true,
        streamMode: 'rtmp',
        onAir,
      });
      expect(
        fixture.nativeElement.querySelector('[data-test="starting-soon"]'),
      ).toBeNull();
      TestBed.resetTestingModule();
    }
  });
});
