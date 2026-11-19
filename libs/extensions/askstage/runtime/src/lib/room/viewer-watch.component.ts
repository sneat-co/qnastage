import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { SneatRoomAdmissionSource } from './room-admission-source';
import { createShowRoomEntry, NOT_A_VIEWER } from './show-room-entry';
import { ShowRoomPanelComponent } from './show-room-panel.component';

/**
 * The audience page's Watch card for a live show with no stream: the call is
 * the only place to see it, and only the viewers the host added may enter.
 * Entry: the show page, while the show is live and its stream mode is `none`.
 * Exit: Back to the show page (closes the room). A person who is not a viewer
 * is told "This show is only for invited viewers" by the room entry.
 * The viewer joins muted, camera off, and publishes nothing.
 */
@Component({
  selector: 'askstage-viewer-watch',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonCard,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    ShowRoomPanelComponent,
  ],
  template: `
    @if (open()) {
      <askstage-show-room-panel
        [requestEntry]="entry()"
        [viewOnly]="true"
        backLabel="Back to the show"
        description="You watch inside the call, muted and with your camera off."
        (closed)="open.set(false)"
      />
    } @else {
      <ion-card data-test="viewer-watch">
        <ion-item-divider color="light">
          <ion-label><h2>Watch</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          <ion-item>
            <ion-label class="ion-text-wrap" data-test="viewer-only">{{
              onlyViewers
            }}</ion-label>
          </ion-item>
          @if (signedIn()) {
            <ion-item>
              <ion-label class="ion-text-wrap"
                >If the host added you as a viewer, you can watch inside the
                call.</ion-label
              >
              <ion-button slot="end" data-test="watch" (click)="open.set(true)"
                >Watch</ion-button
              >
            </ion-item>
          } @else {
            <ion-item>
              <ion-label class="ion-text-wrap"
                >Sign in with the account the host added to watch.</ion-label
              >
            </ion-item>
          }
        </ion-list>
      </ion-card>
    }
  `,
})
export class ViewerWatchComponent {
  readonly code = input.required<string>();
  readonly signedIn = input(false);
  protected readonly onlyViewers = NOT_A_VIEWER;
  protected readonly open = signal(false);
  private readonly admission = inject(SneatRoomAdmissionSource);
  /** One entry per code: a different show remounts the room. */
  protected readonly entry = computed(() =>
    createShowRoomEntry(
      this.admission,
      this.code(),
      () => this.open() && this.signedIn(),
      { at: 0 },
      true,
    ),
  );
}
