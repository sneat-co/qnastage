// /host: a signed-in host or moderator types the show code and opens the
// show's dashboard. The server checks the role when the dashboard reads the
// staff board, so this page checks only the code's shape.
// Flow map:
//   side menu "Host a show" / home "Hosting a show?" ──▶ this page
//   this page ──Open the dashboard──▶ /host/{code}
//   this page ──Back──▶ / (home)

import { ASKSTAGE_APP_HOME } from '../app-home';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { IonBackButton } from '@ionic/angular/ion-back-button';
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
import { IonNote } from '@ionic/angular/ion-note';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { showCodeFrom } from '../audience/question-form';

@Component({
  selector: 'askstage-host-entry-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonBackButton,
    IonContent,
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
          <ion-back-button [defaultHref]="appHome" />
        </ion-buttons>
        <ion-title>Host a show</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        <ion-card>
          <ion-item-divider color="light">
            <ion-label><h3>Open the host dashboard</h3></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item>
              <ion-input
                label="Your show code"
                labelPlacement="stacked"
                placeholder="k7f2xm"
                autocapitalize="off"
                [value]="$input()"
                (ionInput)="onInput($event)"
                (keyup.enter)="go()"
                [errorText]="
                  $touched() && !$code()
                    ? 'A show code is 6 letters and digits, like k7f2xm.'
                    : ''
                "
                [class.ion-invalid]="$touched() && !$code()"
                [class.ion-touched]="$touched()"
              />
            </ion-item>
            <ion-item>
              <ion-button [disabled]="!$code()" (click)="go()"
                >Open dashboard</ion-button
              >
              <ion-note slot="end">For hosts and moderators</ion-note>
            </ion-item>
          </ion-list>
        </ion-card>
      </div>
    </ion-content>
  `,
  styles: '.page { max-width: 560px; margin: 0 auto; }',
})
export class HostEntryPageComponent {
  protected readonly appHome = inject(ASKSTAGE_APP_HOME);
  private readonly router = inject(Router);
  protected readonly $input = signal('');
  protected readonly $touched = signal(false);
  protected readonly $code = computed(() => showCodeFrom(this.$input()));

  protected onInput(ev: Event): void {
    this.$input.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.$touched.set(this.$input().trim().length >= 6);
  }

  protected go(): void {
    this.$touched.set(true);
    const code = this.$code();
    if (code) this.router.navigateByUrl('/host/' + code).catch(console.error);
  }
}
