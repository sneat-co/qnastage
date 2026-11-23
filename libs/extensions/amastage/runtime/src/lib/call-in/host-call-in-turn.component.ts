import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  input,
  untracked,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import type { CallInScope } from './call-in-source';
import { CallInTurnService } from './call-in-turn.service';

@Component({
  selector: 'amastage-host-call-in-turn',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonCard, IonItem, IonItemDivider, IonLabel, IonList],
  providers: [CallInTurnService],
  template: `
    @if (
      scope().current() &&
      (turns.$turn() ||
        turns.$endPending() ||
        turns.$notice() ||
        turns.$error())
    ) {
      <ion-card>
        <ion-item-divider color="light">
          <ion-label><h2>Call-in turn</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          @if (turns.$turn()) {
            <ion-item role="status">
              <ion-label class="ion-text-wrap">
                {{
                  turns.$activeTurn()
                    ? 'A caller has an active turn.'
                    : 'The caller’s turn time has expired.'
                }}
              </ion-label>
            </ion-item>
          }
          @if (turns.$notice(); as notice) {
            <ion-item role="status">
              <ion-label class="ion-text-wrap">{{ notice }}</ion-label>
            </ion-item>
          }
          @if (turns.$error(); as error) {
            <ion-item role="alert" color="danger">
              <ion-label class="ion-text-wrap">{{ error }}</ion-label>
            </ion-item>
            <ion-item>
              <ion-button
                type="button"
                fill="clear"
                [disabled]="turns.$busy()"
                (click)="turns.refresh()"
              >
                Check call-in turn
              </ion-button>
            </ion-item>
          }
          @if (turns.$endRequest(); as request) {
            <ion-item>
              <ion-button
                type="button"
                [disabled]="turns.$busy() || turns.$revision() === undefined"
                (click)="turns.end(request)"
              >
                {{
                  turns.$cleanupPending()
                    ? 'Retry role cleanup'
                    : turns.$endPending()
                      ? 'Retry stopping the turn'
                      : 'Stop call-in turn'
                }}
              </ion-button>
            </ion-item>
          }
        </ion-list>
      </ion-card>
    }
  `,
})
export class HostCallInTurnComponent {
  readonly scope = input.required<CallInScope>();
  protected readonly turns = inject(CallInTurnService);

  constructor() {
    effect((onCleanup) => {
      const scope = this.scope();
      untracked(() => this.turns.open(scope, 'host'));
      onCleanup(() => this.turns.close());
    });
  }
}
