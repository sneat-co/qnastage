import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnDestroy,
  output,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonNote } from '@ionic/angular/ion-note';
import { IonList } from '@ionic/angular/ion-list';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import type { PlannedShow } from '../planning/planning-api';
import {
  GoLiveRefused,
  UNKNOWN_VIDEO_START,
  VideoStartSource,
} from './video-start-source';

export interface VideoStartContext {
  readonly code: string;
  /** Rechecked immediately before dispatch and after every await. Not server authority. */
  readonly current: () => boolean;
}

/** Go live without streaming: both fields empty. Nobody outside the call will see the show. */
export function noVideoTarget(url: string, key: string): boolean {
  return !url && !key;
}

/**
 * A destination is valid when both fields are empty (no streaming) or both are
 * a good RTMP(S) URL and key. One field alone is not.
 */
export function validOptionalVideoTarget(url: string, key: string): boolean {
  return noVideoTarget(url, key) || validVideoTarget(url, key);
}

export function validVideoTarget(url: string, key: string): boolean {
  const size = (s: string) => new TextEncoder().encode(s).length;
  if (!key || size(key) > 512 || size(url) > 512) return false;
  try {
    const target = new URL(url);
    return ['rtmp:', 'rtmps:'].includes(target.protocol) && !!target.host;
  } catch {
    return false;
  }
}

// Invoked only for valid URLs. RTMP path and stream key retain case.
function endpointIdentity(url: string, key: string): string {
  const parsed = new URL(url);
  parsed.hostname = parsed.hostname.toLowerCase();
  return parsed.href.replace(/\/+$/, '') + '/' + key;
}

