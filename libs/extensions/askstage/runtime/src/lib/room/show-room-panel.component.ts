import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import {
  MEETING_ROOM_LABELS_EN,
  MeetingRoomComponent,
  type IMeetingRoomEntry,
} from '@sneat/ext-meeting';
import { provideDailyRoomAdapter } from '@sneat/ext-meeting/daily';

/** Dashboard → Open video room → explicit Join → Back to dashboard.
 * Mounting this panel never asks for a pass or accesses devices. The shared
 * room owns the real media adapter and destroys it on exit/unmount.
 */
@Component({
  selector: 'askstage-show-room-panel',
  imports: [IonButton, MeetingRoomComponent],
  providers: [provideDailyRoomAdapter()],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section aria-label="Video room">
      <ion-button fill="clear" (click)="closed.emit()">{{
        backLabel() ?? 'Back to dashboard'
      }}</ion-button>
      <p>{{ description() }}</p>
      @for (session of sessions(); track session) {
        @if (viewOnly()) {
          <!-- A viewer joins muted with the camera off; their token cannot send. -->
          <sneat-meeting-room
            data-test="viewer-room"
            [labels]="labels()"
            [requestEntry]="session.enter"
            [entryTimeoutMs]="65000"
            [startCameraOn]="false"
            [startMicOn]="false"
            (back)="closed.emit()"
          />
        } @else {
          <sneat-meeting-room
            [labels]="labels()"
            [requestEntry]="session.enter"
            [entryTimeoutMs]="65000"
            (back)="closed.emit()"
          />
        }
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
  /** A viewer: camera and microphone off, nothing published. */
  readonly viewOnly = input(false);
  readonly closed = output<void>();
  protected readonly labels = computed(() => {
    const label = this.backLabel();
    return label
      ? { ...MEETING_ROOM_LABELS_EN, backToSession: label }
      : MEETING_ROOM_LABELS_EN;
  });
  // A different identity/show callback remounts the room. It cannot inherit an old credential,
  // admission request, countdown, device preview or connected adapter.
  protected readonly sessions = computed(() => [
    { enter: this.requestEntry() },
  ]);
}
