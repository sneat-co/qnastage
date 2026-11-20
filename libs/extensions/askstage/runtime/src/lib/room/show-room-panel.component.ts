import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import {
  MEETING_ROOM_LABELS_EN,
  MeetingRoomComponent,
  type IMeetingRoomEntry,
} from '@sneat/extension-meetingus-ui';
import { CaptionRejoinComponent } from '../captions/caption-rejoin.component';
import { provideAskstageDailyRoom, RoomCallHub } from '../captions/room-call';

/** Dashboard → Open video room → explicit Join → Back to dashboard.
 * Mounting this panel never asks for a pass or accesses devices. The shared
 * room owns the real media adapter and destroys it on exit/unmount.
 */
@Component({
  selector: 'askstage-show-room-panel',
  imports: [
    CaptionRejoinComponent,
    IonButton,
    MeetingRoomComponent,
    RouterLink,
  ],
  providers: [provideAskstageDailyRoom()],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section aria-label="Video room">
      <ion-button fill="clear" (click)="closed.emit()">{{
        backLabel() ?? 'Back to dashboard'
      }}</ion-button>
      <p>{{ description() }}</p>
      @if (planDemoLink()) {
        <a
          data-test="plan-demo"
          routerLink="/studio/show/new"
          [queryParams]="{ level: 'demo' }"
          >Plan a new demo</a
        >
      }
      @if (media.mediaHeldNote(); as note) {
        <!-- L68: while a request is unconfirmed the camera and microphone
             toggles do nothing; say so instead of failing silently. -->
        <p role="status" data-test="media-held" class="media-held">
          {{ note }}
        </p>
      }
      @if ($reconnecting()) {
        <p role="status" data-test="room-reconnecting" class="reconnecting">
          Reconnecting… Your place was changed; press Join to come back in.
        </p>
      }
      @if (captionCode(); as code) {
        <askstage-caption-rejoin [code]="code" />
      }
      @for (session of sessions(); track session) {
        <!-- A viewer joins view-only (@sneat/extension-meetingus-ui 0.3.0): no camera, no microphone, nothing published. -->
        <sneat-meeting-room
          [attr.data-test]="viewOnly() ? 'viewer-room' : null"
          [labels]="labels()"
          [requestEntry]="session.enter"
          [entryTimeoutMs]="65000"
          [viewOnly]="viewOnly()"
          (back)="closed.emit()"
          (entered)="$reconnecting.set(false)"
          (exited)="onExited($event.cause)"
        />
      }
    </section>
  `,
})
export class ShowRoomPanelComponent {
  readonly requestEntry =
    input.required<(signal: AbortSignal) => Promise<IMeetingRoomEntry>>();
  readonly backLabel = input<string>();
  readonly description = input(
    "Join this show's video room. Joining does not start a broadcast.",
  );
  /**
   * The show this room belongs to. Camera and microphone holds of any other
   * show end when it mounts (RoomCallHub.useShow), so a hold never leaks
   * into another show's room.
   */
  readonly showCode = input.required<string>();
  /** The show's code, for a participant whose caption may change mid-call (A8). */
  readonly captionCode = input<string>();
  /** A viewer: camera and microphone off, nothing published. */
  readonly viewOnly = input(false);
  /** A demo host: offer to plan a new demo (the room can be refused when no free slot is left). */
  readonly planDemoLink = input(false);
  readonly closed = output<void>();
  protected readonly media = inject(RoomCallHub);
  protected readonly labels = computed(() => {
    const label = this.backLabel();
    return label
      ? { ...MEETING_ROOM_LABELS_EN, backToSession: label }
      : MEETING_ROOM_LABELS_EN;
  });
  // A different identity/show callback remounts the room. It cannot inherit an old credential,
  // admission request, countdown, device preview or connected adapter.
  protected readonly $generation = signal(0);
  /** A viewer was put out of the call (their permissions changed). */
  protected readonly $reconnecting = signal(false);
  protected readonly sessions = computed(() => [
    { enter: this.requestEntry(), generation: this.$generation() },
  ]);

  constructor() {
    effect(() => {
      const code = this.showCode();
      untracked(() => this.media.useShow(code));
    });
  }

  /**
   * The room ejects a viewer to apply new permissions; the provider reports it
   * as `ended-for-you`. Never a silent drop: say "Reconnecting…" and mount a
   * fresh room, which asks for a fresh entry (never the old credential).
   */
  protected onExited(cause: string): void {
    if (!this.viewOnly() || cause !== 'ended-for-you') return;
    this.$reconnecting.set(true);
    this.$generation.update((n) => n + 1);
  }
}
