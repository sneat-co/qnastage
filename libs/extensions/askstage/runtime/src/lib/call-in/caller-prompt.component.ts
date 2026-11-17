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
import { CallInPromptService } from './call-in-prompt.service';
import type { CallInScope } from './call-in-source';

export interface CallerPromptScope extends CallInScope {
  readonly questionID: string;
}

@Component({
  selector: 'askstage-caller-prompt',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonCard, IonItem, IonItemDivider, IonLabel, IonList],
  providers: [CallInPromptService],
  styles: [
    `
      .announcement {
        position: absolute;
        clip-path: inset(50%);
        width: 1px;
        height: 1px;
        overflow: hidden;
        white-space: nowrap;
      }
    `,
  ],
  template: `
    <span class="announcement" role="status">
      @if (scope().current() && invitations.$prompt(); as prompt) {
        @if (invitations.$expired()) {
          This invitation has expired.
        } @else if (prompt.extended) {
          Extra time added to your call-in invitation.
        } @else {
          The host has invited you to call in.
        }
      }
    </span>
    @if (
      scope().current() && (invitations.$prompt() || invitations.$problem())
    ) {
      <ion-card>
        <ion-item-divider color="light">
          <ion-label><h2>Your call-in invitation</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          @if (invitations.$prompt(); as prompt) {
            <ion-item>
              <ion-label class="ion-text-wrap">
                @if (invitations.$expired()) {
                  <h3>This invitation has expired</h3>
                } @else {
                  <h3>The host has invited you to call in</h3>
                  <p>
                    You already gave broadcast consent when you offered to call
                    in.
                  </p>
                  <p aria-live="off">
                    {{ invitations.$remaining() }} seconds remaining
                  </p>
                  @if (prompt.extended) {
                    <p>Extra time added. The host can see the extension.</p>
                  }
                }
              </ion-label>
            </ion-item>
            @if (!prompt.extended && !invitations.$expired()) {
              <ion-item>
                <ion-button
                  type="button"
                  [disabled]="!invitations.$canExtend()"
                  (click)="invitations.extend()"
                >
                  {{
                    invitations.$retry()
                      ? 'Retry extra time'
                      : 'I need a moment'
                  }}
                </ion-button>
              </ion-item>
            }
          }
          @if (invitations.$problem(); as problem) {
            <ion-item role="alert" color="danger">
              <ion-label class="ion-text-wrap">{{ problem }}</ion-label>
            </ion-item>
            <ion-item>
              <ion-button
                type="button"
                fill="clear"
                [disabled]="invitations.$busy()"
                (click)="invitations.refresh()"
              >
                Check invitation
              </ion-button>
            </ion-item>
          }
        </ion-list>
      </ion-card>
    }
  `,
})
export class CallerPromptComponent {
  readonly scope = input.required<CallerPromptScope>();
  protected readonly invitations = inject(CallInPromptService);

  constructor() {
    effect((onCleanup) => {
      const scope = this.scope();
      untracked(() => this.invitations.open(scope, 'caller', scope.questionID));
      onCleanup(() => this.invitations.close());
    });
  }
}
