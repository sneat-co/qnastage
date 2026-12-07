// The show page's player (AP-4: "Player first, link kept"): which of the
// host's stream.watch links to play, the embed and watch URLs, and the host's
// paste parsing in Studio. Pure functions, so the rules are tested alone.
//
// Spike S6 (2026-11-19, recorded in the lane notes): a public YouTube video
// embeds by ID (oEmbed 200) and plays muted with autoplay=1&mute=1; Twitch's
// player answers `frame-ancestors` built from every `parent`: https for a
// real host, http only for localhost. So the parents are askstage.tv plus the
// page's own host.

import type { StreamWatch } from '../board/board-answers';

export type StreamID = string;

export interface PlayableStream {
  /** `youtube`, `twitch`, or `youtube-2`/`twitch-2` for a platform's second link. */
  readonly id: StreamID;
  readonly platform: StreamWatch['platform'];
  readonly title: string;
  /** The embed address; built from a validated ID only. */
  readonly embedURL: string;
  /** The platform's own page, for chat and full screen (B1). */
  readonly watchURL: string;
  /** Typical delay behind the show, in seconds. */
  readonly lagSec: number;
}

/** Where the choice came from (P-7 precedence). */
export type StreamChoiceSource = 'address' | 'playing' | 'remembered' | 'host';

const YOUTUBE_ID = /^[A-Za-z0-9_-]{11}$/;
const TWITCH_LOGIN = /^[a-z0-9_]{4,25}$/;

/**
 * Typical delay of each platform's live player behind the show: YouTube's
 * Normal latency is about 15–30 s (Low under 10 s), Twitch about 2–5 s
 * (architecture.md §5). The hint says "about"; it is never measured.
 */
export const LAG_SEC: Readonly<Record<StreamWatch['platform'], number>> = {
  youtube: 15,
  twitch: 4,
};

/** The hosts Twitch's embed must name as `parent` (S6). */
export function twitchParents(pageHost: string | undefined): string[] {
  const parents = ['askstage.tv'];
  if (pageHost && pageHost !== 'askstage.tv') parents.push(pageHost);
  return parents;
}

/** The playable streams, in the host's order, skipping any malformed entry. */
export function playableStreams(
  watch: readonly StreamWatch[] | undefined,
  pageHost: string | undefined,
): PlayableStream[] {
  const out: PlayableStream[] = [];
  const count: Record<string, number> = {};
  for (const w of watch ?? []) {
    const n = (count[w.platform] = (count[w.platform] ?? 0) + 1);
    const id = n === 1 ? w.platform : `${w.platform}-${n}`;
    const suffix = n === 1 ? '' : ` ${n}`;
    if (w.platform === 'youtube' && w.videoID && YOUTUBE_ID.test(w.videoID)) {
      const v = encodeURIComponent(w.videoID);
      out.push({
        id,
        platform: 'youtube',
        title: 'YouTube' + suffix,
        embedURL: `https://www.youtube.com/embed/${v}?autoplay=1&mute=1&playsinline=1&rel=0&enablejsapi=1`,
        watchURL: `https://www.youtube.com/watch?v=${v}`,
        lagSec: LAG_SEC.youtube,
      });
    } else if (
      w.platform === 'twitch' &&
      w.channel &&
      TWITCH_LOGIN.test(w.channel)
    ) {
      const c = encodeURIComponent(w.channel);
      const parents = twitchParents(pageHost)
        .map((p) => `&parent=${encodeURIComponent(p)}`)
        .join('');
      out.push({
        id,
        platform: 'twitch',
        title: 'Twitch' + suffix,
        embedURL: `https://player.twitch.tv/?channel=${c}${parents}&autoplay=true&muted=true`,
        watchURL: `https://www.twitch.tv/${c}`,
        lagSec: LAG_SEC.twitch,
      });
    }
  }
  return out;
}

/**
 * P-7: `?stream=` when it names an available stream, else the viewer's
 * remembered choice, else the host's first link (the creator default).
 * Undefined when there is nothing to play. Playback never switches by itself:
 * `playing`, the stream on screen, stays while it is still listed, even when
 * the host adds a link that sorts before it; only the address (the viewer's
 * own pick) moves it.
 */
export function pickStream(
  streams: readonly PlayableStream[],
  address: string | null | undefined,
  remembered: string | null | undefined,
  playing?: string,
): { stream: PlayableStream; source: StreamChoiceSource } | undefined {
  const find = (id: string | null | undefined) =>
    id ? streams.find((s) => s.id === id) : undefined;
  const fromAddress = find(address);
  if (fromAddress) return { stream: fromAddress, source: 'address' };
  const onScreen = find(playing);
  if (onScreen) return { stream: onScreen, source: 'playing' };
  const fromMemory = find(remembered);
  if (fromMemory) return { stream: fromMemory, source: 'remembered' };
  return streams[0] && { stream: streams[0], source: 'host' };
}

/** "Video lags ~15 s": the hint under the player. */
export function lagText(stream: PlayableStream): string {
  return `Video lags ~${stream.lagSec} s behind the show. Questions and votes here are live.`;
}

/**
 * The YouTube video ID in what the host pasted: a watch, live, share
 * (youtu.be), embed or shorts link, or a bare 11-character ID.
 */
export function youtubeVideoIDFrom(input: string): string | undefined {
  const text = input.trim();
  if (YOUTUBE_ID.test(text)) return text;
  let url: URL;
  try {
    url = new URL(/^https?:\/\//i.test(text) ? text : `https://${text}`);
  } catch {
    return undefined;
  }
  const host = url.hostname.toLowerCase().replace(/^(www\.|m\.)/, '');
  let id: string | null | undefined;
  if (host === 'youtu.be') id = url.pathname.split('/')[1];
  else if (host === 'youtube.com' || host === 'youtube-nocookie.com') {
    const [, first, second] = url.pathname.split('/');
    id =
      first === 'watch'
        ? url.searchParams.get('v')
        : ['live', 'embed', 'shorts', 'v'].includes(first ?? '')
          ? second
          : undefined;
  }
  return id && YOUTUBE_ID.test(id) ? id : undefined;
}

/** The Twitch login the host typed: "TheCreator", "@thecreator" or a twitch.tv link. */
export function twitchChannelFrom(input: string): string | undefined {
  let text = input.trim();
  const link = /^(?:https?:\/\/)?(?:www\.|m\.)?twitch\.tv\/([^/?#]+)/i.exec(
    text,
  );
  if (link) text = link[1];
  const login = text.replace(/^@/, '').toLowerCase();
  return TWITCH_LOGIN.test(login) ? login : undefined;
}

/**
 * The player id of a YouTube message reporting that the video cannot play
 * here (onError), or undefined for any other message. The id is what the
 * page gave in its `listening` message, so a late error from a replaced
 * player is told apart.
 */
export function youtubeEmbedFailed(data: unknown): string | undefined {
  let message: unknown = data;
  if (typeof data === 'string') {
    try {
      message = JSON.parse(data);
    } catch {
      return undefined;
    }
  }
  // 2 bad ID, 5 HTML5 error, 100 removed/private, 101/150 embedding disabled.
  if (!message || typeof message !== 'object') return undefined;
  const m = message as { event?: unknown; id?: unknown };
  return m.event === 'onError' ? String(m.id ?? '') : undefined;
}
