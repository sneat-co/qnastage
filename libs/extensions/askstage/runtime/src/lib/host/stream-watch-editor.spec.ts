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

  it('keeps a second stored link per platform, which the form does not show', () => {
    const prev: StreamWatch[] = [
      { platform: 'youtube', videoID: 'dQw4w9WgXcQ', source: 'host' },
      { platform: 'twitch', channel: 'first', source: 'host' },
      {
        platform: 'youtube',
        videoID: 'aaaaaaaaaaa',
        interval: 1,
        source: 'host',
      },
      { platform: 'twitch', channel: 'second', source: 'host' },
    ];
    expect(watchFrom('M7lc1UVf-VE', 'first', prev)).toEqual([
      { platform: 'youtube', videoID: 'M7lc1UVf-VE' },
      { platform: 'twitch', channel: 'first' },
      { platform: 'youtube', videoID: 'aaaaaaaaaaa', interval: 1 },
      { platform: 'twitch', channel: 'second' },
    ]);
    // Typing the second link into the field does not list it twice, and it
    // keeps its stored interval.
    expect(watchFrom('aaaaaaaaaaa', 'second', prev)).toEqual([
      { platform: 'youtube', videoID: 'aaaaaaaaaaa', interval: 1 },
      { platform: 'twitch', channel: 'second' },
    ]);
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
    cmp.$twitch.set(
      cmp.value(
        new CustomEvent('ionInput', { detail: { value: '@TheCreator' } }),
      ),
    );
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

  it('a read from before the save never reverts it; a co-host change refills the form', async () => {
    const old: StreamWatch = {
      platform: 'twitch',
      channel: 'oldname',
      source: 'host',
    };
    const saved: StreamWatch = { ...old, channel: 'newname' };
    const post = vi.fn(() => of({ watch: [saved] }));
    const { fixture, cmp } = mount(post, [old]);
    cmp.$twitch.set(
      cmp.value(new CustomEvent('ionInput', { detail: { value: 'newname' } })),
    );
    await cmp.save();
    expect(cmp.$twitch()).toBe('newname');
    fixture.componentRef.setInput('current', [{ ...old }]); // in flight before the save
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('newname');
    fixture.componentRef.setInput('current', [{ ...old, channel: 'cohost' }]);
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('cohost');
  });

  it('follows a co-host who puts the pre-save list back', async () => {
    const old: StreamWatch = {
      platform: 'twitch',
      channel: 'oldname',
      source: 'host',
    };
    const post = vi.fn(() => of({ watch: [{ ...old, channel: 'newname' }] }));
    const { fixture, cmp } = mount(post, [old]);
    cmp.$twitch.set(
      cmp.value(new CustomEvent('ionInput', { detail: { value: 'newname' } })),
    );
    await cmp.save();
    fixture.componentRef.setInput('current', [{ ...old }]); // may predate the save
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('newname');
    fixture.componentRef.setInput('current', [{ ...old }]); // still: a real revert
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('oldname');
  });

  it('follows a co-host who clears the links, though every empty read is the same []', async () => {
    const empty: StreamWatch[] = [];
    const yt: StreamWatch = {
      platform: 'youtube',
      videoID: 'dQw4w9WgXcQ',
      source: 'host',
    };
    const post = vi.fn(() => of({ watch: [yt] }));
    const { fixture, cmp } = mount(post, empty);
    cmp.$youtube.set(
      cmp.value(
        new CustomEvent('ionInput', {
          detail: { value: 'https://youtu.be/dQw4w9WgXcQ' },
        }),
      ),
    );
    await cmp.save();
    for (const poll of [1, 2]) {
      fixture.componentRef.setInput('read', { poll });
      fixture.detectChanges();
    }
    expect(cmp.$youtube()).toBe('');
  });

  it('never overwrites what the host typed before the first read arrives', () => {
    const post = vi.fn(() => of({ watch: [] }));
    const { fixture, cmp } = mount(post, undefined);
    cmp.$twitch.set(
      cmp.value(new CustomEvent('ionInput', { detail: { value: 'typed' } })),
    );
    fixture.componentRef.setInput('current', [
      { platform: 'twitch', channel: 'stored', source: 'host' },
    ]);
    fixture.detectChanges();
    expect(cmp.$twitch()).toBe('typed');
    expect(cmp.$canSave()).toBe(true);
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
