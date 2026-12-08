// One entry card: the visitor types an Ask handle or show link (e.g. "alex",
// "alex/2026-12-20", "alex/live", or "https://askstage.tv/ask/alex/2026-12-20")
// and opens that Ask page or show.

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
import { ASK_SEGMENT_PATTERN } from '../show-urls';

/**
 * Parses an Ask page or show path from raw user input:
 * - "alex" -> "/ask/alex"
 * - "alex/2026-12-20" -> "/ask/alex/2026-12-20"
 * - "alex/live" -> "/ask/alex/live"
 * - "https://askstage.tv/ask/alex/2026-12-20" -> "/ask/alex/2026-12-20"
 */
export function askTargetFrom(raw: string): string | undefined {
  let text = raw.trim();
  if (!text) return undefined;
  text = text.replace(/^https?:\/\/(?:www\.)?(?:askstage|qnastage)\.tv/i, '');
  text = text.replace(/^(?:www\.)?(?:askstage|qnastage)\.tv/i, '');
  text = text.replace(/^\/+/, '').replace(/\/+$/, '');
  if (text.toLowerCase().startsWith('ask/')) {
    text = text.slice(4);
  }
  if (text.startsWith('@')) {
    text = text.slice(1);
  }
  const parts = text.split('/').filter(Boolean);
  if (parts.length === 1) {
    const h = parts[0].toLowerCase();
    return ASK_SEGMENT_PATTERN.test(h) && h.length >= 2 ? `/ask/${h}` : undefined;
  }
  if (parts.length === 2) {
    const h = parts[0].toLowerCase();
    const s = parts[1].toLowerCase();
    return ASK_SEGMENT_PATTERN.test(h) &&
      h.length >= 2 &&
      ASK_SEGMENT_PATTERN.test(s) &&
      s !== 'q'
      ? `/ask/${h}/${s}`
      : undefined;
  }
  return undefined;
}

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
            placeholder="alex/live or alex/2026-12-20"
            autocapitalize="off"
            [value]="$input()"
            (ionInput)="onInput($event)"
            (keyup.enter)="go()"
            [errorText]="
              $touched() && !$target()
                ? 'Enter a creator handle or show link like alex/live or alex/2026-12-20.'
                : ''
            "
            [class.ion-invalid]="$touched() && !$target()"
            [class.ion-touched]="$touched()"
          />
        </ion-item>
        <ion-item>
          <ion-button
            data-test="open-show"
            [disabled]="!$target()"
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
  readonly label = input('Creator Ask handle or show link');
  readonly action = input('Open the show');
  readonly note = input('');

  private readonly router = inject(Router);
  protected readonly $input = signal('');
  protected readonly $touched = signal(false);
  protected readonly $target = computed(() => askTargetFrom(this.$input()));

  protected onInput(ev: Event): void {
    this.$input.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.$touched.set(this.$input().trim().length >= 2);
  }

  protected go(): void {
    this.$touched.set(true);
    const target = this.$target();
    if (target) this.router.navigateByUrl(target).catch(console.error);
  }
}
