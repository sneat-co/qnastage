import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import type { IMeetingRoomEntry } from '@sneat/extension-meetingus-ui';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { createShowRoomEntry } from '../room/show-room-entry';
import { ShowRoomPanelComponent } from '../room/show-room-panel.component';
import type { CallInPromptBody } from './call-in-prompt-source';
import { CallInPromptService } from './call-in-prompt.service';
import type { CallInScope } from './call-in-source';
import type { CallInTurn } from './call-in-turn-source';
import { CallInTurnService } from './call-in-turn.service';

interface RoomSession {
  readonly questionID: string;
  readonly promptID: string;
  readonly enter: (signal: AbortSignal) => Promise<IMeetingRoomEntry>;
}

export interface CallerPromptScope extends CallInScope {
  readonly questionID: string;
}

@Component({
  selector: 'amastage-caller-prompt',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonCard,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    ShowRoomPanelComponent,
  ],
  providers: [CallInPromptService, CallInTurnService],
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
      @if (
        scope().current() && turns.$turn() === null && invitations.$prompt();
        as prompt
      ) {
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
      scope().current() &&
      turns.$turn() === null &&
      (invitations.$prompt() || invitations.$problem())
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
                    Accept to go on air on the creator’s channels. Viewers can
                    see and hear you live and in the replay.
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
            @if (!invitations.$expired()) {
              <ion-item>
                @let acceptance = $acceptance();
                <ion-button
                  type="button"
                  [disabled]="!acceptance"
                  (click)="accept(acceptance)"
                >
                  {{
                    turns.$acceptPending()
                      ? 'Retry accepting invitation'
                      : 'Accept invitation'
                  }}
                </ion-button>
              </ion-item>
            }
            @if (!prompt.extended && !invitations.$expired()) {
              <ion-item>
                <ion-button
                  type="button"
                  [disabled]="
                    !invitations.$canExtend() ||
                    turns.$busy() ||
                    turns.$acceptPending()
                  "
                  (click)="extend()"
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
    @if (
      scope().current() &&
      (turns.$turn() ||
        turns.$endPending() ||
        turns.$notice() ||
        turns.$error())
    ) {
      <ion-card>
        <ion-item-divider color="light">
          <ion-label><h2>Your call-in turn</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          @if (turns.$turn()) {
            <ion-item role="status">
              <ion-label class="ion-text-wrap">
                {{
                  turns.$activeTurn()
                    ? 'Your call-in turn is active.'
                    : 'Your call-in turn time has expired.'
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
          @if (turns.$activeTurn(); as turn) {
            @if (!$room() && !turns.$endPending()) {
              <ion-item>
                <ion-button
                  type="button"
                  [disabled]="turns.$busy()"
                  (click)="openRoom(turn)"
                >
                  Open video room
                </ion-button>
              </ion-item>
            }
          }
          @if (turns.$endRequest(); as request) {
            <ion-item>
              <ion-button
                type="button"
                fill="outline"
                [disabled]="turns.$busy() || turns.$revision() === undefined"
                (click)="turns.end(request)"
              >
                {{
                  turns.$cleanupPending()
                    ? 'Retry role cleanup'
                    : turns.$endPending()
                      ? 'Retry leaving the turn'
                      : 'Leave call-in turn'
                }}
              </ion-button>
            </ion-item>
          }
        </ion-list>
      </ion-card>
    }
    @if ($room(); as room) {
      @if (roomCurrent(room)) {
        <amastage-show-room-panel
          [requestEntry]="room.enter"
          [showCode]="scope().code"
          [captionCode]="scope().code"
          backLabel="Back to the show"
          description="Join the video room for your call-in turn."
          (closed)="$room.set(undefined)"
        />
      }
    }
  `,
})
export class CallerPromptComponent {
  readonly turnConfirmed = output<{ questionID: string; promptID: string }>();
  readonly scope = input.required<CallerPromptScope>();
  protected readonly invitations = inject(CallInPromptService);
  protected readonly turns = inject(CallInTurnService);
  private readonly roomAdmission = inject(SneatRoomAdmissionSource);
  protected readonly $room = signal<RoomSession | undefined>(undefined);
  protected readonly $acceptance = computed(() => {
    const body = this.invitations.acceptance();
    return body && this.turns.canAccept(body) ? body : undefined;
  });

  constructor() {
    effect(() => {
      const turn = this.turns.$turn();
      if (
        turn &&
        turn.questionID === this.scope().questionID &&
        this.scope().current()
      )
        untracked(() =>
          this.turnConfirmed.emit({
            questionID: turn.questionID,
            promptID: turn.promptID,
          }),
        );
    });
    effect((onCleanup) => {
      const scope = this.scope();
      untracked(() => {
        this.invitations.open(scope, 'caller', scope.questionID);
        this.turns.open(scope, 'caller', scope.questionID);
      });
      onCleanup(() => {
        this.$room.set(undefined);
        this.invitations.close();
        this.turns.close();
      });
    });
    effect(() => {
      const room = this.$room();
      if (room && !this.roomCurrent(room)) this.$room.set(undefined);
    });
  }

  protected async accept(body: CallInPromptBody | undefined): Promise<void> {
    const scope = this.scope();
    if (
      body &&
      (await this.turns.accept(body, () => this.invitations.acceptance())) &&
      this.scope() === scope &&
      scope.current()
    ) {
      void this.invitations.refresh();
    }
  }

  protected extend(): void {
    if (
      !this.turns.$busy() &&
      !this.turns.$acceptPending() &&
      this.turns.$turn() === null
    ) {
      void this.invitations.extend();
    }
  }

  protected async openRoom(turn: CallInTurn): Promise<void> {
    const scope = this.scope();
    if (
      this.$room() ||
      !this.turns.entryAllowed(turn.questionID, turn.promptID)
    )
      return;
    if (
      !(await this.turns.refresh()) ||
      this.scope() !== scope ||
      !this.turns.entryAllowed(turn.questionID, turn.promptID)
    )
      return;
    const room: RoomSession = {
      questionID: turn.questionID,
      promptID: turn.promptID,
      enter: createShowRoomEntry(this.roomAdmission, scope.code, () =>
        this.roomCurrent(room),
      ),
    };
    this.$room.set(room);
  }

  protected roomCurrent(room: RoomSession): boolean {
    return (
      this.$room() === room &&
      !!this.turns.$activeTurn() &&
      this.turns.entryAllowed(room.questionID, room.promptID)
    );
  }
}
