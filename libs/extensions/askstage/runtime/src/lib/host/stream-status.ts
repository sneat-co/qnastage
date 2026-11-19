// B3: Studio's destination status line, from Daily's `live-streaming-*`
// events (architecture.md §8, "Observability"). Daily sends them to everyone
// in the call, so Studio hears them while the host's video room is open here;
// nothing is stored. Only fixed texts are shown: Daily's error message may
// name a destination host, and the stream key never leaves the server.
//
// The seam is meetingus's own `load` option (DailyRoomAdapterOptions): the
// call object daily-js creates is tapped before the room adapter uses it, so
// no meetingus change is needed.

import {
  type FactoryProvider,
  Injectable,
  type Provider,
  computed,
  inject,
  signal,
} from '@angular/core';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import {
  type DailyApi,
  type DailyCallPort,
  provideDailyRoomAdapter,
} from '@sneat/extension-meetingus-ui/daily';

export type StreamStatusKind =
  'live' | 'interrupted' | 'warning' | 'error' | 'stopped';

export interface StreamStatus {
  readonly kind: StreamStatusKind;
  /** When it was heard (ms since the epoch). */
  readonly at: number;
}

/** The Daily events the status line follows. */
export const LIVE_STREAMING_EVENTS = [
  'live-streaming-started',
  'live-streaming-updated',
  'live-streaming-stopped',
  'live-streaming-error',
  'live-streaming-warning',
] as const;

export const STREAM_STATUS_TEXT: Readonly<Record<StreamStatusKind, string>> = {
  live: 'Streaming to your destinations.',
  interrupted:
    'A destination is interrupted. Daily keeps trying; check it on YouTube or Twitch.',
  warning:
    'A destination reported a problem. The stream continues; check each destination.',
  error: 'The stream to your destinations failed. Check each destination.',
  stopped: 'Streaming to your destinations stopped.',
};

/** The status one Daily event means, or undefined for an event it ignores. */
export function streamStatusOf(
  event: string,
  payload: unknown,
): StreamStatusKind | undefined {
  switch (event) {
    case 'live-streaming-started':
      return 'live';
    case 'live-streaming-updated':
      return (payload as { state?: unknown } | undefined)?.state ===
        'interrupted'
        ? 'interrupted'
        : 'live';
    case 'live-streaming-warning':
      return 'warning';
    case 'live-streaming-error':
      return 'error';
    case 'live-streaming-stopped':
      return 'stopped';
    default:
      return undefined;
  }
}

/**
 * The latest destination status heard from one Studio page's video room.
 * Provided by the Studio page (never root), so a room opened elsewhere (the
 * show page's viewer, guest or caller rooms) is never observed and another
 * show's page starts empty.
 */
@Injectable()
export class LiveStreamStatus {
  private readonly now: () => number = Date.now;
  /** Each streaming instance's latest status (landscape, 9:16 vertical). */
  private readonly byInstance = signal<ReadonlyMap<string, StreamStatusKind>>(
    new Map(),
  );
  private readonly at = signal(0);
  /**
   * One line for all instances, the worst first: a stopped vertical feed
   * never hides a live landscape one, and a healthy instance never hides
   * another's error.
   */
  readonly $status = computed<StreamStatus | undefined>(() => {
    const kinds = new Set(this.byInstance().values());
    const kind = WORST_FIRST.find((k) => kinds.has(k));
    return kind && { kind, at: this.at() };
  });

  /** Another show: nothing heard yet. */
  reset(): void {
    this.byInstance.set(new Map());
  }

  /**
   * Follows one call's live-streaming events; the call's own off/destroy
   * ends it. A new call (the room opened again) starts empty. Status is kept
   * per instance (landscape, 9:16) and, for `updated`, per destination of an
   * instance, so one destination's recovery never hides its sibling's
   * interruption. A start, stop or error of an instance replaces all of its
   * destinations; a start also forgets instances that have stopped or failed
   * (a retry may get a new instance ID).
   */
  observe(call: Pick<DailyCallPort, 'on'>): void {
    this.reset();
    for (const event of LIVE_STREAMING_EVENTS)
      call.on(
        event as never,
        ((payload: unknown) => {
          const kind = streamStatusOf(event, payload);
          if (!kind) return;
          const p = payload as
            | { instanceId?: unknown; endpoint?: { endpointId?: unknown } }
            | undefined;
          const instance =
            typeof p?.instanceId === 'string' ? p.instanceId : '';
          const endpoint = p?.endpoint?.endpointId;
          this.byInstance.update((m) => {
            const next = new Map(m);
            if (
              event === 'live-streaming-updated' &&
              typeof endpoint === 'string'
            ) {
              next.set(`${instance}#${endpoint}`, kind);
              return next;
            }
            for (const key of m.keys())
              if (key.startsWith(`${instance}#`)) next.delete(key);
            if (event === 'live-streaming-started')
              for (const [key, k] of m)
                if (k === 'stopped' || k === 'error') next.delete(key);
            next.set(instance, kind);
            return next;
          });
          this.at.set(this.now());
        }) as never,
      );
  }
}

/** Worst first: what the one status line shows when instances differ. */
const WORST_FIRST: readonly StreamStatusKind[] = [
  'error',
  'interrupted',
  'warning',
  'live',
  'stopped',
];

/** daily-js, with every call object it creates observed by `status`. */
export function observedDailyLoad(
  status: LiveStreamStatus,
  load: () => Promise<DailyApi> = () =>
    import('@daily-co/daily-js').then((m) => m.default as unknown as DailyApi),
): () => Promise<DailyApi> {
  return async () => {
    const daily = await load();
    return {
      supportedBrowser: () => daily.supportedBrowser(),
      getCallInstance: () => daily.getCallInstance(),
      createCallObject: (options) => {
        const call = daily.createCallObject(options);
        status.observe(call);
        return call;
      },
    };
  };
}

/** provideDailyRoomAdapter(), with the call observed when a Studio page provides LiveStreamStatus. */
export function provideObservedDailyRoomAdapter(): Provider {
  return {
    provide: MEETING_MEDIA_ADAPTER_FACTORY,
    useFactory: () => {
      // meetingus's own factory (it adds the app's ErrorLogger), given a load
      // that observes the call; run here, in this injection context.
      const status = inject(LiveStreamStatus, { optional: true });
      const daily = provideDailyRoomAdapter(
        status ? { load: observedDailyLoad(status) } : {},
      ) as FactoryProvider;
      return daily.useFactory();
    },
  };
}
