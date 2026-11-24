// Fixture data for the dev-only /dev/show-design prototype. Invented content
// only: no real people, channels, keys or charges.
import {
  PRESETS,
  type BackgroundOption,
  type StreamChannelsAnswer,
} from './lib-deep';

export const SHOW_CODE = 'k7f2xm';
export const SHOW_TITLE = 'Cooking on a budget: ask me anything';
export const SHOW_LINK = `qnastage.tv/show/${SHOW_CODE}`;

export type FrameState = 'scheduled' | 'preparing' | 'live' | 'ended';
export const FRAME_STATES: readonly FrameState[] = [
  'scheduled',
  'preparing',
  'live',
  'ended',
];

/** Reads the frame's state from its own address (each frame is its own document). */
export function frameParams(search = globalThis.location?.search ?? '') {
  const p = new URLSearchParams(search);
  const raw = p.get('state') as FrameState | null;
  const state: FrameState = raw && FRAME_STATES.includes(raw) ? raw : 'live';
  const streams =
    p.get('streams') === 'youtube'
      ? 'youtube'
      : p.get('streams') === 'three'
        ? 'three'
        : 'both';
  return { state, streams, low: p.get('low') === '1' } as const;
}

// ---- People and captions (addendum R4b/R4c) ---------------------------------

export interface FixturePerson {
  readonly userID: string;
  /** The profile's full name; empty when the user never set one. */
  readonly fullName: string;
  readonly role: 'Host' | 'Co-host' | 'Guest';
  readonly initials: string;
  readonly hue: number;
}

export const PEOPLE: readonly FixturePerson[] = [
  {
    userID: 'u_alex',
    fullName: 'Alex T.',
    role: 'Host',
    initials: 'AT',
    hue: 280,
  },
  {
    userID: 'u_mira',
    fullName: 'Mira K.',
    role: 'Co-host',
    initials: 'MK',
    hue: 330,
  },
  {
    userID: 'u_jon',
    fullName: 'Jon P.',
    role: 'Guest',
    initials: 'JP',
    hue: 30,
  },
  // No full name on the profile: the caption falls back to the user ID (R4b).
  { userID: 'u_8f3k2q', fullName: '', role: 'Guest', initials: '8F', hue: 200 },
];

/** R4b: the default name line is the user's display title, full name else user ID. */
export function displayTitle(p: FixturePerson): string {
  return p.fullName.trim() || p.userID;
}

/** Studio overrides, keyed by user ID; empty strings mean "use the default". */
export interface Caption {
  readonly name: string;
  readonly note: string;
}

export const INITIAL_CAPTIONS: Readonly<Record<string, Caption>> = {
  u_alex: { name: '', note: 'Founder of QnAStage.tv' },
};

export function captionName(p: FixturePerson, c: Caption | undefined): string {
  return c?.name.trim() || displayTitle(p);
}

/** R4c: the MVP caption is one line, "Alex T - Founder of QnAStage.tv". */
export function oneLineCaption(
  p: FixturePerson,
  c: Caption | undefined,
): string {
  const note = c?.note.trim();
  return note ? `${captionName(p, c)} - ${note}` : captionName(p, c);
}

export const CAPTION_RENDER_NOTE =
  'Broadcast: Daily baseline labels are one line. Two-line caption needs a spike (custom overlay); interim = lower-third banner for the current speaker.';
export const MVP_CAPTION_NOTE =
  'Edits apply to the broadcast when the person (re)joins / client rename.';

// ---- Questions ----------------------------------------------------------------

export interface FixtureQuestion {
  readonly id: string;
  readonly text: string;
  readonly name: string;
  votes: number;
  boosts: number;
  status: 'waiting' | 'approved' | 'onair' | 'answered';
  readonly video?: boolean;
}

export function questions(): FixtureQuestion[] {
  return [
    {
      id: 'q1',
      text: 'How do you plan a week of dinners for under €40?',
      name: 'Viewer 1',
      votes: 31,
      boosts: 2,
      status: 'onair',
    },
    {
      id: 'q2',
      text: 'What’s one pantry staple you’d never skip?',
      name: 'Viewer 2',
      votes: 24,
      boosts: 1,
      status: 'approved',
    },
    {
      id: 'q3',
      text: 'Can you freeze cooked rice safely?',
      name: 'Viewer 3',
      votes: 18,
      boosts: 0,
      status: 'approved',
      video: true,
    },
    {
      id: 'q4',
      text: 'Best knife for a beginner under €30?',
      name: 'Viewer 4',
      votes: 11,
      boosts: 0,
      status: 'approved',
    },
    {
      id: 'q5',
      text: 'How do you keep herbs fresh for more than a few days?',
      name: 'Viewer 5',
      votes: 0,
      boosts: 0,
      status: 'waiting',
    },
    {
      id: 'q6',
      text: 'A vegetarian protein that isn’t tofu?',
      name: 'Viewer 6',
      votes: 0,
      boosts: 0,
      status: 'waiting',
      video: true,
    },
    {
      id: 'q7',
      text: 'What was the first dish you cooked on this channel?',
      name: 'Viewer 7',
      votes: 40,
      boosts: 3,
      status: 'answered',
    },
    {
      id: 'q8',
      text: 'Cast iron or non-stick for a first pan?',
      name: 'Viewer 8',
      votes: 27,
      boosts: 0,
      status: 'answered',
    },
  ];
}

