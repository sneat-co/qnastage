import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
} from '@angular/core';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { accountText, poolText, slotRows, type DemoSlots } from './demo-slots';

/** The plan screen's demo slots: the pool, the account, and the last 24 hours' demos (no names). */
@Component({
  selector: 'amastage-demo-slots-panel',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCard, IonItem, IonItemDivider, IonLabel, IonList, IonNote],
  template: `
    <ion-card data-test="demo-slots">
      <ion-item-divider color="light">
        <ion-label><h2>Demo slots</h2></ion-label>
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-label class="ion-text-wrap" data-test="demo-pool">{{
            pool()
          }}</ion-label>
        </ion-item>
        <ion-item>
          <ion-label class="ion-text-wrap" data-test="demo-account">{{
            account()
          }}</ion-label>
        </ion-item>
        @for (row of rows(); track $index) {
          <ion-item data-test="demo-slot">
            <ion-label class="ion-text-wrap"
              >{{ row.time }} · {{ row.length }} · {{ row.participants }} ·
              {{ row.rtmp }}</ion-label
            >
          </ion-item>
        } @empty {
          <ion-item>
            <ion-note class="ion-text-wrap"
              >No demos in the last 24 hours.</ion-note
            >
          </ion-item>
        }
      </ion-list>
    </ion-card>
  `,
})
export class DemoSlotsPanelComponent {
  readonly slots = input.required<DemoSlots>();
  protected readonly pool = computed(() => poolText(this.slots()));
  protected readonly account = computed(() => accountText(this.slots()));
  protected readonly rows = computed(() => slotRows(this.slots()));
}
