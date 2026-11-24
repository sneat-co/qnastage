// qnastage.tv/shows/: "Find a show" (U1, AP-2). The visitor types the show
// code from the stream; discovery (Live now, Upcoming) comes later (P3).
// Flow map:
//   /show, /show/, /shows (convenience redirect) ──▶ this page
//   this page ──Open the show──▶ /show/{code}
//   this page ──Host a show──▶ /studio (signs in first)

import { ChangeDetectionStrategy, Component } from '@angular/core';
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
import { ShowCodeEntryComponent } from './show-code-entry.component';

@Component({
  selector: 'qnastage-find-a-show-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    ShowCodeEntryComponent,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonMenuButton,
    IonContent,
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
        <ion-title>Find a show</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        <qnastage-show-code-entry
          heading="Find a show"
          note="Read and vote on the questions"
        />
        <ion-card>
          <ion-item-divider color="light">
            <ion-label><h3>Host a show</h3></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item routerLink="/studio" [detail]="true" data-test="studio">
              <ion-label class="ion-text-wrap">
                <h3>Open Studio</h3>
                <p>Plan your shows, go live and take questions.</p>
              </ion-label>
            </ion-item>
          </ion-list>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles: '.page { max-width: 560px; margin: 0 auto; }',
})
export class FindAShowPageComponent {}
