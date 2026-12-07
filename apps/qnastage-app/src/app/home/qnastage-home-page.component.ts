import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { landingRootHref } from '../landing-root-href';
import { RenewalNoticesComponent } from './renewal-notices.component';
import { RouterLink } from '@angular/router';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  ShowCodeEntryComponent,
  showCodeFrom,
} from '@sneat/extension-qnastage';

/** Accepts "k7f2xm", "askstage.tv/show/k7f2xm" or a full link; returns the code or undefined. */
export const codeFrom = showCodeFrom;

// Public landing: the visitor types the show code shown on the stream and
// goes to that show's page. Exit: askstage.tv/show/{code}; hosts and moderators
// go on to /studio.
@Component({
  selector: 'qnastage-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    RenewalNoticesComponent,
    ShowCodeEntryComponent,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonButtons,
    IonMenuButton,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start">
          <ion-menu-button />
        </ion-buttons>
        <ion-title><a class="brand" [href]="landingHref()">AskStage.TV</a></ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        @if (visible()) {
          <qnastage-renewal-notices />
        }
        <qnastage-show-code-entry note="Read and vote on the questions" />
        <ion-card>
          <ion-item-divider color="light">
            <ion-label><h3>Hosting a show?</h3></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item routerLink="/studio" [detail]="true">
              <ion-label class="ion-text-wrap">
                <h3>Open Studio</h3>
                <p>
                  Plan shows, approve questions and put them on air. For the
                  show's hosts and moderators.
                </p>
              </ion-label>
            </ion-item>
          </ion-list>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles:
    '.brand { color: inherit; text-decoration: none; } .page { max-width: 560px; margin: 0 auto; }',
})
export class QnastageHomePageComponent {
  protected landingHref(): string {
    return landingRootHref();
  }
  // Ionic retains pages in its router outlet. Drop the private inbox listener
  // when Home is hidden and reacquire it against the current signed-in user.
  protected readonly visible = signal(true);
  ionViewWillEnter() {
    this.visible.set(true);
  }
  ionViewWillLeave() {
    this.visible.set(false);
  }
}
