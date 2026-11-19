import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  applicableLine,
  CaptionSource,
  effectiveLine,
  pendingLine,
  StreamBannerSource,
  validCaptionLine,
  type ShowCaption,
} from './caption-source';

const c: ShowCaption = { userID: 'u1', state: 'agreed', rev: 3 };

afterEach(() => TestBed.resetTestingModule());

describe('caption rules', () => {
  it('accepts one line of 1..48 characters', () => {
    expect(validCaptionLine(' Alex T - Founder of AskStage.tv ')).toBe(true);
    expect(validCaptionLine('  ')).toBe(false);
    expect(validCaptionLine('a'.repeat(49))).toBe(false);
    expect(validCaptionLine('é'.repeat(48))).toBe(true);
    expect(validCaptionLine('two\nlines')).toBe(false);
    expect(validCaptionLine('del\u007f')).toBe(false);
  });
  it('names the line the other side may accept', () => {
    expect(
      pendingLine({ ...c, state: 'awaiting-user', moderatorLine: 'M' }, 'self'),
    ).toBe('M');
    expect(
      pendingLine(
        { ...c, state: 'awaiting-user', moderatorLine: 'M' },
        'moderator',
      ),
    ).toBeUndefined();
    expect(
      pendingLine(
        { ...c, state: 'awaiting-moderator', userLine: 'U' },
        'moderator',
      ),
    ).toBe('U');
    expect(
      pendingLine({ ...c, state: 'awaiting-moderator', userLine: 'U' }, 'self'),
    ).toBeUndefined();
    const rejected: ShowCaption = {
      ...c,
      state: 'rejected-by-user',
      userLine: 'U',
      moderatorLine: 'M',
    };
    expect(pendingLine(rejected, 'self')).toBe('M');
    expect(pendingLine(rejected, 'moderator')).toBe('U');
  });
  it('the effective line: the moderator line once set, else agreed, else own', () => {
    expect(effectiveLine({ ...c, effective: 'E', agreed: 'A' })).toBe('E');
    expect(effectiveLine({ ...c, agreed: 'A', userLine: 'U' })).toBe('A');
    expect(effectiveLine({ ...c, userLine: 'U' })).toBe('U');
    expect(effectiveLine(c)).toBe('');
  });
  it('applies only an agreed line', () => {
    expect(applicableLine({ ...c, agreed: 'A' })).toBe('A');
    expect(applicableLine(c)).toBeUndefined();
    expect(
      applicableLine({ ...c, state: 'rejected-by-user', agreed: 'A' }),
    ).toBeUndefined();
  });
});

describe('caption transport', () => {
  function mount() {
    const api = {
      get: vi.fn().mockReturnValue(of({ caption: c, captions: [c] })),
      post: vi.fn().mockReturnValue(of({ caption: c })),
    };
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: api }],
    });
    return {
      api,
      source: TestBed.inject(CaptionSource),
      banners: TestBed.inject(StreamBannerSource),
      signal: new AbortController().signal,
    };
  }
  it('reads one caption and the list', async () => {
    const h = mount();
    await expect(h.source.get('code1', h.signal)).resolves.toEqual(c);
    expect(h.api.get.mock.calls[0][1].get('userID')).toBeNull();
    await h.source.get('code1', h.signal, 'u2');
    expect(h.api.get.mock.calls[1][1].get('userID')).toBe('u2');
    await expect(h.source.list('code1', h.signal)).resolves.toEqual([c]);
    h.api.get.mockReturnValue(of({}));
    await expect(h.source.list('code1', h.signal)).resolves.toEqual([]);
  });
  it('posts changes with the revision', async () => {
    const h = mount();
    await h.source.set('k', ' Line ', 3, h.signal);
    await h.source.set('k', 'Line', 3, h.signal, 'u2');
    await h.source.accept('k', 4, h.signal);
    await h.source.reject('k', 4, h.signal, 'u2');
    await h.source.requestRejoin('k', 5, 'u2', h.signal);
    expect(h.api.post.mock.calls).toEqual([
      ['askstage/set_caption', { code: 'k', line: 'Line', rev: 3 }],
      [
        'askstage/set_caption',
        { code: 'k', line: 'Line', rev: 3, userID: 'u2' },
      ],
      ['askstage/accept_caption', { code: 'k', rev: 4 }],
      ['askstage/reject_caption', { code: 'k', rev: 4, userID: 'u2' }],
      ['askstage/request_caption_rejoin', { code: 'k', rev: 5, userID: 'u2' }],
    ]);
  });
  it('shows and hides the lower third', async () => {
    const h = mount();
    await h.banners.set('k', 'u2', h.signal);
    await h.banners.set('k', undefined, h.signal);
    expect(h.api.post.mock.calls).toEqual([
      [
        'askstage/set_stream_banner',
        { code: 'k', userID: 'u2', visible: true },
      ],
      ['askstage/set_stream_banner', { code: 'k', visible: false }],
    ]);
  });
});
