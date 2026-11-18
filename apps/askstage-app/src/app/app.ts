import { Component, inject } from '@angular/core';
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
import { ASKSTAGE_APP_HOME } from '@sneat/extension-askstage';
import { AuthMenuItemComponent } from '@sneat/auth-ui';

// Extends BaseAppComponent for the shared app lifecycle (redirect sign-in
// completion, title strategy, analytics). The side menu shows the signed-in
// user, "My shows" (the planning screens) and the two ways in: join a show
// (the audience) and host a show (hosts and moderators); it opens from the
// menu button. The audience page is full-width (no split pane), because most
// visitors are on phones.
@Component({
  selector: 'askstage-root',
  template: `
    <ion-app>
      <ion-menu menuId="mainMenu" contentId="main" #menu>
        <ion-header>
          <ion-toolbar color="light">
            <ion-title>
              <a class="brand" [routerLink]="appHome" (click)="menu.close()"
                >AskStage.tv</a
              >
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
              routerLink="/host"
              routerLinkActive="active"
              (click)="menu.close()"
            >
              <ion-icon name="mic-outline" slot="start" />
              <ion-label>Host a show</ion-label>
            </ion-item>
            <ion-item
              routerLink="/shows"
              routerLinkActive="active"
              (click)="menu.close()"
            >
              <ion-icon name="calendar-outline" slot="start" />
              <ion-label>My shows</ion-label>
            </ion-item>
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
  protected readonly appHome = inject(ASKSTAGE_APP_HOME);
}
