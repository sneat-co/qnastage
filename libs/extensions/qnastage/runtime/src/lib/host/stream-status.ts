// The Studio destination status line (A15, B3): drawn from the host's own
// call client. daily-js tells every participant `live-streaming-started`,
// `-updated` (connected | interrupted, per destination), `-error` (the stream
// failed) and `-stopped`, each with the stream instance ID; a warning comes
// as `nonfatal-error` with type `live-streaming-warning` (daily-js 0.94 has
// no event of that name) and the failing endpoints. The
// host board names which instance is landscape and which vertical. Only an
// endpoint's host:port is ever kept: an RTMP URL can carry the stream key.

export type DestinationState =
  'started' | 'connected' | 'interrupted' | 'warning' | 'error' | 'stopped';

export interface StreamInstanceIDs {
  readonly landscape: string;
  readonly portrait?: string;
}

export interface DestinationLine {
  readonly orientation: 'landscape' | 'portrait';
  readonly state: DestinationState;
  /** A warning's failing endpoints, host:port only. */
  readonly endpoints?: readonly string[];
  /**
   * Each destination's last update, so one interrupted destination is not
   * hidden by its sibling reporting connected. Keyed by RTMP host:port only.
   */
  readonly destinations?: Readonly<Record<string, 'connected' | 'interrupted'>>;
}

export type DestinationLines = Readonly<
  Partial<Record<'landscape' | 'portrait', DestinationLine>>
>;

export const STREAM_EVENTS = [
  'live-streaming-started',
  'live-streaming-updated',
  'live-streaming-error',
  'live-streaming-stopped',
  'nonfatal-error',
] as const;

/** host:port of an RTMP(S) URL; nothing for anything else. */
export function endpointHost(url: unknown): string | undefined {
  if (typeof url !== 'string') return undefined;
  try {
    const u = new URL(url);
    return ['rtmp:', 'rtmps:'].includes(u.protocol) && u.host
      ? u.host
      : undefined;
  } catch {
    return undefined;
  }
}

interface StreamEvent {
  readonly action?: string;
  readonly type?: string;
  readonly instanceId?: string;
  readonly state?: string;
  readonly endpoint?: { readonly endpoint?: unknown };
  readonly details?: {
    readonly instanceId?: string;
    readonly endpoints?: unknown;
  };
}

/** The lines after one event; an event for another instance changes nothing. */
export function nextLines(
  lines: DestinationLines,
  ids: StreamInstanceIDs | undefined,
  type: string,
  raw: unknown,
): DestinationLines {
  const e = (raw ?? {}) as StreamEvent;
  const warning =
    type === 'nonfatal-error' && e.type === 'live-streaming-warning';
  if (type === 'nonfatal-error' && !warning) return lines;
  const id = e.instanceId ?? e.details?.instanceId;
  const orientation =
    id && id === ids?.landscape
      ? 'landscape'
      : id && id === ids?.portrait
        ? 'portrait'
        : // A warning without an instance belongs to the only stream.
          warning && !id && ids && !ids.portrait
          ? 'landscape'
          : undefined;
  if (!orientation) return lines;
  let line: DestinationLine | undefined;
  switch (type) {
    case 'live-streaming-started':
      line = { orientation, state: 'started' };
      break;
    case 'live-streaming-updated': {
      const state = e.state;
      if (state !== 'connected' && state !== 'interrupted') break;
      const host = endpointHost(e.endpoint?.endpoint);
      const prior = lines[orientation];
      const destinations: DestinationLine['destinations'] = host
        ? { ...prior?.destinations, [host]: state }
        : prior?.destinations;
      const endpoints = prior?.endpoints?.filter(
        (endpoint) => endpoint !== host || state !== 'connected',
      );
      const interrupted =
        state === 'interrupted' ||
        Object.values(destinations ?? {}).includes('interrupted');
      line = {
        orientation,
        state: interrupted
          ? 'interrupted'
          : endpoints?.length
            ? 'warning'
            : 'connected',
        ...(destinations ? { destinations } : {}),
        ...(endpoints?.length ? { endpoints } : {}),
      };
      break;
    }
    case 'nonfatal-error': {
      const reported = Array.isArray(e.details?.endpoints)
        ? e.details.endpoints.map(endpointHost).filter((h): h is string => !!h)
        : [];
      const endpoints = [
        ...new Set([...(lines[orientation]?.endpoints ?? []), ...reported]),
      ];
      const destinations = lines[orientation]?.destinations;
      // The destinations' last updates stay: a sibling's later "connected"
      // must not hide one still interrupted.
      line = destinations
        ? { orientation, state: 'warning', endpoints, destinations }
        : { orientation, state: 'warning', endpoints };
      break;
    }
    case 'live-streaming-error':
      line = { orientation, state: 'error' };
      break;
    case 'live-streaming-stopped':
      line = { orientation, state: 'stopped' };
      break;
  }
  return line ? { ...lines, [orientation]: line } : lines;
}

export const STATE_TEXT: Record<DestinationState, string> = {
  started: 'starting',
  connected: 'live',
  interrupted: 'interrupted, reconnecting',
  warning: 'a destination failed',
  error: 'the stream failed',
  stopped: 'stopped',
};

/** "Landscape: live" / "Vertical: a destination failed (a.rtmp.youtube.com:1935)". */
export function lineText(line: DestinationLine): string {
  const name = line.orientation === 'landscape' ? 'Landscape' : 'Vertical';
  const where = line.endpoints?.length ? ` (${line.endpoints.join(', ')})` : '';
  return `${name}: ${STATE_TEXT[line.state]}${where}`;
}

/** Ingest hosts reported by the current provider instance and their last status. */
export function endpointStatuses(line: DestinationLine): ReadonlyArray<{
  readonly host: string;
  readonly state: 'connected' | 'interrupted' | 'warning';
}> {
  const warnings = new Set(line.endpoints);
  return [...new Set([...Object.keys(line.destinations ?? {}), ...warnings])]
    .sort()
    .map((host) => ({
      host,
      state: warnings.has(host)
        ? 'warning'
        : (line.destinations?.[host] ?? 'warning'),
    }));
}
