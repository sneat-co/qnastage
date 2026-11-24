import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  Router,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { StreamWatch } from '../board/board-answers';
import {
  lagText,
  pickStream,
  playableStreams,
  twitchChannelFrom,
  twitchParents,
  youtubeEmbedFailed,
  youtubeVideoIDFrom,
} from './stream-player';
import {
  STREAM_PREFERENCE_KEY,
  StreamPlayerComponent,
} from './stream-player.component';

const yt: StreamWatch = {
  platform: 'youtube',
  videoID: 'dQw4w9WgXcQ',
  source: 'host',
};
const tw: StreamWatch = {
  platform: 'twitch',
  channel: 'thecreator',
  source: 'host',
};

describe('playableStreams', () => {
  it('builds embeds and watch links in the host order, from valid IDs only', () => {
    const streams = playableStreams(
      [
        tw,
        yt,
        { platform: 'youtube', videoID: 'bad' },
        { platform: 'twitch', channel: 'BAD NAME' },
        { platform: 'youtube', videoID: 'aaaaaaaaaaa' },
      ],
      'localhost',
    );
    expect(streams.map((s) => s.id)).toEqual([
      'twitch',
      'youtube',
      'youtube-3',
    ]);
    expect(streams[0].embedURL).toBe(
      'https://player.twitch.tv/?channel=thecreator&parent=qnastage.tv&parent=localhost&autoplay=true&muted=true',
    );
    expect(streams[0].watchURL).toBe('https://www.twitch.tv/thecreator');
    expect(streams[1].embedURL).toBe(
      'https://www.youtube.com/embed/dQw4w9WgXcQ?autoplay=1&mute=1&playsinline=1&rel=0&enablejsapi=1',
    );
    expect(streams[1].watchURL).toBe(
      'https://www.youtube.com/watch?v=dQw4w9WgXcQ',
    );
    expect(streams[2].title).toBe('YouTube 3');
    expect(playableStreams(undefined, undefined)).toEqual([]);
  });

  it('names qnastage.tv as the Twitch parent once (S6)', () => {
    expect(twitchParents('qnastage.tv')).toEqual(['qnastage.tv']);
    expect(twitchParents(undefined)).toEqual(['qnastage.tv']);
    expect(twitchParents('staging.qnastage.workers.dev')).toEqual([
      'qnastage.tv',
      'staging.qnastage.workers.dev',
    ]);
  });
});

describe('pickStream (P-7 precedence)', () => {
  const streams = playableStreams([yt, tw], 'qnastage.tv');
  it('takes the address, then the remembered choice, then the host default', () => {
    expect(pickStream(streams, 'twitch', 'youtube')).toMatchObject({
      stream: { id: 'twitch' },
      source: 'address',
    });
    expect(pickStream(streams, 'vimeo', 'twitch')).toMatchObject({
      stream: { id: 'twitch' },
      source: 'remembered',
    });
    expect(pickStream(streams, null, 'gone')).toMatchObject({
      stream: { id: 'youtube' },
      source: 'host',
    });
    expect(pickStream([], 'youtube', 'youtube')).toBeUndefined();
  });

  it('keeps the stream on screen when the host adds a link before it; only the address moves it', () => {
    expect(pickStream(streams, null, null, 'twitch')).toMatchObject({
      stream: { id: 'twitch' },
      source: 'playing',
    });
    expect(pickStream(streams, 'youtube', null, 'twitch')).toMatchObject({
      stream: { id: 'youtube' },
      source: 'address',
    });
    expect(pickStream(streams, null, null, 'gone')).toMatchObject({
      stream: { id: 'youtube' },
      source: 'host',
    });
  });

  it('says how far the video lags', () => {
    expect(lagText(streams[0])).toBe(
      'Video lags ~15 s behind the show. Questions and votes here are live.',
    );
    expect(lagText(streams[1])).toContain('~4 s');
  });
});

