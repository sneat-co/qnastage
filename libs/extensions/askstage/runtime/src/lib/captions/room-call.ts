import {
  computed,
  inject,
  Injectable,
  signal,
  type Provider,
  type Signal,
} from '@angular/core';
import { ErrorLogger } from '@sneat/core';
import {
  MEETING_MEDIA_ADAPTER_FACTORY,
  type IMeetingJoinRequest,
  type MeetingConnectionState,
  type MeetingDeviceKind,
  type MeetingMediaAdapter,
} from '@sneat/extension-meetingus-ui';
import {
  DailyRoomAdapter,
  type DailyApi,
  type DailyCallPort,
} from '@sneat/extension-meetingus-ui/daily';

/**
 * The part of a daily-js call object AskStage itself uses, beyond what the
 * room's adapter does: renaming the local person in the room (captions, A8)
 * and the live-streaming events the Studio status line reads (A15).
 */
export interface RoomCallPort {
  setUserName?(name: string, options?: { thisMeetingOnly?: boolean }): unknown;
  on(event: string, handler: (e: unknown) => void): unknown;
  off(event: string, handler: (e: unknown) => void): unknown;
}

/** Why camera and microphone are held off: an unconfirmed request. */
export type MediaHold = 'withdrawal' | 'leave';

/**
 * The page's current room call (one room per page). The room's own adapter
 * owns the call; this only lets AskStage rename the person, read stream
 * events, and reconnect the person with a fresh entry.
 */
@Injectable({ providedIn: 'root' })
export class RoomCallHub {
  private readonly $call = signal<RoomCallPort | undefined>(undefined);
  private readonly $adapter = signal<RejoinableAdapter | undefined>(undefined);
  readonly call: Signal<RoomCallPort | undefined> = this.$call.asReadonly();
  /** The person is in the call (joined). */
  readonly joined = computed(
    () => this.$adapter()?.connection().status === 'joined',
  );
  /** Increments on every join: a fresh entry (and token) each time. */
  readonly joins = computed(() => this.$adapter()?.joins() ?? 0);
  /**
   * When the current entry token arrived (epoch ms): the room's
   * MeetingEntryFlow stamps `issuedAt` when it receives the entry (the
   * AskStage and Meetingus entry answers carry no issue time), else the
   * join's local time. A rejoin request counts only when later; both are
   * compared as given, so client clock skew can shift that by the skew.
   */
  readonly joinedAt = computed(() => this.$adapter()?.joinedAt());
  /** The person's own name in the call: what their entry token carried. */
  readonly localName = computed(
    () =>
      this.$adapter()
        ?.participants()
        .find((p) => p.isLocal)?.displayName,
  );

  /**
   * Camera and microphone are held off (L68): set by a withdrawal or a
   * leave-stage until the server confirms it, so the person's own controls
   * cannot turn them back on while it may still be unsaved.
   */
  private readonly $holds = signal<ReadonlySet<MediaHold>>(new Set());
  readonly mediaHeld = computed(() => this.$holds().size > 0);

  attach(adapter: RejoinableAdapter): void {
    this.$adapter.set(adapter);
    if (this.mediaHeld()) adapter.hold(true);
  }
  detach(adapter: RejoinableAdapter): void {
    if (this.$adapter() === adapter) {
      this.$adapter.set(undefined);
      this.$call.set(undefined);
    }
  }
  setCall(call: RoomCallPort): void {
    this.$call.set(call);
  }

  /** Renames the person in the room's list (not the composed stream, F-S1). */
  rename(name: string): void {
    try {
      void this.$call()?.setUserName?.(name, { thisMeetingOnly: true });
    } catch {
      // A rename is cosmetic: the agreed line is on the next entry token.
    }
  }

  /**
   * Turns this person's camera and microphone off now, in the call, before
   * a request that takes them off the picture (L68, narrow first). Never
   * throws: the request must still be sent.
   */
  mediaOff(): void {
    const adapter = this.$adapter();
    if (!adapter) return;
    try {
      adapter.setCameraOn(false);
      adapter.setMicOn(false);
    } catch {
      // A call that is already gone sends nothing.
    }
  }

  /** mediaOff, and keeps them off until every hold is released. */
  holdMediaOff(reason: MediaHold): void {
    this.$holds.update((h) => new Set(h).add(reason));
    this.$adapter()?.hold(true);
    this.mediaOff();
  }

  /** Ends one hold; camera and microphone stay off until the person turns them on. */
  releaseMedia(reason: MediaHold): void {
    if (!this.$holds().has(reason)) return;
    this.$holds.update((h) => {
      const next = new Set(h);
      next.delete(reason);
      return next;
    });
    if (!this.mediaHeld()) this.$adapter()?.hold(false);
  }

  /** Reconnects only this person with a fresh entry (Apply now). */
  rejoin(): Promise<boolean> {
    return this.$adapter()?.rejoin() ?? Promise.resolve(false);
  }
}

