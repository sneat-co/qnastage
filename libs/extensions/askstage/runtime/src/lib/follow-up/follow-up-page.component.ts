import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { distinctUntilChanged, merge, scan } from 'rxjs';
import { RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { IonTitle } from '@ionic/angular/ion-title';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpBoardComponent } from './follow-up-board.component';

@Component({
  selector: 'askstage-follow-up-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonHeader,
    IonContent,
    IonToolbar,
    IonTitle,
    FollowUpBoardComponent,
  ],
  template: `
    <ion-header
      ><ion-toolbar color="light"
        ><ion-title>Private follow-up</ion-title></ion-toolbar
      ></ion-header
    >
    <ion-content
      ><main class="page">
        <a [routerLink]="['/show', code()]">Back to show</a>
        @for (actor of actors(); track actor) {
          <askstage-follow-up-board
            [code]="actor.code"
            [sameActor]="actor.sameActor"
          />
        }</main
    ></ion-content>
  `,
  styles: [
    '.page{max-width:48rem;margin:auto;padding:1rem clamp(1rem,4vw,2rem) 4rem}.page>a{display:inline-block;margin-block:.4rem 1.4rem}',
  ],
})
export class FollowUpPageComponent {
  readonly code = input.required<string>();
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);
  private readonly signed = toSignal(this.viewer.signedIn);
  private readonly uid = toSignal(this.viewer.userID);
  private readonly active = signal(true);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly generation = toSignal(
    merge(
      this.viewer.signedIn.pipe(distinctUntilChanged()),
      this.viewer.userID.pipe(distinctUntilChanged()),
    ).pipe(scan((n) => n + 1, 0)),
    { initialValue: 0 },
  );
  protected readonly actors = computed(() => {
    const generation = this.generation(),
      uid = this.uid(),
      code = this.code();
    return this.active() && this.signed() && uid
      ? [
          {
            code,
            sameActor: () =>
              this.generation() === generation &&
              this.signed() === true &&
              this.uid() === uid,
          },
        ]
      : [];
  });
  ionViewWillLeave() {
    this.active.set(false);
    // Ionic can detach a cached page before it delivers this event.
    this.changeDetector.detectChanges();
  }
  ionViewWillEnter() {
    this.active.set(true);
  }
}
