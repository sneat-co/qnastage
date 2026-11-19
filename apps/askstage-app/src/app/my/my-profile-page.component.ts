import { ChangeDetectorRef, Component, inject, signal } from '@angular/core';
import { IonBackButton } from '@ionic/angular/ion-back-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { UserAuthAccountsComponent } from '@sneat/auth-ui';
import { UserCountryComponent } from '@sneat/components';
import { ASKSTAGE_APP_HOME } from '@sneat/extension-askstage';

import { PartnerLinkComponent } from './partner-link.component';

// /my profile page for template. Reuses the shared, published profile pieces:
// the user's linked auth accounts (sneat-user-auth-accounts) and country
// (sneat-user-country). A lighter equivalent of sneat-app's UserMyProfilePage.
@Component({
  selector: 'askstage-my-profile-page',
  imports: [
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
    UserAuthAccountsComponent,
    UserCountryComponent,
    PartnerLinkComponent,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start">
          <ion-back-button [defaultHref]="appHome" />
        </ion-buttons>
        <ion-title>My profile @ Askstage.app</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      <sneat-user-country [doNotHide]="true" />
      <sneat-user-auth-accounts />
      @if (visible()) {
        <askstage-partner-link />
      }
    </ion-content>
  `,
})
export class MyProfilePageComponent {
  private readonly cd = inject(ChangeDetectorRef);
  protected readonly visible = signal(true);
  ionViewWillEnter() {
    this.visible.set(true);
  }
  ionViewWillLeave() {
    this.visible.set(false);
    this.cd.detectChanges();
  }

  protected readonly appHome = inject(ASKSTAGE_APP_HOME);
}
