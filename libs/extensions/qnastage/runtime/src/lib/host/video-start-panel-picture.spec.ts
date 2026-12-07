import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlannedShow } from '../planning/planning-api';
import { VideoStartPanelComponent } from './video-start-panel.component';
import type { StreamChannel, StreamChannelsAnswer } from './video-picture';
import { GoLiveRefused, VideoStartSource } from './video-start-source';

const show: PlannedShow = {
  id: 'show-1',
  spaceID: 'space-1',
  code: 'rc8zf4',
  title: 'Video',
  description: '',
  createdAt: '',
  createdBy: 'owner',
  state: 'scheduled',
  level: { kind: 'video' },
};

const channel: StreamChannel = {
  platform: 'youtube',
  channelID: 'UCa1',
  title: 'Alex Live',
  verticalByDefault: true,
  destinations: [
    {
      id: 'd1',
      orientation: 'landscape',
      keyLast4: 'x7Qa',
      platform: 'youtube',
    },
    {
      id: 'd2',
      orientation: 'landscape',
      keyLast4: 'k2Pz',
      platform: 'youtube',
      label: 'Brand',
    },
    {
      id: 'd3',
      orientation: 'landscape',
      keyLast4: 'zz11',
      platform: 'youtube',
    },
    {
      id: 'v1',
      orientation: 'portrait',
      keyLast4: '9pLm',
      platform: 'youtube',
    },
  ],
  backgrounds: [
    {
      id: 'bg_k2Pz',
      title: 'Studio wall',
      landscapeURL: 'https://media.test/l.png',
      portraitURL: 'https://media.test/p.png',
    },
  ],
  presets: [],
  default: { preset: 'peach-haze' },
};

function mount(
  answer: StreamChannelsAnswer | Error,
  shown: PlannedShow = show,
) {
  const source = {
    resolve: vi.fn().mockResolvedValue(shown),
    channels:
      answer instanceof Error
        ? vi.fn().mockRejectedValue(answer)
        : vi.fn().mockResolvedValue(answer),
    start: vi.fn().mockResolvedValue({ ...shown, state: 'live' }),
  };
  TestBed.configureTestingModule({
    imports: [VideoStartPanelComponent],
    providers: [
      provideRouter([]),
      { provide: VideoStartSource, useValue: source },
    ],
  });
  const fixture = TestBed.createComponent(VideoStartPanelComponent);
  fixture.componentRef.setInput('context', {
    code: shown.code,
    current: () => true,
  });
  fixture.detectChanges();
  const panel = fixture.componentInstance;
  const el = (name: string) =>
    fixture.nativeElement.querySelector(`[data-test="${name}"]`);
  function input(name: string, value: string) {
    el(name).dispatchEvent(new CustomEvent('ionInput', { detail: { value } }));
    fixture.detectChanges();
  }
  async function prepare() {
    await panel.prepare();
    fixture.detectChanges();
  }
  return { fixture, panel, source, el, input, prepare };
}

afterEach(() => TestBed.resetTestingModule());