describe('the host paste', () => {
  it.each([
    ['https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=3', 'dQw4w9WgXcQ'],
    ['youtube.com/watch?v=dQw4w9WgXcQ', 'dQw4w9WgXcQ'],
    ['https://m.youtube.com/watch?v=dQw4w9WgXcQ', 'dQw4w9WgXcQ'],
    ['https://youtu.be/dQw4w9WgXcQ?si=x', 'dQw4w9WgXcQ'],
    ['https://www.youtube.com/live/dQw4w9WgXcQ?feature=share', 'dQw4w9WgXcQ'],
    ['https://www.youtube.com/embed/dQw4w9WgXcQ', 'dQw4w9WgXcQ'],
    ['https://www.youtube.com/shorts/dQw4w9WgXcQ', 'dQw4w9WgXcQ'],
    [' dQw4w9WgXcQ ', 'dQw4w9WgXcQ'],
  ])('reads the YouTube video in %s', (input, id) => {
    expect(youtubeVideoIDFrom(input)).toBe(id);
  });

  it.each([
    '',
    'https://www.youtube.com/@TheCreator',
    'https://www.youtube.com/watch?v=short',
    'https://vimeo.com/watch?v=dQw4w9WgXcQ',
    'https://youtu.be/',
    'http://[bad',
  ])('refuses %s', (input) => {
    expect(youtubeVideoIDFrom(input)).toBeUndefined();
  });

  it('reads a Twitch login, an @name or a twitch.tv link', () => {
    expect(twitchChannelFrom('TheCreator')).toBe('thecreator');
    expect(twitchChannelFrom('@the_creator')).toBe('the_creator');
    expect(twitchChannelFrom('https://www.twitch.tv/TheCreator/videos')).toBe(
      'thecreator',
    );
    expect(twitchChannelFrom('abc')).toBeUndefined();
    expect(twitchChannelFrom('a'.repeat(26))).toBeUndefined();
    expect(twitchChannelFrom('the creator')).toBeUndefined();
  });

  it('recognises a YouTube player error message', () => {
    expect(youtubeEmbedFailed('{"event":"onError","info":150,"id":"p1"}')).toBe(
      'p1',
    );
    expect(youtubeEmbedFailed({ event: 'onError', info: 101 })).toBe('');
    expect(youtubeEmbedFailed('{"event":"infoDelivery"}')).toBeUndefined();
    expect(youtubeEmbedFailed('not json')).toBeUndefined();
    expect(youtubeEmbedFailed(null)).toBeUndefined();
  });
});

