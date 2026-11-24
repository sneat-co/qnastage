import { Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { map, of } from 'rxjs';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonApp } from '@ionic/angular/ion-app';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonMenu } from '@ionic/angular/ion-menu';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { BaseAppComponent } from '@sneat/app';
import { QNASTAGE_APP_HOME } from '@sneat/extension-qnastage';
import { AuthMenuItemComponent } from '@sneat/auth-ui';
import { SneatAuthStateService } from '@sneat/auth-core';

import { PLATFORM_ADMIN_EMAIL } from './admin/admin-api';
import { landingRootHref } from './landing-root-href';

// Extends BaseAppComponent for the shared app lifecycle (redirect sign-in
// completion, title strategy, analytics). The side menu shows the signed-in
// user, "My shows" (the planning screens) and the two ways in: join a show
// (the audience) and host a show (hosts and moderators); it opens from the
// menu button. The audience page is full-width (no split pane), because most
// visitors are on phones.
@Component({
  selector: 'qnastage-root',
  template: `
    <ion-app>
      <ion-menu menuId="mainMenu" contentId="main" #menu>
        <ion-header>
          <ion-toolbar color="light">
            <ion-title>
              <a class="brand" [href]="landingHref()">QnAStage.tv</a>
            </ion-title>
          </ion-toolbar>
        </ion-header>
        <ion-content>
          <ion-list lines="none">
            <ion-item
              [routerLink]="appHome"
              [routerLinkActiveOptions]="{ exact: true }"
              routerLinkActive="active"
              (click)="menu.close()"
            >
              <ion-icon name="people-outline" slot="start" />
              <ion-label>Join a show</ion-label>
            </ion-item>
            <ion-item
              routerLink="/shows"
              routerLinkActive="active"
              (click)="menu.close()"
            >
              <ion-icon name="search-outline" slot="start" />
              <ion-label>Find a show</ion-label>
            </ion-item>
            <ion-item
              routerLink="/studio"
              routerLinkActive="active"
              (click)="menu.close()"
            >
              <ion-icon name="mic-outline" slot="start" />
              <ion-label>Studio</ion-label>
            </ion-item>
            @if (isAdmin()) {
              <ion-item
                routerLink="/admin"
                routerLinkActive="active"
                data-test="admin-menu"
                (click)="menu.close()"
              >
                <ion-icon name="shield-checkmark-outline" slot="start" />
                <ion-label>Admin</ion-label>
              </ion-item>
            }
          </ion-list>
          <sneat-auth-menu-item />
        </ion-content>
      </ion-menu>
      <ion-router-outlet id="main" />
    </ion-app>
  `,
  styles: '.brand { color: inherit; text-decoration: none; }',
  imports: [
    IonApp,
    IonMenu,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonRouterOutlet,
    IonList,
    IonItem,
    IonIcon,
    IonLabel,
    RouterLink,
    RouterLinkActive,
    AuthMenuItemComponent,
  ],
})
export class App extends BaseAppComponent {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  protected landingHref(): string {
    return landingRootHref();
  }
  // Only hides the menu item for others; the server checks the admin.
  protected readonly isAdmin = toSignal(
    (
      inject(SneatAuthStateService, { optional: true })?.authUser ?? of(null)
    ).pipe(map((user) => user?.email?.toLowerCase() === PLATFORM_ADMIN_EMAIL)),
    { initialValue: false },
  );
}
