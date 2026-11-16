// The creator's "after the show" summary (PHASED_PLAN journey step 12, X3),
// shown on /host/{code} once End has run. Presentational: the numbers come
// from usageSummary() in host-dashboard.ts. No motion, so nothing to reduce.

import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import type { UsageSummary } from './host-dashboard';

@Component({
  selector: 'askstage-usage-summary',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCard, IonItemDivider, IonLabel, IonList, IonItem, IonNote],
  styles: `
    :host {
      display: block;
    }
    ion-card {
      margin: 12px 16px 0;
    }
    .figure {
      font-weight: 700;
      font-size: 16px;
      color: var(--ion-text-color);
    }
  `,
  template: `
    <ion-card>
      <ion-item-divider color="light">
        <ion-label><h3>After the show</h3></ion-label>
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-label>Questions</ion-label>
          <ion-note slot="end" class="figure" data-testid="questions">{{
            summary().questions
          }}</ion-note>
        </ion-item>
        <ion-item>
          <ion-label>Votes</ion-label>
          <ion-note slot="end" class="figure" data-testid="votes">{{
            summary().votes ?? 'Not counted yet'
          }}</ion-note>
        </ion-item>
        <ion-item>
          <ion-label>Call-ins</ion-label>
          <ion-note slot="end" data-testid="call-ins">Not shown yet</ion-note>
        </ion-item>
        <ion-item>
          <ion-label>Question-page participants</ion-label>
          <ion-note slot="end" data-testid="participants"
            >Not shown yet</ion-note
          >
        </ion-item>
        <ion-item>
          <ion-label class="ion-text-wrap">
            <p data-testid="footnote">
              @if (ending()) {
                Votes are still being counted; these figures can change.
              } @else {
                Questions are the approved ones still on the list.
              }
            </p>
          </ion-label>
        </ion-item>
      </ion-list>
    </ion-card>
  `,
})
export class UsageSummaryComponent {
  readonly summary = input.required<UsageSummary>();
  /** True from End until the count: the figures may still change. */
  readonly ending = input(false);
}
