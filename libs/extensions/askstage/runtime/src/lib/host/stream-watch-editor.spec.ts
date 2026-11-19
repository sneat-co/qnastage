import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { SneatApiService } from '@sneat/api';
import { of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { StreamWatch } from '../board/board-answers';
import {
  StreamWatchEditorComponent,
  StreamWatchSource,
  watchFrom,
} from './stream-watch-editor.component';

afterEach(() => TestBed.resetTestingModule());

describe('watchFrom', () => {
  it('puts YouTube first and keeps a stored interval and offset', () => {
    const prev: StreamWatch[] = [
      {
        platform: 'youtube',
        videoID: 'dQw4w9WgXcQ',
        interval: 1,
        offsetSec: 4,
        source: 'host',
      },
    ];
    expect(watchFrom('dQw4w9WgXcQ', 'thecreator', prev)).toEqual([
      {
        platform: 'youtube',
        videoID: 'dQw4w9WgXcQ',
        interval: 1,
        offsetSec: 4,
      },
      { platform: 'twitch', channel: 'thecreator' },
    ]);
    expect(watchFrom('aaaaaaaaaaa', undefined, prev)).toEqual([
      { platform: 'youtube', videoID: 'aaaaaaaaaaa' },
    ]);
    expect(watchFrom(undefined, undefined, undefined)).toEqual([]);
  });
});

describe('StreamWatchEditorComponent', () => {
  function mount(
    post: (...a: unknown[]) => unknown,
    current?: readonly StreamWatch[],
  ) {
    TestBed.configureTestingModule({
      imports: [StreamWatchEditorComponent],
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const fixture = TestBed.createComponent(StreamWatchEditorComponent);
    fixture.componentRef.setInput('code', 'bcdf23');
    fixture.componentRef.setInput('current', current);
    fixture.detectChanges();
    const cmp = fixture.componentInstance as unknown as {
      $youtube: { set(v: string): void; (): string };
      $twitch: { set(v: string): void; (): string };
      $canSave(): boolean;
      $youtubeBad(): boolean;
      $twitchBad(): boolean;
      $said(): string;
      save(): Promise<void>;
      value(ev: Event): string;
    };
    return { fixture, cmp };
  }

  it('fills the fields from the stored list once, then saves the host paste through the endpoint', async () => {
    const stored: StreamWatch[] = [
      { platform: 'youtube', videoID: 'dQw4w9WgXcQ', source: 'host' },
      { platform: 'twitch', channel: 'thecreator', source: 'host' },
    ];
    const post = vi.fn(() => of({ watch: stored }));
    const { fixture, cmp } = mount(post, [stored[0]]);
    expect(cmp.$youtube()).toBe('https://www.youtube.com/watch?v=dQw4w9WgXcQ');
    expect(cmp.$canSave()).toBe(false); // nothing changed
    cmp.$twitch.set('@TheCreator');
    fixture.componentRef.setInput('current', []); // a later read does not overwrite typing
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('@TheCreator');
    expect(cmp.$canSave()).toBe(true);
    await cmp.save();
    expect(post).toHaveBeenCalledWith('askstage/set_stream_watch', {
      code: 'bcdf23',
      requestID: expect.stringMatching(/^[a-z0-9]{16}$/),
      watch: [
        { platform: 'youtube', videoID: 'dQw4w9WgXcQ' },
        { platform: 'twitch', channel: 'thecreator' },
      ],
    });
    expect(cmp.$twitch()).toBe('thecreator');
    expect(cmp.$said()).toContain('Saved');
    expect(cmp.$canSave()).toBe(false);
    await cmp.save(); // nothing to save
    expect(post).toHaveBeenCalledTimes(1);
  });

  it('refuses a bad paste and says why a save failed', async () => {
    const post = vi.fn(() =>
      throwError(() => new HttpErrorResponse({ status: 400, error: {} })),
    );
    const { cmp } = mount(post, []);
    cmp.$youtube.set('https://www.youtube.com/@TheCreator');
    expect(cmp.$youtubeBad()).toBe(true);
    expect(cmp.$canSave()).toBe(false);
    cmp.$youtube.set('youtu.be/dQw4w9WgXcQ');
    cmp.$twitch.set('ab');
    expect(cmp.$twitchBad()).toBe(true);
    cmp.$twitch.set('');
    await cmp.save();
    expect(cmp.$said()).not.toBe('');
    expect(cmp.$said()).not.toContain('Saved');
  });

  it('says Removed when the host clears both links', async () => {
    const post = vi.fn(() => of({ watch: [] }));
    const { cmp } = mount(post, [
      { platform: 'twitch', channel: 'thecreator', source: 'host' },
    ]);
    cmp.$twitch.set('');
    await cmp.save();
    expect((post.mock.calls[0] as unknown[])[1]).toMatchObject({ watch: [] });
    expect(cmp.$said()).toBe('Removed.');
    expect(
      cmp.value(new CustomEvent('ionInput', { detail: { value: 'x' } })),
    ).toBe('x');
  });

  it('StreamWatchSource answers the stored list', async () => {
    const post = vi.fn(() =>
      of({ watch: [{ platform: 'twitch', channel: 'abcd' }] }),
    );
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    expect(await TestBed.inject(StreamWatchSource).set('bcdf23', [])).toEqual([
      { platform: 'twitch', channel: 'abcd' },
    ]);
  });
});