// ---- Streams and the picture ----------------------------------------------------

export type StreamID = 'youtube' | 'twitch' | 'kick';
export type StreamStatus = 'live' | 'offline' | 'unavailable';

export interface FixtureStream {
  readonly id: StreamID;
  readonly title: string;
  readonly latency: string;
}

export const STREAMS: readonly FixtureStream[] = [
  { id: 'youtube', title: 'YouTube', latency: '~10–30 s behind' },
  { id: 'twitch', title: 'Twitch', latency: '~3 s behind' },
  { id: 'kick', title: 'Kick', latency: '~5 s behind' },
];

/** Local gradient thumbnails: the real preset images live on qnastage.tv, which the prototype never loads. */
const PRESET_COLORS: Record<string, [string, string]> = {
  'sunrise-soft': ['#fff0db', '#d2bce7'],
  'peach-haze': ['#ffd9c2', '#f3b8a4'],
  'dawn-linen': ['#f8efe3', '#e2d3c3'],
  'apricot-glow': ['#ffd59e', '#f4a77c'],
  'sand-dune': ['#eedcbc', '#c9a77f'],
  'morning-mist': ['#e5ecf2', '#c6cfe0'],
  'honey-light': ['#fff1b8', '#f6d38a'],
  'coral-calm': ['#ffd0c4', '#e98b7d'],
};

export function presetGradient(id: string): string {
  const [a, b] = PRESET_COLORS[id] ?? ['#fff0db', '#d2bce7'];
  return `linear-gradient(135deg, ${a}, ${b})`;
}

function svgData(id: string, w: number, h: number): string {
  const [a, b] = PRESET_COLORS[id] ?? ['#fff0db', '#d2bce7'];
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${a}"/><stop offset="1" stop-color="${b}"/></linearGradient></defs><rect width="100%" height="100%" fill="url(#g)"/></svg>`;
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
}

/** The 8 built-in presets (ids and titles from the library), with local images. */
export const LOCAL_PRESETS: readonly BackgroundOption[] = PRESETS.map((p) => ({
  ...p,
  landscapeURL: svgData(p.id, 1280, 720),
  portraitURL: svgData(p.id, 720, 1280),
  thumbURL: svgData(p.id, 320, 180),
}));

/** One YouTube channel with saved landscape and portrait destinations. */
export const CHANNELS_ANSWER: StreamChannelsAnswer = {
  presets: LOCAL_PRESETS,
  channels: [
    {
      platform: 'youtube',
      channelID: 'UC-fixture-alexlive',
      title: 'Alex Live (fixture)',
      handle: '@alexlive',
      verticalByDefault: true,
      destinations: [
        {
          id: 'd-land',
          orientation: 'landscape',
          label: 'Main',
          keyLast4: 'x7Qa',
          platform: 'youtube',
        },
        {
          id: 'd-port',
          orientation: 'portrait',
          label: 'Shorts',
          keyLast4: 'p9Lm',
          platform: 'youtube',
        },
      ],
      backgrounds: [],
      presets: LOCAL_PRESETS,
      default: { preset: 'sunrise-soft' },
    },
  ],
};

// ---- Discovery ----------------------------------------------------------------

export interface ListedShow {
  readonly code: string;
  readonly title: string;
  readonly host: string;
  readonly live: boolean;
  /** Minutes from now (negative = started that long ago). */
  readonly offsetMin: number;
}

export const LISTED_SHOWS: readonly ListedShow[] = [
  {
    code: SHOW_CODE,
    title: SHOW_TITLE,
    host: 'Alex T.',
    live: true,
    offsetMin: -24,
  },
  {
    code: 'r4dq9w',
    title: 'Indie games: devlog Q&A',
    host: 'Mira K.',
    live: true,
    offsetMin: -8,
  },
  {
    code: 'b8nv2t',
    title: 'Running your first marathon',
    host: 'Jon P.',
    live: false,
    offsetMin: 90,
  },
  {
    code: 'h3kz7p',
    title: 'Home studio on a budget',
    host: 'Sam R.',
    live: false,
    offsetMin: 60 * 26,
  },
  {
    code: 'w2cf8j',
    title: 'Ask a bread baker',
    host: 'Lee W.',
    live: false,
    offsetMin: 60 * 50,
  },
];

export function localTime(offsetMin: number): string {
  return new Date(Date.now() + offsetMin * 60_000).toLocaleString(undefined, {
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}
