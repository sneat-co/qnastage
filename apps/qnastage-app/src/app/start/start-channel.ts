// /start's channel field: a YouTube or Twitch channel link or @handle, read
// in the browser for the live preview. There is no public lookup of an
// arbitrary channel (videostreaming's claim_channel asks YouTube, signed in
// only), so the preview shows what was parsed: platform, handle, link. The
// server parses YouTube again (facade4videostreaming ParseChannelLocator);
// this mirrors it so the user sees early what it will accept. Twitch reuses
// the stream player's login parser.

import { twitchChannelFrom } from '@sneat/extension-qnastage';

export type StartPlatform = 'youtube' | 'twitch';

export interface StartChannel {
  readonly platform: StartPlatform;
  /** What the show records: "@handle" (YouTube), the login (Twitch) or a UC… ID. */
  readonly handle: string;
  /** What claim_channel takes (YouTube): a UC… ID, an @handle or a channel URL. */
  readonly locator: string;
  /** The channel's public page, for the preview. */
  readonly url: string;
}

export type StartChannelParse =
  | { readonly channel: StartChannel; readonly problem?: undefined }
  | { readonly channel?: undefined; readonly problem: string };

/** facade4videostreaming: 3 to 30 letters, digits, ".", "_" or "-". */
const YOUTUBE_HANDLE = /^[A-Za-z0-9._-]{3,30}$/;
const YOUTUBE_ID = /^UC[A-Za-z0-9_-]{22}$/;

const YOUTUBE_HOSTS = new Set([
  'youtube.com',
  'www.youtube.com',
  'm.youtube.com',
]);
const TWITCH_HOSTS = new Set(['twitch.tv', 'www.twitch.tv', 'm.twitch.tv']);

export const START_CHANNEL_HINT =
  'Paste your channel link, e.g. youtube.com/@yourname or twitch.tv/yourname.';

function youtube(handleOrID: string): StartChannelParse {
  if (YOUTUBE_ID.test(handleOrID)) {
    return {
      channel: {
        platform: 'youtube',
        handle: handleOrID,
        locator: handleOrID,
        url: `https://www.youtube.com/channel/${handleOrID}`,
      },
    };
  }
  const bare = handleOrID.replace(/^@/, '');
  if (!YOUTUBE_HANDLE.test(bare))
    return {
      problem:
        'A YouTube handle is 3 to 30 letters, digits, dots, dashes or underscores.',
    };
  return {
    channel: {
      platform: 'youtube',
      handle: `@${bare}`,
      locator: `@${bare}`,
      url: `https://www.youtube.com/@${bare}`,
    },
  };
}

function twitch(input: string): StartChannelParse {
  const login = twitchChannelFrom(input);
  if (!login)
    return {
      problem:
        'A Twitch channel name is 4 to 25 letters, digits or underscores.',
    };
  return {
    channel: {
      platform: 'twitch',
      handle: login,
      locator: login,
      url: `https://www.twitch.tv/${login}`,
    },
  };
}

/**
 * Reads a pasted link or handle. A link names its own platform; a bare
 * handle belongs to `platform` (the field's YouTube/Twitch choice).
 * Empty input is neither a channel nor a problem: undefined.
 */
export function parseStartChannel(
  raw: string,
  platform: StartPlatform,
): StartChannelParse | undefined {
  const s = raw.trim();
  if (!s) return undefined;
  const looksLikeURL =
    /^(?:https?:\/\/)?(?:[a-z0-9-]+\.)*(?:youtube\.com|twitch\.tv)(?:[/?#]|$)/i.test(
      s,
    );
  if (!looksLikeURL) {
    if (/[\s/?#:]/.test(s)) return { problem: START_CHANNEL_HINT };
    return platform === 'twitch' ? twitch(s) : youtube(s);
  }
  let url: URL;
  try {
    url = new URL(/^https?:\/\//i.test(s) ? s : `https://${s}`);
  } catch {
    return { problem: START_CHANNEL_HINT };
  }
  const host = url.hostname.toLowerCase();
  const parts = url.pathname.split('/').filter(Boolean);
  if (TWITCH_HOSTS.has(host)) {
    return parts.length
      ? twitch(`twitch.tv/${parts[0]}`)
      : { problem: START_CHANNEL_HINT };
  }
  if (!YOUTUBE_HOSTS.has(host)) return { problem: START_CHANNEL_HINT };
  if (parts[0]?.startsWith('@')) {
    let handle: string;
    try {
      handle = decodeURIComponent(parts[0]);
    } catch {
      return { problem: START_CHANNEL_HINT }; // a stray "%" (Neon review)
    }
    return youtube(handle);
  }
  if (parts[0] === 'channel' && parts[1] && YOUTUBE_ID.test(parts[1]))
    return youtube(parts[1]);
  // Legacy /c/name is usually the handle (the server reads it so too).
  if (parts[0] === 'c' && parts[1]) return youtube(parts[1]);
  return {
    problem:
      'Use the channel’s own link: youtube.com/@yourname or youtube.com/channel/UC…',
  };
}

/** The platform's display name. */
export function platformName(platform: StartPlatform): string {
  return platform === 'twitch' ? 'Twitch' : 'YouTube';
}