/** Parent remounts this volatile form on show, identity or access-generation changes. */
@Component({
  selector: 'askstage-video-start-panel',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonCard,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSpinner,
  ],
  template: `
    <ion-card>
      <ion-item-divider color="light"
        ><ion-label><h2>Video broadcast</h2></ion-label></ion-item-divider
      >
      <ion-list lines="none">
        <ion-item
          ><ion-label class="ion-text-wrap"
            >Joining the room does not start a broadcast. The organiser starts
            it separately.</ion-label
          ></ion-item
        >
        @if (!$show()) {
          <ion-item
            ><ion-button
              data-test="prepare-video"
              [disabled]="$busy()"
              (click)="prepare()"
              >Prepare video broadcast</ion-button
            ></ion-item
          >
        } @else {
          <ion-item
            ><ion-input
              data-test="stream-url"
              label="RTMP ingest URL"
              labelPlacement="stacked"
              type="url"
              autocomplete="off"
              [value]="$url()"
              [disabled]="$busy()"
              (ionInput)="$url.set($any($event).detail.value ?? '')"
          /></ion-item>
          <ion-item
            ><ion-input
              data-test="stream-key"
              label="Stream key"
              labelPlacement="stacked"
              type="password"
              autocomplete="off"
              [value]="$key()"
              [disabled]="$busy()"
              (ionInput)="$key.set($any($event).detail.value ?? '')"
          /></ion-item>
          @if ($second()) {
            <ion-item
              ><ion-input
                data-test="second-stream-url"
                label="Second RTMP ingest URL"
                labelPlacement="stacked"
                type="url"
                autocomplete="off"
                [value]="$secondURL()"
                [disabled]="$busy()"
                (ionInput)="$secondURL.set($any($event).detail.value ?? '')"
            /></ion-item>
            <ion-item
              ><ion-input
                data-test="second-stream-key"
                label="Second stream key"
                labelPlacement="stacked"
                type="password"
                autocomplete="off"
                [value]="$secondKey()"
                [disabled]="$busy()"
                (ionInput)="$secondKey.set($any($event).detail.value ?? '')"
            /></ion-item>
            <ion-item
              ><ion-button
                fill="clear"
                [disabled]="$busy()"
                (click)="removeSecond()"
                >Remove second destination</ion-button
              ></ion-item
            >
          } @else {
            <ion-item
              ><ion-button
                fill="clear"
                [disabled]="$busy()"
                (click)="addSecond()"
                >Add a second destination</ion-button
              ></ion-item
            >
            @if ($demoLimit()) {
              <ion-item color="warning" role="alert"
                ><ion-label
                  class="ion-text-wrap"
                  data-test="demo-destination-limit"
                  >Demos are limited to 1 destination</ion-label
                ></ion-item
              >
            }
          }
          <ion-item
            ><ion-label class="ion-text-wrap"
              >Starting sends the broadcast to the destinations you enter. These
              details are kept only while this form is open. If a previous
              attempt was uncertain, check each destination before trying
              again.</ion-label
            ></ion-item
          >
          <ion-item
            ><ion-button
              data-test="start-video"
              [disabled]="$busy() || !$validTarget()"
              (click)="start()"
              >{{
                $noStream()
                  ? 'Go live without streaming'
                  : 'Start video broadcast'
              }}</ion-button
            ></ion-item
          >
          @if ($noStream()) {
            <ion-item
              ><ion-note class="ion-text-wrap" data-test="no-stream-hint"
                >Nobody outside the call will see this show. Add a streaming
                destination above to broadcast it.</ion-note
              ></ion-item
            >
          }
        }
        @if ($show() && !$validTarget()) {
          <ion-item
            ><ion-label role="status"
              >To stream, enter a valid RTMP or RTMPS URL and key together for
              each distinct destination. To go live without streaming, leave
              them empty.</ion-label
            ></ion-item
          >
        }
        @if ($busy()) {
          <ion-item
            ><ion-spinner name="dots" /><ion-label
              >Checking the broadcast…</ion-label
            ></ion-item
          >
        }
        @if ($roomFirst()) {
          <ion-item
            ><ion-button
              data-test="open-room-first"
              (click)="openRoomRequested.emit()"
              >Open room</ion-button
            ></ion-item
          >
        }
        @if ($message()) {
          <ion-item
            ><ion-label
              class="ion-text-wrap"
              role="status"
              data-test="video-message"
              >{{ $message() }}</ion-label
            ></ion-item
          >
        }
        @if ($show() || $busy() || $message()) {
          <ion-item
            ><ion-button
              fill="clear"
              data-test="cancel-video"
              [disabled]="$sent()"
              (click)="cancel()"
              >Cancel video setup</ion-button
            ></ion-item
          >
        }
      </ion-list>
    </ion-card>
  `,
})
export class VideoStartPanelComponent implements OnDestroy {
  readonly context = input.required<VideoStartContext>();
  readonly attempted = output<void>();
  /** The host must open the demo room before going live: the dashboard opens it. */
  readonly openRoomRequested = output<void>();
  readonly $roomFirst = signal(false);
  private readonly source = inject(VideoStartSource);
  readonly $show = signal<PlannedShow | undefined>(undefined);
  readonly $url = signal('');
  readonly $key = signal('');
  readonly $second = signal(false);
  readonly $demoLimit = signal(false);
  readonly $secondURL = signal('');
  readonly $secondKey = signal('');
  readonly $busy = signal(false);
  readonly $sent = signal(false);
  /** No destination entered: the button goes live without streaming. */
  readonly $noStream = computed(
    () => noVideoTarget(this.$url(), this.$key()) && !this.$second(),
  );
  readonly $validTarget = computed(
    () =>
      validOptionalVideoTarget(this.$url(), this.$key()) &&
      (!this.$second() ||
        // A second destination needs a first one.
        (!noVideoTarget(this.$url(), this.$key()) &&
          validVideoTarget(this.$secondURL(), this.$secondKey()) &&
          endpointIdentity(this.$url(), this.$key()) !==
            endpointIdentity(this.$secondURL(), this.$secondKey()))),
  );
  readonly $message = signal('');
  private controller?: AbortController;
  private destroyed = false;

  private current(
    context: VideoStartContext,
    controller: AbortController,
  ): boolean {
    return (
      !this.destroyed &&
      this.context() === context &&
      context.current() &&
      this.controller === controller &&
      !controller.signal.aborted
    );
  }

  private eligible(show: PlannedShow, code: string): boolean {
    return (
      show?.code === code &&
      !!show.id &&
      !!show.spaceID &&
      show.level?.kind === 'video' &&
      (show.state === 'scheduled' || show.state === 'live')
    );
  }

