// The go-live picture: a linked channel, its saved destinations or a pasted
// key, "Also stream vertical" and a background (backend
// facade4qnastage/stream_channels.go; GET qnastage/stream_channels). Keys
// never reach the browser: saved destinations come as ID, orientation and
// the key's last 4 characters only.

export type Orientation = 'landscape' | 'portrait';

export interface SavedDestination {
  readonly id: string;
  readonly orientation: Orientation;
  readonly label?: string;
  readonly keyLast4?: string;
  readonly platform: string;
}

export interface BackgroundOption {
  readonly id: string;
  readonly title: string;
  readonly landscapeURL: string;
  readonly portraitURL: string;
  /** A small (320x180) landscape preview for the picker. */
  readonly thumbURL?: string;
  readonly preset?: boolean;
}

/** Exactly one of `preset` or `backgroundID`; both empty = the channel default. */
export interface BackgroundChoice {
  readonly preset?: string;
  readonly backgroundID?: string;
}

export interface StreamChannel {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  readonly verticalByDefault?: boolean;
  readonly destinations: readonly SavedDestination[];
  readonly backgrounds: readonly BackgroundOption[];
  readonly presets: readonly BackgroundOption[];
  readonly default: BackgroundChoice;
}

export interface StreamChannelsAnswer {
  readonly channels: readonly StreamChannel[];
  readonly presets: readonly BackgroundOption[];
  /** The host has no channel module: paste and presets only. */
  readonly channelsUnavailable?: boolean;
}

/** The channel page (built by the videostreaming module). */
export const MANAGE_CHANNELS_ROUTE = '/videostreaming/channels';

export const DEFAULT_PRESET = 'sunrise-soft';

const PRESET_BASE = 'https://qnastage.tv/assets/stream-backgrounds/';

/** The 8 built-in presets, used until (or when) the server's list is not available. */
export const PRESETS: readonly BackgroundOption[] = [
  ['sunrise-soft', 'Sunrise soft'],
  ['peach-haze', 'Peach haze'],
  ['dawn-linen', 'Dawn linen'],
  ['apricot-glow', 'Apricot glow'],
  ['sand-dune', 'Sand dune'],
  ['morning-mist', 'Morning mist'],
  ['honey-light', 'Honey light'],
  ['coral-calm', 'Coral calm'],
].map(([id, title]) => ({
  id,
  title,
  landscapeURL: `${PRESET_BASE}${id}-landscape.png`,
  portraitURL: `${PRESET_BASE}${id}-portrait.png`,
  thumbURL: `${PRESET_BASE}${id}-thumb.webp`,
  preset: true,
}));

/** A picker tile's identity: presets and channel backgrounds never collide. */
export function choiceKey(choice: BackgroundChoice): string {
  return choice.backgroundID
    ? `bg:${choice.backgroundID}`
    : `preset:${choice.preset || DEFAULT_PRESET}`;
}

export function optionChoice(option: BackgroundOption): BackgroundChoice {
  return option.preset ? { preset: option.id } : { backgroundID: option.id };
}

/** The tiles to show: the channel's own backgrounds first, then the presets. */
export function backgroundOptions(
  channel: StreamChannel | undefined,
  presets: readonly BackgroundOption[],
): readonly BackgroundOption[] {
  const builtIn = channel?.presets?.length
    ? channel.presets
    : presets.length
      ? presets
      : PRESETS;
  return [...(channel?.backgrounds ?? []), ...builtIn];
}

/** The picker tile's image: the small thumbnail, else the full landscape image. */
export function thumbURL(option: BackgroundOption): string {
  return option.thumbURL || option.landscapeURL;
}

/** The background a fresh form starts with: the channel's default, else sunrise-soft. */
export function defaultBackground(
  channel: StreamChannel | undefined,
): BackgroundChoice {
  const d = channel?.default;
  if (d?.backgroundID) return { backgroundID: d.backgroundID };
  return { preset: d?.preset || DEFAULT_PRESET };
}

export function landscapeDestinations(
  channel: StreamChannel | undefined,
): readonly SavedDestination[] {
  return (channel?.destinations ?? []).filter(
    (d) => d.orientation !== 'portrait',
  );
}

export function portraitDestination(
  channel: StreamChannel | undefined,
): SavedDestination | undefined {
  return channel?.destinations?.find((d) => d.orientation === 'portrait');
}

/** "YouTube ••••x7Qa" (or "••••" when the key was too short to show any of it). */
export function destinationText(d: SavedDestination): string {
  const platform =
    d.platform === 'youtube'
      ? 'YouTube'
      : d.platform
        ? d.platform[0].toUpperCase() + d.platform.slice(1)
        : 'Stream';
  return `${platform} ••••${d.keyLast4 ?? ''}`;
}

/** Vertical defaults on only when the channel asks for it and can do it. */
export function defaultVertical(channel: StreamChannel | undefined): boolean {
  return !!channel?.verticalByDefault && !!portraitDestination(channel);
}

/** The saved part of a start body: the channel and the destination IDs (portrait last). */
export function savedDestinationIDs(
  channel: StreamChannel,
  landscapeIDs: readonly string[],
  vertical: boolean,
): string[] {
  const known = new Set(landscapeDestinations(channel).map((d) => d.id));
  const ids = landscapeIDs.filter((id) => known.has(id)).slice(0, 2);
  const portrait = portraitDestination(channel);
  if (vertical && portrait && ids.length) ids.push(portrait.id);
  return ids;
}

/** The host's notice while live, after the portrait feed failed. */
export const VERTICAL_STOPPED =
  'Vertical stream stopped — the main stream is still live.';
