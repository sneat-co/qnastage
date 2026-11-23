import { describe, expect, it } from 'vitest';
import {
  backgroundOptions,
  choiceKey,
  defaultBackground,
  defaultVertical,
  destinationText,
  landscapeDestinations,
  optionChoice,
  portraitDestination,
  PRESETS,
  savedDestinationIDs,
  type StreamChannel,
} from './video-picture';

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
    { id: 'd2', orientation: 'landscape', platform: 'twitch', label: 'Brand' },
    { id: 'd3', orientation: 'landscape', platform: '' },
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
  default: { backgroundID: 'bg_k2Pz' },
};

describe('go-live picture', () => {
  it('lists 8 presets served by amastage.tv, sunrise-soft first', () => {
    expect(PRESETS.map((p) => p.id)).toEqual([
      'sunrise-soft',
      'peach-haze',
      'dawn-linen',
      'apricot-glow',
      'sand-dune',
      'morning-mist',
      'honey-light',
      'coral-calm',
    ]);
    expect(PRESETS[0].landscapeURL).toBe(
      'https://amastage.tv/assets/stream-backgrounds/sunrise-soft-landscape.png',
    );
    expect(PRESETS[7].portraitURL).toBe(
      'https://amastage.tv/assets/stream-backgrounds/coral-calm-portrait.png',
    );
  });
  it('offers the channel backgrounds first, then the presets', () => {
    expect(backgroundOptions(channel, []).map((o) => o.id)[0]).toBe('bg_k2Pz');
    expect(backgroundOptions(channel, []).length).toBe(9);
    const serverPresets = [PRESETS[1]];
    expect(backgroundOptions(undefined, serverPresets)).toEqual(serverPresets);
    expect(
      backgroundOptions(
        { ...channel, presets: serverPresets, backgrounds: [] },
        [],
      ),
    ).toEqual(serverPresets);
  });
  it('keys presets and channel backgrounds apart', () => {
    expect(choiceKey({})).toBe('preset:sunrise-soft');
    expect(choiceKey({ backgroundID: 'sunrise-soft' })).toBe('bg:sunrise-soft');
    expect(optionChoice(PRESETS[2])).toEqual({ preset: 'dawn-linen' });
    expect(optionChoice(channel.backgrounds[0])).toEqual({
      backgroundID: 'bg_k2Pz',
    });
  });
  it('starts from the channel default, else sunrise-soft', () => {
    expect(defaultBackground(channel)).toEqual({ backgroundID: 'bg_k2Pz' });
    expect(
      defaultBackground({ ...channel, default: { preset: 'sand-dune' } }),
    ).toEqual({ preset: 'sand-dune' });
    expect(defaultBackground(undefined)).toEqual({ preset: 'sunrise-soft' });
  });
  it('defaults vertical on only with a portrait destination', () => {
    expect(defaultVertical(channel)).toBe(true);
    expect(
      defaultVertical({
        ...channel,
        destinations: channel.destinations.slice(0, 1),
      }),
    ).toBe(false);
    expect(defaultVertical(undefined)).toBe(false);
  });
  it('splits destinations by orientation and masks the key', () => {
    expect(landscapeDestinations(channel).map((d) => d.id)).toEqual([
      'd1',
      'd2',
      'd3',
    ]);
    expect(landscapeDestinations(undefined)).toEqual([]);
    expect(portraitDestination(channel)?.id).toBe('v1');
    expect(destinationText(channel.destinations[0])).toBe('YouTube ••••x7Qa');
    expect(destinationText(channel.destinations[1])).toBe('Twitch ••••');
    expect(destinationText(channel.destinations[2])).toBe('Stream ••••');
  });
  it('sends known landscape IDs (at most 2) and the portrait one last', () => {
    expect(
      savedDestinationIDs(channel, ['d2', 'zz', 'd1', 'd3'], true),
    ).toEqual(['d2', 'd1', 'v1']);
    expect(savedDestinationIDs(channel, ['d1'], false)).toEqual(['d1']);
    expect(savedDestinationIDs(channel, [], true)).toEqual([]);
  });
});

describe('picker thumbnails', () => {
  it('uses the small preset thumbnail, else the landscape image', async () => {
    const { thumbURL } = await import('./video-picture');
    expect(thumbURL(PRESETS[0])).toBe(
      'https://amastage.tv/assets/stream-backgrounds/sunrise-soft-thumb.webp',
    );
    expect(thumbURL(channel.backgrounds[0])).toBe('https://media.test/l.png');
    expect(
      thumbURL({
        ...channel.backgrounds[0],
        thumbURL: 'https://media.test/t.webp',
      }),
    ).toBe('https://media.test/t.webp');
  });
});
