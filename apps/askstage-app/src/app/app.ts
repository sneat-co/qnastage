import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonApp } from '@ionic/angular/ion-app';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenu } from '@ionic/angular/ion-menu';
import { IonMenuToggle } from '@ionic/angular/ion-menu-toggle';
import { IonRouterOutlet } from '@ionic/angular/ion-router-outlet';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { BaseAppComponent } from '@sneat/app';
import { AuthMenuItemComponent } from '@sneat/auth-ui';

// Extends BaseAppComponent for the shared app lifecycle (redirect sign-in
// completion, title strategy, analytics). The side menu shows the signed-in
// user and "My shows" (the planning screens); it opens from the menu button.
// The audience page is full-width (no split pane), because most visitors are on phones.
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
          <ion-list lines="none">
            <ion-menu-toggle [autoHide]="false">
              <ion-item routerLink="/shows" button detail="false">
                <ion-label>My shows</ion-label>
              </ion-item>
            </ion-menu-toggle>
          </ion-list>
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
    IonList,
    IonItem,
    IonLabel,
    IonMenuToggle,
    IonRouterOutlet,
    RouterLink,
    AuthMenuItemComponent,
  ],
})
export class App extends BaseAppComponent {}
