import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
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
import { ViewerRoleSource } from './viewer-role-source';
import { SneatRoomAdmissionSource } from './room-admission-source';
import { createShowRoomEntry, NOT_A_VIEWER } from './show-room-entry';
import { ShowRoomPanelComponent } from './show-room-panel.component';

/**
 * The audience page's Watch card on a live show: a viewer the host added
 * (my_show_participation `viewer`) sees Watch, streamed or not; on a show with
 * no stream everyone else sees "This show is private".
 * Entry: the show page, while the show is live.
 * Exit: Back to the show page (closes the room). A person who is not a viewer
 * is told "This show is private" by the room entry.
 * The viewer joins muted, camera off, and publishes nothing.
 */
@Component({
  selector: 'qnastage-viewer-watch',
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
    @if (!viewer() && streamMode() !== 'none') {
      <!-- A streamed show for everyone else: nothing to watch here. -->
    } @else if (open()) {
      <qnastage-show-room-panel
        [requestEntry]="entry()"
        [showCode]="code()"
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
          @if (!viewer()) {
            <ion-item>
              <ion-label class="ion-text-wrap" data-test="viewer-only">{{
                onlyViewers
              }}</ion-label>
            </ion-item>
          }
          @if (viewer() && onAir() === false) {
            <ion-item data-test="starting-soon">
              <ion-label class="ion-text-wrap"
                ><h3>Starting soon</h3>
                <p>
                  Nobody is on air yet. The picture appears here as soon as
                  someone goes on air.
                </p></ion-label
              >
            </ion-item>
          }
          @if (viewer()) {
            <ion-item>
              <ion-label class="ion-text-wrap"
                >You are a viewer of this show. You watch inside the call, muted
                and with your camera off.</ion-label
              >
              <ion-button slot="end" data-test="watch" (click)="open.set(true)"
                >Watch</ion-button
              >
            </ion-item>
          } @else if (!signedIn()) {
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
  /**
   * Whether anyone is on air. `false` shows the "Starting soon" placeholder;
   * `undefined` (not known: no backend flag yet) shows nothing extra.
   */
  readonly onAir = input<boolean | undefined>(undefined);
  /** The live answer's stream mode: `none` is a private show. */
  readonly streamMode = input<'rtmp' | 'none' | undefined>(undefined);
  private readonly roles = inject(ViewerRoleSource);
  /** The signed-in caller holds the viewer role (my_show_participation). */
  protected readonly viewer = signal(false);
  protected readonly onlyViewers = NOT_A_VIEWER;
  protected readonly open = signal(false);
  private readonly admission = inject(SneatRoomAdmissionSource);
  constructor() {
    effect(() => {
      const code = this.code();
      const signedIn = this.signedIn();
      this.viewer.set(false);
      if (!signedIn) return;
      void this.roles.isViewer(code).then(
        (v) => {
          if (this.code() === code && this.signedIn()) this.viewer.set(v);
        },
        () => undefined,
      );
    });
  }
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
