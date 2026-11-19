import { TestBed } from '@angular/core/testing';
import { SneatApiBaseUrl } from '@sneat/api';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  ASKSTAGE_PUBLIC_CLIP_PLAYBACK,
  ApprovedClipComponent,
} from './approved-clip.component';

const row = {
  id: 'q_123456789012345678',
  n: 1,
  sec: 21,
  src: 'viewer',
  ai: 'Alternate question',
  clip: 'A'.repeat(32),
  text: 'A question',
};
function mount(enabled: unknown = true) {
  TestBed.configureTestingModule({
    imports: [ApprovedClipComponent],
    providers: [
      { provide: SneatApiBaseUrl, useValue: 'https://api.fixture.invalid/v0/' },
      { provide: ASKSTAGE_PUBLIC_CLIP_PLAYBACK, useValue: enabled },
    ],
  });
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(
    () => undefined,
  );
  vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(
    () => undefined,
  );
  const f = TestBed.createComponent(ApprovedClipComponent);
  f.componentRef.setInput('code', 'k7f2xm');
  f.componentRef.setInput('row', row);
  f.detectChanges();
  return f;
}
afterEach(() => {
  TestBed.resetTestingModule();
  vi.restoreAllMocks();
});

describe('approved question playback', () => {
  it('uses native sound controls and releases both file URLs on replacement and removal', () => {
    const f = mount();
    const video = () =>
      f.nativeElement.querySelector('video') as HTMLVideoElement | null;
    const first = video();
    if (!first) throw new Error('Expected the approved clip player');
    expect(f.nativeElement.querySelector('details').open).toBe(false);
    expect(first.src).toBe(
      'https://api.fixture.invalid/v0/askstage/c/k7f2xm/' +
        row.id +
        '/' +
        row.clip +
        '.mp4',
    );
    expect(first.poster).toBe(first.src.replace(/mp4$/, 'jpg'));
    expect(
      first.controls && first.playsInline && !first.autoplay && !first.muted,
    ).toBe(true);
    f.componentRef.setInput('row', { ...row, clip: 'B'.repeat(32) });
    f.detectChanges();
    expect(first.hasAttribute('src') || first.hasAttribute('poster')).toBe(
      false,
    );
    expect(video()).not.toBe(first);
    f.componentRef.setInput('row', { ...row, text: undefined });
    f.detectChanges();
    expect(video()).toBeNull();
  });
  it('keeps a failed playback readable and retries only the displayed approved name', () => {
    const f = mount();
    f.nativeElement.querySelector('video').dispatchEvent(new Event('error'));
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('Video unavailable');
    expect(f.nativeElement.querySelector('video')).toBeNull();
    f.nativeElement.querySelector('ion-button').click();
    f.detectChanges();
    expect(f.nativeElement.querySelector('video').src).toContain(row.clip);
  });
  it('requires the public capability, an exact name, duration, and valid route identifiers', () => {
    const f = mount('true');
    expect(f.nativeElement.querySelector('video')).toBeNull();
    f.destroy();
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
    const g = mount();
    for (const changes of [
      { clip: 'https://private.invalid/clip/X' },
      { clip: undefined },
      { sec: 0 },
      { sec: 30.5 },
      { sec: 31 },
      { status: 'h' },
      { src: undefined },
      { src: 'ai', ai: 'unexpected' },
      { id: '../clip/draft' },
    ]) {
      g.componentRef.setInput('row', { ...row, ...changes });
      g.detectChanges();
      expect(g.nativeElement.querySelector('video')).toBeNull();
    }
    g.componentRef.setInput('row', row);
    g.componentRef.setInput('code', '../../private');
    g.detectChanges();
    expect(g.nativeElement.querySelector('video')).toBeNull();
  });
});
