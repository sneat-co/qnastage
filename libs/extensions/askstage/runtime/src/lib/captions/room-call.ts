import {
  computed,
  DestroyRef,
  inject,
  Injectable,
  signal,
  type Provider,
  type Signal,
} from '@angular/core';
import { SneatAuthStateService } from '@sneat/auth-core';
import { ErrorLogger, type IErrorLogger } from '@sneat/core';
import { distinctUntilChanged, map } from 'rxjs';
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

/**
 * Why camera and microphone are held off: an unconfirmed request
 * (withdrawal, leave), or the host took a guest off stage (offstage, N7).
 */
export type MediaHold = 'withdrawal' | 'leave' | 'offstage';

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
   * cannot turn them back on while it may still be unsaved. Holds belong to
   * one show and one signed-in person: opening another show's call-in or
   * room drops them (useShow), and so does a sign-out or another sign-in.
   */
  private readonly $holds = signal<{
    readonly code?: string;
    readonly reasons: ReadonlySet<MediaHold>;
  }>({ reasons: new Set() });
  readonly mediaHeld = computed(() => this.$holds().reasons.size > 0);
  /** What the room says while held, so a pressed toggle is never silent. */
  readonly mediaHeldNote = computed(() => {
    const reasons = this.$holds().reasons;
    if (!reasons.size) return undefined;
    if (reasons.has('withdrawal'))
      return 'Your camera and microphone stay off until your broadcast withdrawal is confirmed.';
    if (reasons.has('offstage'))
      return 'The host took you off stage: viewers no longer see or hear you. Your camera and microphone stay off until the host puts you back on stage.';
    return 'Your camera and microphone stay off until leaving the call-in turn is confirmed.';
  });

  constructor() {
    // A hold belongs to the person who asked: another user (or nobody)
    // signed in on this page never inherits it.
    const auth = inject(SneatAuthStateService, { optional: true });
    const sub = auth?.authUser
      .pipe(
        map((u) => u?.uid ?? ''),
        distinctUntilChanged(),
      )
      .subscribe((uid) => this.forHolder(uid));
    if (sub) inject(DestroyRef).onDestroy(() => sub.unsubscribe());
  }

  /** The signed-in person changed: their holds end with them. */
  private holder?: string;
  private forHolder(uid: string): void {
    const before = this.holder;
    this.holder = uid;
    if (before === undefined || before === uid) return;
    const h = this.$holds();
    this.$holds.set({ reasons: new Set() });
    if (h.reasons.size) this.$adapter()?.hold(false);
  }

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
   * throws: the request must still be sent. Each device is turned off on its
   * own, so a camera that throws cannot leave the microphone on.
   */
  mediaOff(): void {
    this.$adapter()?.mediaOff();
  }

  /**
   * The page now acts for this show: holds of any other show end (their
   * request belongs to a page the person left).
   */
  useShow(code: string): void {
    const h = this.$holds();
    if (h.code === code) return;
    this.$holds.set({ code, reasons: new Set() });
    if (h.reasons.size) this.$adapter()?.hold(false);
  }

  /**
   * mediaOff, and keeps them off until every hold of this show is released.
   * Never throws: the request it comes before must still be sent, and the
   * hold stays even when a device could not be turned off.
   */
  holdMediaOff(code: string, reason: MediaHold): void {
    this.useShow(code);
    this.$holds.update((h) => ({
      code,
      reasons: new Set(h.reasons).add(reason),
    }));
    this.$adapter()?.hold(true); // hold(true) turns both devices off
  }

  /**
   * Ends one hold of this show (another show's answer never ends it);
   * camera and microphone stay off until the person turns them on.
   */
  releaseMedia(code: string, reason: MediaHold): void {
    const h = this.$holds();
    if (h.code !== code || !h.reasons.has(reason)) return;
    const reasons = new Set(h.reasons);
    reasons.delete(reason);
    this.$holds.set({ code, reasons });
    if (!reasons.size) this.$adapter()?.hold(false);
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

  constructor(
    private readonly inner: MeetingMediaAdapter,
    private readonly logger?: IErrorLogger,
  ) {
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
    // While held the call starts with both devices off: they never come on
    // during the join only to be turned off after it.
    const held = this.held;
    await this.inner.join(
      held ? { ...request, startCameraOn: false, startMicOn: false } : request,
    );
    if (this.held) this.mediaOff();
  }

  /** While held, camera and microphone stay off whatever is asked. */
  hold(on: boolean): void {
    this.held = on;
    if (on) this.mediaOff();
  }

  /**
   * Camera and microphone off, each on its own: a dead or throwing call
   * object cannot skip the other device, and nothing here ever throws (the
   * withdraw or leave request it comes before must still be sent).
   */
  mediaOff(): void {
    try {
      this.inner.setCameraOn(false);
    } catch (e) {
      this.logFailure(e, 'askstage room: could not turn the camera off');
    }
    try {
      this.inner.setMicOn(false);
    } catch (e) {
      this.logFailure(e, 'askstage room: could not turn the microphone off');
    }
  }

  /** To the app's ErrorLogger when provided; never throws. */
  private logFailure(e: unknown, message: string): void {
    try {
      if (this.logger) this.logger.logError(e, message);
      else console.error(message, e);
    } catch {
      // Logging must not stop the other device or the request after it.
    }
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
          logger,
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