describe('go-live picture card', () => {
  it('starts with the channel saved destinations, vertical and background, never a key', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    expect(h.source.channels).toHaveBeenCalledWith(
      'space-1',
      expect.anything(),
    );
    // Ionic's scoped label patches textContent; read the rendered markup.
    expect(h.el('channel-title').innerHTML).toContain('Alex Live');
    expect(h.el('manage-channel').getAttribute('href')).toBe(
      '/videostreaming/channels?spaceID=space-1',
    );
    expect(h.panel.$savedMode()).toBe(true);
    expect(h.panel.$selectedIDs()).toEqual(['d1']);
    expect(h.panel.$vertical()).toBe(true);
    expect(h.el('vertical-destination').textContent).toContain('••••9pLm');
    expect(h.el('destination-hint').innerHTML).toContain(
      'saved destinations you ticked',
    );
    expect(
      h.el('background-peach-haze').querySelector('img').getAttribute('src'),
    ).toBe(
      'https://askstage.tv/assets/stream-backgrounds/peach-haze-thumb.webp',
    );
    expect(h.el('stream-url')).toBeNull();
    expect(h.el('destination-d1').textContent).toContain('YouTube ••••x7Qa');
    // At most 2 landscape destinations.
    h.panel.toggleDestination('d2');
    h.panel.toggleDestination('d3');
    expect(h.panel.$selectedIDs()).toEqual(['d1', 'd2']);
    h.fixture.detectChanges();
    expect(h.el('destination-d3').disabled).toBe(true);
    h.el('background-bg_k2Pz').click();
    h.fixture.detectChanges();
    expect(h.el('background-bg_k2Pz').getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(h.el('background-peach-haze').getAttribute('aria-pressed')).toBe(
      'false',
    );
    await h.panel.start();
    const [, target, , second, picture] = h.source.start.mock.calls[0];
    expect(target).toBeUndefined();
    expect(second).toBeUndefined();
    expect(picture).toEqual({
      channel: { platform: 'youtube', channelID: 'UCa1' },
      destinationIDs: ['d1', 'd2', 'v1'],
      vertical: true,
      background: { backgroundID: 'bg_k2Pz' },
    });
    expect(h.panel.$message()).toContain('server accepted');
  });

  it('goes live without streaming when no saved destination is ticked', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    h.panel.toggleDestination('d1');
    h.fixture.detectChanges();
    expect(h.el('start-video').textContent).toContain(
      'Go live without streaming',
    );
    await h.panel.start();
    expect(h.source.start.mock.calls[0][4]).toMatchObject({
      destinationIDs: [],
      vertical: false,
    });
    expect(h.panel.$message()).toContain('Nothing is streamed out');
  });

  it('needs a portrait key to stream vertical from saved destinations', async () => {
    const landscapeOnly = {
      ...channel,
      verticalByDefault: false,
      destinations: channel.destinations.slice(0, 1),
    };
    const h = mount({ channels: [landscapeOnly], presets: [] });
    await h.prepare();
    expect(h.panel.$vertical()).toBe(false);
    h.panel.setVertical(true);
    h.fixture.detectChanges();
    expect(h.el('vertical-needs-key')).not.toBeNull();
    expect(h.el('start-video').disabled).toBe(true);
  });

  it('pastes instead, with a vertical key, and offers the saved keys back', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    h.el('paste-instead').click();
    h.fixture.detectChanges();
    h.input('stream-url', 'rtmps://a.test/live');
    h.input('stream-key', 'k1');
    expect(h.panel.$vertical()).toBe(true);
    expect(h.el('start-video').disabled).toBe(true);
    h.input('vertical-stream-url', 'rtmps://a.test/live');
    h.input('vertical-stream-key', 'k1');
    expect(h.el('start-video').disabled).toBe(true);
    h.input('vertical-stream-key', 'k2');
    h.panel.addSecond();
    h.fixture.detectChanges();
    h.input('second-stream-url', 'rtmps://b.test/live');
    h.input('second-stream-key', 'k2');
    h.input('vertical-stream-url', 'rtmps://b.test/live');
    expect(h.el('start-video').disabled).toBe(true);
    h.input('vertical-stream-key', 'k3');
    expect(h.el('start-video').disabled).toBe(false);
    await h.panel.start();
    const [, target, , second, picture] = h.source.start.mock.calls[0];
    expect(target).toEqual({ url: 'rtmps://a.test/live', key: 'k1' });
    expect(second).toEqual({ url: 'rtmps://b.test/live', key: 'k2' });
    expect(picture).toEqual({
      channel: { platform: 'youtube', channelID: 'UCa1' },
      vertical: true,
      verticalTarget: { url: 'rtmps://b.test/live', key: 'k3' },
      background: { preset: 'peach-haze' },
    });
    expect(h.panel.$verticalKey()).toBe('');
  });

  it('switches back to the saved keys', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    h.panel.$paste.set(true);
    h.fixture.detectChanges();
    h.el('use-saved').click();
    h.fixture.detectChanges();
    expect(h.panel.$savedMode()).toBe(true);
  });

  it('picks between several channels with their defaults', async () => {
    const other: StreamChannel = {
      ...channel,
      channelID: 'UCb2',
      title: 'Brand',
      verticalByDefault: false,
      destinations: [],
      backgrounds: [],
      default: {},
    };
    const h = mount({ channels: [channel, other], presets: [] });
    await h.prepare();
    expect(h.el('channel-select')).not.toBeNull();
    h.el('channel-select').dispatchEvent(
      new CustomEvent('ionChange', { detail: { value: 'UCb2' } }),
    );
    h.fixture.detectChanges();
    expect(h.panel.$channel()?.title).toBe('Brand');
    expect(h.panel.$savedMode()).toBe(false);
    expect(h.panel.$background()).toEqual({ preset: 'sunrise-soft' });
    expect(h.el('stream-url')).not.toBeNull();
  });

  it('invites to connect a channel when none is linked', async () => {
    const h = mount({ channels: [], presets: [] });
    await h.prepare();
    expect(h.el('connect-channel').getAttribute('href')).toBe(
      '/videostreaming/channels?spaceID=space-1',
    );
    expect(h.el('background-sunrise-soft').getAttribute('aria-pressed')).toBe(
      'true',
    );
    h.input('stream-url', 'rtmps://a.test/live');
    h.input('stream-key', 'k1');
    // Vertical asked without a pasted vertical key: not valid yet.
    h.panel.setVertical(true);
    h.fixture.detectChanges();
    expect(h.el('start-video').disabled).toBe(true);
    h.panel.setVertical(false);
    h.fixture.detectChanges();
    await h.panel.start();
    expect(h.source.start.mock.calls[0][4]).toEqual({
      vertical: false,
      background: { preset: 'sunrise-soft' },
    });
  });

  it('falls back to paste and presets when the picker cannot load', async () => {
    const h = mount(new Error('offline'));
    await h.prepare();
    expect(h.panel.$channelsUnavailable()).toBe(true);
    expect(h.el('connect-channel')).toBeNull();
    expect(h.el('stream-url')).not.toBeNull();
    expect(h.panel.$backgrounds().length).toBe(8);
  });

  it('uses the server presets when given', async () => {
    const preset = {
      id: 'sand-dune',
      title: 'Sand dune',
      landscapeURL: 'https://askstage.tv/l.png',
      portraitURL: 'https://askstage.tv/p.png',
      preset: true,
    };
    const h = mount({
      channels: [],
      presets: [preset],
      channelsUnavailable: true,
    });
    await h.prepare();
    expect(h.panel.$backgrounds()).toEqual([preset]);
  });

  it('opens the next form on paste after an unreadable saved key', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    h.source.start.mockRejectedValueOnce(
      new GoLiveRefused(
        'We could not use the saved key. Paste it again.',
        false,
        true,
      ),
    );
    await h.panel.start();
    expect(h.panel.$message()).toContain('Paste it again');
    await h.prepare();
    expect(h.panel.$savedMode()).toBe(false);
    expect(h.el('stream-url')).not.toBeNull();
  });

  it('tells the host when the vertical feed stopped but the main stream is live', async () => {
    const h = mount({ channels: [channel], presets: [] });
    await h.prepare();
    h.source.start.mockResolvedValueOnce({
      ...show,
      state: 'live',
      verticalStatus: 'failed',
    });
    await h.panel.start();
    expect(h.panel.$message()).toContain(
      'Vertical stream stopped — the main stream is still live.',
    );
  });

  it('keeps a demo to one destination and no vertical', async () => {
    const h = mount(
      { channels: [channel], presets: [] },
      { ...show, level: { kind: 'video', demo: true } },
    );
    await h.prepare();
    expect(h.panel.$vertical()).toBe(false);
    h.panel.toggleDestination('d2');
    expect(h.panel.$selectedIDs()).toEqual(['d1']);
    h.panel.setVertical(true);
    expect(h.panel.$vertical()).toBe(false);
  });
});
