// The Studio destination status line (A15): drawn from the host's own call
// client. daily-js tells every participant `live-streaming-started`,
// `-updated` (connected | interrupted), `-warning` (nonfatal-error, with the
// failing endpoints), `-error` (the stream failed) and `-stopped`, each with
// the stream instance ID; the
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
}

export type DestinationLines = Readonly<
  Partial<Record<'landscape' | 'portrait', DestinationLine>>
>;

export const STREAM_EVENTS = [
  'live-streaming-started',
  'live-streaming-updated',
  'live-streaming-warning',
  'live-streaming-error',
  'live-streaming-stopped',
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
  readonly instanceId?: string;
  readonly state?: string;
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
  const id = e.instanceId ?? e.details?.instanceId;
  const orientation =
    id && id === ids?.landscape
      ? 'landscape'
      : id && id === ids?.portrait
        ? 'portrait'
        : undefined;
  if (!orientation) return lines;
  let line: DestinationLine | undefined;
  switch (type) {
    case 'live-streaming-started':
      line = { orientation, state: 'started' };
      break;
    case 'live-streaming-updated':
      if (e.state === 'connected' || e.state === 'interrupted')
        line = { orientation, state: e.state };
      break;
    case 'live-streaming-warning': {
      const endpoints = (
        Array.isArray(e.details?.endpoints) ? e.details.endpoints : []
      )
        .map(endpointHost)
        .filter((h): h is string => !!h);
      line = { orientation, state: 'warning', endpoints };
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

const STATE_TEXT: Record<DestinationState, string> = {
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
