// The language choice of a plan: one or more languages, the first being the
// primary one. Chosen languages are listed in order, each with "Make primary"
// and "Remove"; "Add a language" is a single select that resets after each
// pick, so the order the organiser picks in is the order that is sent.
// Names are words in the viewer's locale, never codes.

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  model,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import {
  languageChoices,
  languageName,
  MAX_SHOW_LANGUAGES,
} from './show-languages';

@Component({
  selector: 'askstage-show-languages-picker',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    IonButton,
    IonItem,
    IonLabel,
    IonList,
    IonNote,
    IonSelect,
    IonSelectOption,
  ],
  template: `
    <ion-list lines="none" data-test="language-list">
      @for (code of value(); track code; let first = $first) {
        <ion-item data-test="language" animate.enter="enter">
          <ion-label class="ion-text-wrap">
            {{ name(code) }}
            @if (first) {
              <ion-note data-test="primary" class="primary">Primary</ion-note>
            }
          </ion-label>
          @if (!first) {
            <ion-button
              slot="end"
              fill="clear"
              size="small"
              data-test="make-primary"
              [disabled]="disabled()"
              [attr.aria-label]="'Make ' + name(code) + ' the primary language'"
              (click)="makePrimary(code)"
              >Make primary</ion-button
            >
          }
          @if (value().length > 1) {
            <ion-button
              slot="end"
              fill="clear"
              size="small"
              color="medium"
              data-test="remove-language"
              [disabled]="disabled()"
              [attr.aria-label]="'Remove ' + name(code)"
              (click)="remove(code)"
              >Remove</ion-button
            >
          }
        </ion-item>
      }
      @if (value().length < max) {
        <ion-item>
          <ion-select
            data-test="add-language"
            label="Add a language"
            interface="popover"
            placeholder="Choose"
            [value]="null"
            [disabled]="disabled()"
            (ionChange)="add($any($event).detail.value)"
          >
            @for (c of $available(); track c.code) {
              <ion-select-option [value]="c.code">{{
                c.name
              }}</ion-select-option>
            }
          </ion-select>
        </ion-item>
      } @else {
        <ion-item>
          <ion-note class="ion-text-wrap hint" data-test="languages-full"
            >A show can have up to {{ max }} languages.</ion-note
          >
        </ion-item>
      }
    </ion-list>
  `,
})
export class ShowLanguagesPickerComponent {
  /** The chosen codes in order; the first is primary. */
  readonly value = model<readonly string[]>([]);
  readonly disabled = input(false);

  protected readonly max = MAX_SHOW_LANGUAGES;
  private readonly choices = languageChoices();
  protected readonly $available = computed(() =>
    this.choices.filter((c) => !this.value().includes(c.code)),
  );

  protected name(code: string): string {
    return languageName(code);
  }

  protected add(code: string | null | undefined): void {
    if (!code || this.value().includes(code)) return;
    if (this.value().length >= this.max) return;
    this.value.set([...this.value(), code]);
  }

  protected remove(code: string): void {
    if (this.value().length < 2) return;
    this.value.set(this.value().filter((c) => c !== code));
  }

  protected makePrimary(code: string): void {
    if (!this.value().includes(code)) return;
    this.value.set([code, ...this.value().filter((c) => c !== code)]);
  }
}
