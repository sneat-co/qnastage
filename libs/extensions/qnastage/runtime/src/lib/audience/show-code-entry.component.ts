// One code-entry card: the visitor types a show code (or pastes a link) and
// goes to that show. Used by Home (/app) and "Find a show" (/shows/), which
// open the show page, and by Studio (/studio), which opens the show's Studio
// page for a host or moderator.
//   this card ──Open──▶ {prefix}/{code}, e.g. /show/k7f2xm or /studio/show/k7f2xm

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { showCodeFrom } from './question-form';

@Component({
  selector: 'qnastage-show-code-entry',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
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
    <ion-card>
      <ion-item-divider color="light">
        <ion-label
          ><h3>{{ heading() }}</h3></ion-label
        >
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-input
            data-test="show-code"
            [label]="label()"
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
          <ion-button
            data-test="open-show"
            [disabled]="!$code()"
            (click)="go()"
            >{{ action() }}</ion-button
          >
          @if (note()) {
            <ion-note slot="end">{{ note() }}</ion-note>
          }
        </ion-item>
      </ion-list>
    </ion-card>
  `,
})
export class ShowCodeEntryComponent {
  readonly heading = input('Join a show');
  readonly label = input('Show code from the stream');
  readonly action = input('Open the show');
  readonly note = input('');
  /** The path before the code: '/show' or '/studio/show'. */
  readonly prefix = input('/show');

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
    if (code)
      this.router
        .navigateByUrl(`${this.prefix()}/${code}`)
        .catch(console.error);
  }
}
