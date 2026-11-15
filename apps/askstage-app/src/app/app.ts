import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonApp } from '@ionic/angular/ion-app';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonMenu } from '@ionic/angular/ion-menu';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { BaseAppComponent } from '@sneat/app';
import { AuthMenuItemComponent } from '@sneat/auth-ui';

// Extends BaseAppComponent for the shared app lifecycle (redirect sign-in
// completion, title strategy, analytics). The side menu shows the signed-in
// user; it opens from the home page's menu button. The audience page is
// full-width (no split pane), because most visitors are on phones.
@Component({
  selector: 'askstage-root',
  template: `
    <ion-app>
      <ion-menu menuId="mainMenu" contentId="main" #menu>
        <ion-header>
          <ion-toolbar color="light">
            <ion-title [routerLink]="'/'" tappable (click)="menu.close()">
              AskStage.tv
            </ion-title>
          </ion-toolbar>
        </ion-header>
        <ion-content>
          <sneat-auth-menu-item />
        </ion-content>
      </ion-menu>
      <ion-router-outlet id="main" />
    </ion-app>
  `,
  imports: [
    IonApp,
    IonMenu,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonRouterOutlet,
    RouterLink,
    AuthMenuItemComponent,
  ],
})
export class App extends BaseAppComponent {}
