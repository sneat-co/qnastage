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
} from '@sneat/extension-meetingus';
import { provideDailyRoomAdapter } from '@sneat/extension-meetingus/daily';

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
        <sneat-meeting-room
          [labels]="labels()"
          [requestEntry]="session.enter"
          [entryTimeoutMs]="65000"
          (back)="closed.emit()"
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