  async prepare(): Promise<void> {
    const context = this.context();
    if (this.$busy() || !context.current()) return;
    this.cancel();
    const controller = (this.controller = new AbortController());
    this.$busy.set(true);
    try {
      const show = await this.source.resolve(context.code, controller.signal);
      if (!this.current(context, controller)) return;
      if (!this.eligible(show, context.code)) {
        this.$message.set(
          'Only a scheduled or live video show can use this setup.',
        );
        return;
      }
      this.$show.set(show);
    } catch {
      if (this.current(context, controller))
        this.$message.set(
          'We could not prepare this broadcast. Only the organiser can start it; check your access and connection.',
        );
    } finally {
      if (this.current(context, controller)) this.$busy.set(false);
    }
  }

  async start(): Promise<void> {
    const context = this.context();
    const selected = this.$show();
    if (!selected || this.$busy() || !context.current()) return;
    if (!this.$validTarget()) {
      this.$message.set(
        'To stream, enter a valid RTMP or RTMPS URL and key together for each distinct destination. To go live without streaming, leave them empty.',
      );
      return;
    }
    const controller = (this.controller = new AbortController());
    this.$busy.set(true);
    this.$message.set('');
    this.$roomFirst.set(false);
    const target = this.$noStream()
      ? undefined
      : { url: this.$url(), key: this.$key() };
    const secondTarget = this.$second()
      ? { url: this.$secondURL(), key: this.$secondKey() }
      : undefined;
    let sent = false;
    try {
      // Re-resolve current organiser access; the write still reauthorizes on the server.
      const show = await this.source.resolve(context.code, controller.signal);
      if (!this.current(context, controller)) return;
      if (
        !this.eligible(show, context.code) ||
        show.id !== selected.id ||
        show.spaceID !== selected.spaceID
      ) {
        this.clearTarget();
        this.$show.set(undefined);
        this.$message.set('The show changed. Prepare the broadcast again.');
        return;
      }
      sent = true;
      this.$sent.set(true);
      const result = await this.source.start(
        show,
        target,
        controller.signal,
        secondTarget,
      );
      if (!this.current(context, controller)) return;
      this.clearTarget();
      this.$show.set(undefined);
      this.$message.set(
        result?.id === show.id &&
          result.spaceID === show.spaceID &&
          result.code === show.code &&
          result.state === 'live'
          ? target
            ? 'The server accepted video Start. Check each streaming destination for the broadcast.'
            : 'The show is live in the call. Nothing is streamed out.'
          : UNKNOWN_VIDEO_START,
      );
    } catch (err) {
      this.$roomFirst.set(err instanceof GoLiveRefused && err.roomNotOpen);
      // Never display or log transport errors, even if a future source includes the body.
      // A refusal of ours (the demo's) carries fixed product text and is safe to show.
      if (this.current(context, controller)) {
        this.clearTarget();
        this.$show.set(undefined);
        this.$message.set(
          err instanceof GoLiveRefused
            ? err.message
            : sent
              ? UNKNOWN_VIDEO_START
              : 'Access could not be confirmed. Prepare the broadcast again.',
        );
      }
    } finally {
      if (this.current(context, controller)) {
        this.$busy.set(false);
        this.$sent.set(false);
        if (sent) this.attempted.emit();
      }
    }
  }

  addSecond(): void {
    if (this.$show()?.level.demo) {
      this.$demoLimit.set(true);
      return;
    }
    this.$second.set(true);
  }
  removeSecond(): void {
    this.$demoLimit.set(false);
    this.$second.set(false);
    this.$secondURL.set('');
    this.$secondKey.set('');
  }
  private clearTarget(): void {
    this.removeSecond();
    this.$url.set('');
    this.$key.set('');
  }
  cancel(): void {
    if (this.$sent() && !this.destroyed) return;
    this.controller?.abort();
    this.controller = undefined;
    this.clearTarget();
    this.$show.set(undefined);
    this.$message.set('');
    this.$busy.set(false);
    this.$sent.set(false);
  }
  ngOnDestroy(): void {
    this.destroyed = true;
    this.cancel();
  }
}
