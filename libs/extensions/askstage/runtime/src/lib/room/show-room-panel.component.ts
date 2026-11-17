import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import {
  MEETING_ROOM_LABELS_EN,
  MeetingRoomComponent,
} from '@sneat/ext-meeting';
import { provideDailyRoomAdapter } from '@sneat/ext-meeting/daily';
import { SneatRoomAdmissionSource } from './room-admission-source';
import { createShowRoomEntry } from './show-room-entry';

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
      <ion-button fill="clear" (click)="closed.emit()"
        >Back to dashboard</ion-button
      >
      <p>Join this show's video room. Joining does not start a broadcast.</p>
      @for (session of sessions(); track session) {
        <sneat-meeting-room
          [labels]="labels"
          [requestEntry]="session.enter"
          [entryTimeoutMs]="65000"
          (back)="closed.emit()"
        />
      }
    </section>
  `,
})
export class ShowRoomPanelComponent {
  readonly code = input.required<string>();
  readonly closed = output<void>();
  protected readonly labels = MEETING_ROOM_LABELS_EN;
  private readonly source = inject(SneatRoomAdmissionSource);
  // A different code remounts the room. It cannot inherit an old credential,
  // admission request, countdown, device preview or connected adapter.
  protected readonly sessions = computed(() => [
    { enter: createShowRoomEntry(this.source, this.code()) },
  ]);
}