describe('StreamPlayerComponent', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.removeItem(STREAM_PREFERENCE_KEY);
  });

  function mount(
    watch: readonly StreamWatch[],
    state = 'live',
    stream?: string,
  ) {
    const query = new BehaviorSubject(
      convertToParamMap(stream ? { stream } : {}),
    );
    TestBed.configureTestingModule({
      imports: [StreamPlayerComponent],
      providers: [
        provideRouter([]),
        { provide: ActivatedRoute, useValue: { queryParamMap: query } },
      ],
    });
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigate')
      .mockResolvedValue(true);
    const fixture = TestBed.createComponent(StreamPlayerComponent);
    fixture.componentRef.setInput('watch', watch);
    fixture.componentRef.setInput('state', state);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { fixture, el, navigate, query };
  }

  it('renders nothing without a watch link', () => {
    const { el } = mount([]);
    expect(el.querySelector('[data-test=player]')).toBeNull();
  });

  it('plays the one stream on top, with no selector, a lag hint and the link-out under it', () => {
    const { el } = mount([yt]);
    expect(el.querySelector('ion-segment')).toBeNull();
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'youtube.com/embed/dQw4w9WgXcQ',
    );
    expect(el.querySelector('[data-test=lag]')?.textContent).toContain('~15 s');
    const out = el.querySelector('[data-test=watch-on-youtube]') as unknown as {
      href: string;
      target: string;
    };
    expect(out.href).toBe('https://www.youtube.com/watch?v=dQw4w9WgXcQ');
    expect(out.target).toBe('_blank');
  });

  it('follows ?stream=, and a pick keeps it in the address and on this device', () => {
    const { el, fixture, navigate } = mount([yt, tw], 'live', 'twitch');
    expect(el.querySelectorAll('ion-segment-button')).toHaveLength(2);
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'player.twitch.tv',
    );
    const cmp = fixture.componentInstance as unknown as {
      pick(id: string): void;
    };
    cmp.pick('twitch'); // already playing: nothing happens
    expect(navigate).not.toHaveBeenCalled();
    cmp.pick('youtube');
    fixture.detectChanges();
    // Switches at once, though the address still says twitch.
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'youtube.com/embed',
    );
    expect(localStorage.getItem(STREAM_PREFERENCE_KEY)).toBe('youtube');
    expect(navigate).toHaveBeenCalledWith(
      [],
      expect.objectContaining({
        queryParams: { stream: 'youtube' },
        queryParamsHandling: 'merge',
        replaceUrl: true,
      }),
    );
  });

  it('follows the address again once it moves (back/forward)', () => {
    const { el, fixture, query } = mount([yt, tw], 'live', 'twitch');
    const cmp = fixture.componentInstance as unknown as {
      pick(id: string): void;
    };
    cmp.pick('youtube');
    fixture.detectChanges();
    query.next(convertToParamMap({ stream: 'youtube' })); // the pick lands
    fixture.detectChanges();
    query.next(convertToParamMap({ stream: 'twitch' })); // back
    fixture.detectChanges();
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'player.twitch.tv',
    );
  });

  it('starts the next show fresh when the list empties in between', () => {
    const { el, fixture } = mount([tw]);
    fixture.componentRef.setInput('watch', []);
    fixture.detectChanges();
    fixture.componentRef.setInput('watch', [yt, tw]);
    fixture.detectChanges();
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'youtube.com/embed',
    );
  });

  it('forgets a pick whose navigation never landed when another show loads', () => {
    const { fixture } = mount([yt, tw]);
    const cmp = fixture.componentInstance as unknown as {
      pick(id: string): void;
      picked(): string | undefined;
    };
    cmp.pick('twitch');
    expect(cmp.picked()).toBe('twitch');
    fixture.componentRef.setInput('watch', []);
    fixture.detectChanges();
    // Only the remembered choice carries over, never the stale pick.
    expect(cmp.picked()).toBeUndefined();
  });

  it('never switches by itself when the host adds a link that sorts first', () => {
    const { el, fixture } = mount([tw]);
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain('twitch');
    fixture.componentRef.setInput('watch', [yt, tw]);
    fixture.detectChanges();
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain('twitch');
  });

  it('ignores an error reported for another embed', () => {
    const { el, fixture } = mount([yt]);
    const frame = el.querySelector('iframe') as HTMLIFrameElement;
    window.dispatchEvent(
      new MessageEvent('message', {
        origin: 'https://www.youtube.com',
        source: frame.contentWindow,
        data: JSON.stringify({
          event: 'onError',
          info: 150,
          id: 'https://www.youtube.com/embed/M7lc1UVf-VE',
        }),
      }),
    );
    fixture.detectChanges();
    expect(el.querySelector('[data-test=player-fallback]')).toBeNull();
    expect(el.querySelector('iframe')).not.toBeNull();
  });

  it('forgets an embed failure once the host replaces the video', () => {
    const { el, fixture } = mount([yt]);
    const frame = el.querySelector('iframe') as HTMLIFrameElement;
    window.dispatchEvent(
      new MessageEvent('message', {
        origin: 'https://www.youtube.com',
        source: frame.contentWindow,
        data: JSON.stringify({ event: 'onError', info: 150, id: frame.src }),
      }),
    );
    fixture.detectChanges();
    expect(el.querySelector('[data-test=player-fallback]')).not.toBeNull();
    fixture.componentRef.setInput('watch', [
      { platform: 'youtube', videoID: 'M7lc1UVf-VE', source: 'host' },
    ]);
    fixture.detectChanges();
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain(
      'M7lc1UVf-VE',
    );
  });

  it('keeps playing while the show is ending (the platforms lag)', () => {
    const { el } = mount([yt, tw], 'ending');
    expect(el.querySelector('iframe')).not.toBeNull();
    expect(el.querySelector('[data-test=lag]')).toBeNull();
  });

  it('uses a dropdown for three or more streams', () => {
    const { el } = mount([
      yt,
      tw,
      { platform: 'youtube', videoID: 'aaaaaaaaaaa' },
    ]);
    expect(el.querySelector('ion-select')).not.toBeNull();
  });

  it('shows the remembered choice when the address names none', () => {
    localStorage.setItem(STREAM_PREFERENCE_KEY, 'twitch');
    const { el } = mount([yt, tw]);
    expect(el.querySelector('iframe')?.getAttribute('src')).toContain('twitch');
  });

  it('keeps the link but no player before the show and for an ended Twitch stream', () => {
    const before = mount([yt], 'scheduled').el;
    expect(before.querySelector('iframe')).toBeNull();
    expect(
      before.querySelector('[data-test=player-poster]')?.textContent,
    ).toContain('when the show goes live');
    expect(before.querySelector('[data-test=watch-on-youtube]')).not.toBeNull();
    TestBed.resetTestingModule();
    const ended = mount([tw], 'ended').el;
    expect(ended.querySelector('iframe')).toBeNull();
    expect(ended.textContent).toContain('The live stream has ended.');
    TestBed.resetTestingModule();
    const replay = mount([yt], 'ended').el;
    expect(replay.querySelector('iframe')).not.toBeNull();
    expect(replay.querySelector('[data-test=lag]')).toBeNull();
  });

  it('falls back to the link when YouTube reports the embed cannot play', () => {
    const { el, fixture } = mount([yt]);
    const frame = el.querySelector('iframe') as HTMLIFrameElement;
    window.dispatchEvent(
      new MessageEvent('message', {
        origin: 'https://www.youtube.com',
        source: frame.contentWindow,
        data: JSON.stringify({ event: 'onError', info: 150, id: frame.src }),
      }),
    );
    // A message from elsewhere is ignored.
    window.dispatchEvent(
      new MessageEvent('message', {
        origin: 'https://evil.example',
        data: '{"event":"onError"}',
      }),
    );
    fixture.detectChanges();
    expect(el.querySelector('iframe')).toBeNull();
    expect(
      el.querySelector('[data-test=player-fallback]')?.textContent,
    ).toContain("can't play here");
  });
});