/** Wraps daily-js so every new call object is handed to the hub. */
export function capturingDaily(api: DailyApi, hub: RoomCallHub): DailyApi {
  return {
    createCallObject: (options) => {
      const call: DailyCallPort = api.createCallObject(options);
      hub.setCall(call as unknown as RoomCallPort);
      return call;
    },
    supportedBrowser: () => api.supportedBrowser(),
    getCallInstance: () => api.getCallInstance(),
  };
}

/**
 * The room's adapter with one addition: `rejoin()` reconnects the person in
 * the call. It reports the call lost to an expired entry, which the room
 * answers the way it always does for a lost call: a fresh entry (a new token
 * carrying the agreed caption) and a new join, with no exit and no kick.
 */
export class RejoinableAdapter implements MeetingMediaAdapter {
  private readonly lost = signal<MeetingConnectionState | undefined>(undefined);
  private readonly joinCount = signal(0);
  private readonly issuedAt = signal<number | undefined>(undefined);
  private leaving?: Promise<void>;
  private held = false;
  readonly connection = computed<MeetingConnectionState>(
    () => this.lost() ?? this.inner.connection(),
  );
  readonly joins = this.joinCount.asReadonly();
  /** The current entry credential's issue time (epoch ms). */
  readonly joinedAt = this.issuedAt.asReadonly();
  readonly participants;
  readonly cameraOn;
  readonly micOn;
  readonly devices;
  readonly drawsParticipantNames;
  readonly drawsOwnControls;
  readonly connectionQuality;

  constructor(private readonly inner: MeetingMediaAdapter) {
    this.participants = inner.participants;
    this.cameraOn = inner.cameraOn;
    this.micOn = inner.micOn;
    this.devices = inner.devices;
    this.drawsParticipantNames = inner.drawsParticipantNames;
    this.drawsOwnControls = inner.drawsOwnControls;
    this.connectionQuality = inner.connectionQuality;
    if (inner.focusParticipant)
      this.focusParticipant = (alias) => inner.focusParticipant?.(alias);
    if (inner.preview)
      this.preview = (container, signal) =>
        inner.preview?.(container, signal) ?? Promise.resolve();
  }

  focusParticipant?: (alias: string | undefined) => void;
  preview?: (container: HTMLElement, signal: AbortSignal) => Promise<void>;

  async join(request: IMeetingJoinRequest): Promise<void> {
    await this.leaving;
    this.lost.set(undefined);
    this.issuedAt.set(request.credentialIssuedAt ?? Date.now());
    this.joinCount.update((n) => n + 1);
    await this.inner.join(request);
    if (this.held) this.off();
  }

  /** While held, camera and microphone stay off whatever is asked. */
  hold(on: boolean): void {
    this.held = on;
    if (on) this.off();
  }

  private off(): void {
    this.inner.setCameraOn(false);
    this.inner.setMicOn(false);
  }

  /** Only while joined; answers whether a reconnect started. */
  async rejoin(): Promise<boolean> {
    if (this.connection().status !== 'joined') return false;
    this.lost.set({
      status: 'failed',
      reason: 'entry-expired',
      retryable: true,
    });
    this.leaving = this.inner.leave().catch(() => undefined);
    await this.leaving;
    return true;
  }

  leave(): Promise<void> {
    this.lost.set(undefined);
    return this.inner.leave();
  }
  destroy(): void {
    this.inner.destroy();
  }
  setCameraOn(on: boolean): void {
    this.inner.setCameraOn(on && !this.held);
  }
  setMicOn(on: boolean): void {
    this.inner.setMicOn(on && !this.held);
  }
  selectDevice(kind: MeetingDeviceKind, id: string): void {
    this.inner.selectDevice(kind, id);
  }
}

const loadDaily = (): Promise<DailyApi> =>
  import('@daily-co/daily-js').then((m) => m.default as unknown as DailyApi);

/**
 * The room's Daily adapter for AskStage pages: each mounted room gets its
 * own, registered with the page's RoomCallHub while it lives. Errors go to
 * the app's ErrorLogger when one is provided (as provideDailyRoomAdapter).
 */
export function provideAskstageDailyRoom(
  load: () => Promise<DailyApi> = loadDaily,
): Provider {
  return {
    provide: MEETING_MEDIA_ADAPTER_FACTORY,
    useFactory: () => {
      const hub = inject(RoomCallHub);
      const logger = inject(ErrorLogger, { optional: true }) ?? undefined;
      return () => {
        const adapter = new RejoinableAdapter(
          new DailyRoomAdapter({
            load: () => load().then((api) => capturingDaily(api, hub)),
            logger,
          }),
        );
        const destroy = adapter.destroy.bind(adapter);
        adapter.destroy = () => {
          hub.detach(adapter);
          destroy();
        };
        hub.attach(adapter);
        return adapter;
      };
    },
  };
}
