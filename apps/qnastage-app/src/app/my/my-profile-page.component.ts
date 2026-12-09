import { ChangeDetectorRef, Component, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { map } from 'rxjs';
import { IonBackButton } from '@ionic/angular/ion-back-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { UserAuthAccountsComponent } from '@sneat/auth-ui';
import { UserCountryComponent } from '@sneat/components';
import { QNASTAGE_APP_HOME } from '@sneat/extension-qnastage';

import { PartnerLinkComponent } from './partner-link.component';
import { FoundingMembershipCardComponent } from '../founding/founding-membership-card.component';

// /my profile page for template. Reuses the shared, published profile pieces:
// the user's linked auth accounts (sneat-user-auth-accounts) and country
// (sneat-user-country). A lighter equivalent of sneat-app's UserMyProfilePage.
@Component({
  selector: 'qnastage-my-profile-page',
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
    FoundingMembershipCardComponent,
    RouterLink,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start">
          <ion-back-button [defaultHref]="appHome" />
        </ion-buttons>
        <ion-title>{{
          referralView() ? 'Your referral link' : 'My profile @ Qnastage.app'
        }}</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      @if (referralView()) {
        <a routerLink="/my">My profile</a>
      } @else {
        <qnastage-founding-membership-card />
        <sneat-user-country [doNotHide]="true" />
        <sneat-user-auth-accounts />
      }
      @if (visible()) {
        <qnastage-partner-link [directEntry]="referralView()" />
      }
    </ion-content>
  `,
})
export class MyProfilePageComponent {
  protected readonly referralView = toSignal(
    inject(ActivatedRoute).queryParamMap.pipe(
      map((params) => params.get('view') === 'referral'),
    ),
    { initialValue: false },
  );
  private readonly cd = inject(ChangeDetectorRef);
  protected readonly visible = signal(true);
  ionViewWillEnter() {
    this.visible.set(true);
  }
  ionViewWillLeave() {
    this.visible.set(false);
    this.cd.detectChanges();
  }

  protected readonly appHome = inject(QNASTAGE_APP_HOME);
}
