// The "Show type" choice (was "Level"): a radio list, the paid video show
// last. Founder, 2026-11-20: "Overall 'Level' card is confusing … I think we
// should use radio buttons list. Last option (selected by default) is the
// current paid." Wording picked by the founder the same day (AskUserQuestion):
// "Show type"; "Text Q&A — free", "Video demo — free, 10 min", "Video AMA —
// from €19 per show". The page wraps it in its card; this is the list only
// (no card in a card).
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
} from '@angular/core';
import { IonItem } from '@ionic/angular/ion-item';
import { IonList } from '@ionic/angular/ion-list';
import { IonRadio } from '@ionic/angular/ion-radio';
import { IonRadioGroup } from '@ionic/angular/ion-radio-group';
import type { DemoSlots, LevelChoice } from './demo-slots';
import { freeDemoAvailable } from './demo-slots';
import { paidShowAudienceBrackets } from './paid-show-audience-brackets';

export const SHOW_TYPE_TITLE = 'Show type';

/** The paid show's lowest single-show price, in euros (the smallest audience band). */
export const VIDEO_AMA_FROM = Math.min(
  ...paidShowAudienceBrackets.map((b) => b.single),
);

/** The demo's price words: free while a slot is open, €5 when none, nothing while unknown. */
export function demoPriceText(slots: DemoSlots | undefined): string {
  if (!slots) return '10 min';
  return freeDemoAvailable(slots) ? 'free, 10 min' : '€5, 10 min';
}

export interface ShowTypeOption {
  readonly value: LevelChoice;
  readonly title: string;
  readonly hint: string;
}

export function showTypeOptions(
  slots: DemoSlots | undefined,
): readonly ShowTypeOption[] {
  return [
    {
      value: 'text',
      title: 'Text Q&A — free',
      hint: 'Questions and votes on screen, no video.',
    },
    {
      value: 'demo',
      title: `Video demo — ${demoPriceText(slots)}`,
      hint: 'Try a live video show with up to 2 viewers.',
    },
    {
      value: 'video',
      title: `Video AMA — from €${VIDEO_AMA_FROM} per show`,
      hint: 'Your live video show with call-ins, streamed to your channel.',
    },
  ];
}

@Component({
  selector: 'askstage-show-type-list',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonItem, IonList, IonRadio, IonRadioGroup],
  template: `
    <ion-list lines="none">
      <ion-radio-group
        data-test="show-type"
        [value]="value()"
        [attr.aria-labelledby]="labelledBy() ?? null"
        (ionChange)="choose($any($event))"
      >
        @for (o of $options(); track o.value) {
          <ion-item [attr.data-test]="'show-type-' + o.value">
            <ion-radio
              [value]="o.value"
              [disabled]="disabled()"
              justify="start"
              labelPlacement="end"
              alignment="start"
            >
              <span class="type-title">{{ o.title }}</span>
              <span class="type-hint">{{ o.hint }}</span>
            </ion-radio>
          </ion-item>
        }
      </ion-radio-group>
    </ion-list>
  `,
  styles: `
    ion-radio {
      width: 100%;
    }
    ion-radio::part(label) {
      white-space: normal;
    }
    // Level with the bold first line: the label part has a 10px top margin.
    ion-radio::part(container) {
      margin-top: 10px;
    }
    .type-title {
      display: block;
      font-weight: 600;
    }
    .type-hint {
      display: block;
      font-size: 14px;
      color: var(--ion-color-medium, #636469);
    }
  `,
})
export class ShowTypeListComponent {
  readonly value = input.required<LevelChoice>();
  readonly slots = input<DemoSlots | undefined>(undefined);
  readonly disabled = input(false);
  /** The id of the card heading that names the group. */
  readonly labelledBy = input<string>();
  readonly valueChange = output<LevelChoice>();

  protected readonly $options = computed(() => showTypeOptions(this.slots()));

  /**
   * The group shows what `value` says, never just the click: the click is put
   * back at once, so a refused change (the page rolls `value` back) leaves the
   * old choice checked and the clicked one can be tried again.
   */
  protected choose(event: CustomEvent<{ value: unknown }>): void {
    const value = event.detail?.value;
    const group = event.target as { value?: unknown } | null;
    if (group) group.value = this.value();
    if (
      (value === 'text' || value === 'demo' || value === 'video') &&
      value !== this.value()
    )
      this.valueChange.emit(value);
  }
}
