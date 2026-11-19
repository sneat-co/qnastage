import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RenewalNoticesComponent } from './renewal-notices.component';
import { Router, RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { showCodeFrom } from '@sneat/extension-askstage';

/** Accepts "k7f2xm", "askstage.tv/show/k7f2xm" or a full link; returns the code or undefined. */
export const codeFrom = showCodeFrom;

// Public landing: the visitor types the show code shown on the stream and
// goes to that show's page. Exit: askstage.tv/show/{code}; hosts and moderators
// go on to /host, the host dashboard's code entry.
@Component({
  selector: 'askstage-home-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    RenewalNoticesComponent,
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
    IonInput,
    IonButton,
    IonNote,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start">
          <ion-menu-button />
        </ion-buttons>
        <ion-title>AskStage.tv</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        @if (visible()) { <askstage-renewal-notices /> }
        <ion-card>
          <ion-item-divider color="light">
            <ion-label><h3>Join a show</h3></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item>
              <ion-input
                label="Show code from the stream"
                labelPlacement="stacked"
                placeholder="k7f2xm"
                autocapitalize="off"
                [value]="$input()"
                (ionInput)="onInput($event)"
                (keyup.enter)="go()"
                [errorText]="$touched() && !$code() ? 'A show code is 6 letters and digits, like k7f2xm.' : ''"
                [class.ion-invalid]="$touched() && !$code()"
                [class.ion-touched]="$touched()"
              />
            </ion-item>
            <ion-item>
              <ion-button [disabled]="!$code()" (click)="go()">Open the show</ion-button>
              <ion-note slot="end">Read and vote on the questions</ion-note>
            </ion-item>
          </ion-list>
        </ion-card>
        <ion-card>
          <ion-item-divider color="light">
            <ion-label><h3>Hosting a show?</h3></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item routerLink="/host" [detail]="true">
              <ion-label class="ion-text-wrap">
                <h3>Open the host dashboard</h3>
                <p>Approve questions and put them on air. For the show's hosts and moderators.</p>
              </ion-label>
            </ion-item>
          </ion-list>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles: '.page { max-width: 560px; margin: 0 auto; }',
})
export class AskstageHomePageComponent {
  // Ionic retains pages in its router outlet. Drop the private inbox listener
  // when Home is hidden and reacquire it against the current signed-in user.
  protected readonly visible = signal(true);
  ionViewWillEnter() {
    this.visible.set(true);
  }
  ionViewWillLeave() {
    this.visible.set(false);
  }

  private readonly router = inject(Router);
  protected readonly $input = signal('');
  protected readonly $touched = signal(false);
  protected readonly $code = computed(() => codeFrom(this.$input()));

  protected onInput(ev: Event): void {
    this.$input.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.$touched.set(this.$input().trim().length >= 6);
  }

  protected go(): void {
    this.$touched.set(true);
    const code = this.$code();
    if (code) this.router.navigateByUrl('/show/' + code).catch(console.error);
  }
}
