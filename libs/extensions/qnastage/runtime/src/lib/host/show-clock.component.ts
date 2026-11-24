import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import type { DemoCaps } from '../planning/planning-api';
import {
  capLabels,
  clockWarning,
  countdownText,
  remainingMs,
  warningText,
} from './show-clock';

/**
 * The live show's clock card. It owns its 1-second timer, so only this card is
 * re-checked every second, not the whole dashboard.
 */
@Component({
  selector: 'qnastage-show-clock',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCard, IonItem, IonItemDivider, IonLabel, IonList],
  template: `
    @if (countdown(); as countdown) {
      <ion-card data-test="show-clock">
        <ion-item-divider color="light">
          <ion-label
            ><h3>{{ demo() ? 'Demo clock' : 'Show clock' }}</h3></ion-label
          >
        </ion-item-divider>
        <ion-list lines="none">
          <ion-item>
            <ion-label class="ion-text-wrap">
              <h2 data-test="countdown" aria-live="off">{{ countdown }}</h2>
              <p>left until the show ends</p>
            </ion-label>
          </ion-item>
          @if (warning(); as warning) {
            <ion-item color="warning" role="alert" data-test="clock-warning">
              <ion-label class="ion-text-wrap">{{ warning }}</ion-label>
            </ion-item>
          }
          @if (caps(); as caps) {
            <ion-item data-test="cap-video">
              <ion-label class="ion-text-wrap">
                {{ caps.videoQuestions }}
                @if (caps.videoQuestionsReason; as reason) {
                  <p>{{ reason }}</p>
                }
              </ion-label>
            </ion-item>
            <ion-item data-test="cap-guests">
              <ion-label class="ion-text-wrap">{{ caps.guests }}</ion-label>
            </ion-item>
          }
        </ion-list>
      </ion-card>
    }
  `,
})
export class ShowClockComponent {
  readonly liveAt = input<string | undefined>(undefined);
  readonly grantedMinutes = input<number | undefined>(undefined);
  readonly demo = input(false);
  readonly demoCaps = input<DemoCaps | undefined>(undefined);
  private readonly now = signal(Date.now());
  constructor() {
    const timer = setInterval(() => this.now.set(Date.now()), 1_000);
    inject(DestroyRef).onDestroy(() => clearInterval(timer));
  }
  private readonly remaining = computed(() =>
    remainingMs(
      { liveAt: this.liveAt(), grantedMinutes: this.grantedMinutes() },
      this.now(),
    ),
  );
  protected readonly countdown = computed(() => {
    const ms = this.remaining();
    return ms === undefined ? undefined : countdownText(ms);
  });
  protected readonly warning = computed(() => {
    const ms = this.remaining();
    return ms === undefined
      ? undefined
      : warningText(clockWarning(ms, this.demo()), this.demo());
  });
  protected readonly caps = computed(() => {
    const caps = this.demoCaps();
    return caps ? capLabels(caps) : undefined;
  });
}
