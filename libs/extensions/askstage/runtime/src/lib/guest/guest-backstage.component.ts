import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { toSignal } from '@angular/core/rxjs-interop';
import { NgTemplateOutlet } from '@angular/common';
import { ActivatedRoute, Router } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { loginRedirectPath } from '@sneat/auth-core';
import { map } from 'rxjs';
import { errorText } from '../api-errors';
import { ASKSTAGE_BROADCAST_CONSENT_SOURCE } from '../call-in/broadcast-consent-source';
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';
import { RoomCallHub } from '../captions/room-call';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { createShowRoomEntry } from '../room/show-room-entry';
import { ShowRoomPanelComponent } from '../room/show-room-panel.component';
import { MyCaptionComponent } from '../captions/my-caption.component';
import type { CaptionState } from '../captions/caption-source';
import {
  GuestInviteSource,
  type GuestInviteRef,
  type GuestInviteView,
} from './guest-invite-source';

const CLOSED_TEXT: Partial<Record<GuestInviteView['status'], string>> = {
  revoked: 'This invite is no longer valid. Ask the host for a new link.',
  expired: 'This invite has expired. Ask the host for a new link.',
  claimed:
    'Someone else already used this invite. Ask the host for your own link.',
};

/** How often a guest in the room checks whether they are on stage (N7). */
export const GUEST_STAGE_POLL_MS = 5000;

const WITHDRAW_FAILED =
  'Could not confirm that your withdrawal was saved. Your camera and microphone stay off. Retry the withdrawal.';
const REMOVED =
  'The host removed you from this show. You can no longer join backstage.';

/**
 * A show guest on the show page (R7.1a, R7.4a, R6.7). The guest stays on
 * /show/{code} throughout: the invite is the page's `invite` and `pin` query.
 * Entry: the host's guest link, /show/{code}?invite=…&pin=…, or the show page
 * of someone who already accepted (my_show_participation `guest`).
 * Steps: sign in (login returns to the same link) → Accept or Decline → the
 * invite query is dropped (replaceUrl) → Backstage: agree to be broadcast,
 * then Join backstage. In the call the guest has camera and microphone and
 * no producer controls; viewers cannot see or hear them until the host puts
 * them on stage, and never without the broadcast "yes".
 * In the room the page checks every few seconds whether the host has the
 * guest on stage (my_guest_stage): when the host takes them off, camera and
 * microphone go off and stay off until the host puts them back on (N7).
 * Withdraw broadcast consent (N8): camera and microphone go off first, then
 * the request; once saved the room closes and the consent notice returns.
 * Exit: Back to the show (closes the room); Decline leaves the normal page.
 */
@Component({
  selector: 'askstage-guest-backstage',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    NgTemplateOutlet,
    IonButton,
    IonCard,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSpinner,
    ShowRoomPanelComponent,
    MyCaptionComponent,
  ],
  template: `
    @if ($open()) {
      <askstage-show-room-panel
        [requestEntry]="entry()"
        [showCode]="code()"
        [captionCode]="code()"
        backLabel="Back to the show"
        description="You are backstage. Viewers cannot see or hear you until the host puts you on stage."
        (closed)="$open.set(false)"
      />
      <ion-list lines="none">
        <ng-container *ngTemplateOutlet="withdrawItem" />
      </ion-list>
    } @else if ($invite() || $guest()) {
      <ion-card data-test="guest-backstage">
        <ion-item-divider color="light">
          <ion-label
            ><h2>
              {{ $guest() ? 'Backstage' : 'You are invited' }}
            </h2></ion-label
          >
        </ion-item-divider>
        <ion-list lines="none">
          @if ($guest()) {
            @if ($consent() === 'yes') {
              <ion-item>
                <ion-label class="ion-text-wrap"
                  >You are a guest of this show. Join early to check your camera
                  and microphone; you go on air when the host puts you on
                  stage.</ion-label
                >
                <ion-button
                  slot="end"
                  data-test="join-backstage"
                  [disabled]="$captionState() === 'rejected-by-user'"
                  (click)="$open.set(true)"
                  >Join backstage</ion-button
                >
              </ion-item>
              <askstage-my-caption
                [code]="code()"
                (stateChange)="$captionState.set($event?.state)"
              />
              <ng-container *ngTemplateOutlet="withdrawItem" />
            } @else if ($consent() !== undefined) {
              @if ($withdrawn()) {
                <ion-item>
                  <ion-note class="ion-text-wrap" data-test="guest-withdrawn"
                    >You withdrew your broadcast consent. The host cannot put
                    you on air. To take part again, agree below.</ion-note
                  >
                </ion-item>
              }
              <ion-item>
                <ion-label class="ion-text-wrap">
                  <h3>{{ notice.heading }}</h3>
                  <p>{{ notice.live }}</p>
                  <p>{{ notice.replay }}</p>
                </ion-label>
              </ion-item>
              <ion-item>
                <ion-button
                  data-test="guest-consent"
                  [disabled]="$busy()"
                  (click)="agree()"
                  >{{ notice.text }}</ion-button
                >
              </ion-item>
            }
          } @else if (!signedIn()) {
            <ion-item>
              <ion-label class="ion-text-wrap"
                >The host invited you as a guest of this show. Sign in to accept
                the invite.</ion-label
              >
              <ion-button
                slot="end"
                data-test="guest-sign-in"
                (click)="signIn()"
                >Sign in</ion-button
              >
            </ion-item>
          } @else if ($view(); as v) {
            @if (
              v.status === 'pending' || (v.status === 'accepted' && v.mine)
            ) {
              <ion-item>
                <ion-label class="ion-text-wrap"
                  >The host invited you as a guest of this show. You will join
                  backstage first; viewers cannot see or hear you until the host
                  puts you on stage.</ion-label
                >
              </ion-item>
              <ion-item>
                <ion-button
                  data-test="accept-guest-invite"
                  [disabled]="$busy()"
                  (click)="answer(true)"
                  >Accept</ion-button
                >
                @if (v.status === 'pending') {
                  <ion-button
                    fill="outline"
                    color="medium"
                    data-test="decline-guest-invite"
                    [disabled]="$busy()"
                    (click)="answer(false)"
                    >Decline</ion-button
                  >
                }
              </ion-item>
            } @else if (v.status === 'declined' && v.mine) {
              <ion-item>
                <ion-note class="ion-text-wrap" data-test="guest-declined"
                  >You declined this invite.</ion-note
                >
              </ion-item>
            } @else {
              <ion-item>
                <ion-note
                  class="ion-text-wrap"
                  data-test="guest-invite-closed"
                  >{{ closedText(v.status) }}</ion-note
                >
              </ion-item>
            }
          }
          @if ($busy()) {
            <ion-item><ion-spinner name="dots" /></ion-item>
          }
          @if ($removed()) {
            <ion-item>
              <ion-note class="ion-text-wrap" data-test="guest-removed">{{
                removedText
              }}</ion-note>
            </ion-item>
          }
          @if ($problem(); as p) {
            <ion-item color="danger">
              <ion-label
                class="ion-text-wrap"
                role="alert"
                data-test="guest-problem"
                >{{ p }}</ion-label
              >
            </ion-item>
          }
        </ion-list>
      </ion-card>
    } @else if ($removed()) {
      <ion-note class="ion-text-wrap" data-test="guest-removed">{{
        removedText
      }}</ion-note>
    }
    <ng-template #withdrawItem>
      @if ($guest() && $consent() === 'yes') {
        <ion-item>
          <ion-button
            fill="outline"
            color="medium"
            data-test="guest-withdraw"
            [disabled]="$withdrawing()"
            (click)="withdraw()"
            >{{
              $withdrawProblem()
                ? 'Retry broadcast withdrawal'
                : 'Withdraw broadcast consent'
            }}</ion-button
          >
        </ion-item>
        @if ($withdrawProblem(); as p) {
          <ion-item color="danger">
            <ion-label
              class="ion-text-wrap"
              role="alert"
              data-test="guest-withdraw-problem"
              >{{ p }}</ion-label
            >
          </ion-item>
        }
      }
    </ng-template>
  `,
})
export class GuestBackstageComponent {
  readonly code = input.required<string>();
  readonly signedIn = input(false);
  private readonly source = inject(GuestInviteSource);
  private readonly admission = inject(SneatRoomAdmissionSource);
  private readonly hub = inject(RoomCallHub);
  private readonly consentSource = inject(ASKSTAGE_BROADCAST_CONSENT_SOURCE);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly life = new AbortController();
  protected readonly notice = CALLER_BROADCAST_NOTICE;
  protected readonly removedText = REMOVED;
  private readonly $query = toSignal(
    this.route.queryParamMap.pipe(
      map((q) => ({ invite: q.get('invite') ?? '', pin: q.get('pin') ?? '' })),
    ),
    { initialValue: { invite: '', pin: '' } },
  );
  protected readonly $invite = computed<GuestInviteRef | undefined>(() => {
    const { invite, pin } = this.$query();
    return invite && pin
      ? { code: this.code(), inviteID: invite, pin }
      : undefined;
  });
  protected readonly $view = signal<GuestInviteView | undefined>(undefined);
  protected readonly $guest = signal(false);
  protected readonly $consent = signal<string | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $problem = signal('');
  protected readonly $open = signal(false);
  /** The last stage answer in this room: undefined until the first. */
  private readonly $onStage = signal<boolean | undefined>(undefined);
  protected readonly $withdrawing = signal(false);
  protected readonly $withdrawProblem = signal('');
  protected readonly $withdrawn = signal(false);
  /** The host removed this guest (my_guest_stage answered 403). */
  protected readonly $removed = signal(false);
  /** Join waits while the guest rejected the host's caption (R4d/R4e). */
  protected readonly $captionState = signal<CaptionState | undefined>(
    undefined,
  );

  constructor() {
    inject(DestroyRef).onDestroy(() => this.life.abort());
    effect(() => {
      const code = this.code();
      const signedIn = this.signedIn();
      const invite = this.$invite();
      untracked(() => void this.load(code, signedIn, invite));
    });
    // N7: while the guest is in the room, follow whether they are on stage.
    effect((onCleanup) => {
      if (!this.$open() || !this.$guest() || !this.signedIn()) return;
      const code = this.code();
      this.$onStage.set(undefined);
      const abort = new AbortController();
      // One check at a time: a slow answer never races a newer one (an
      // older "on stage" landing last would release the hold).
      let checking = false;
      const tick = () => {
        if (checking) return;
        checking = true;
        void this.checkStage(code, abort.signal).finally(() => {
          checking = false;
        });
      };
      tick();
      const timer = setInterval(tick, GUEST_STAGE_POLL_MS);
      onCleanup(() => {
        clearInterval(timer);
        abort.abort();
        // The take-off narrowed only this backstage call: once it closes the
        // hold ends, so it never reaches a later room (a call-in room on the
        // same show keeps same-show holds, RoomCallHub.useShow).
        this.hub.releaseMedia(code, 'offstage');
      });
    });
  }

  /**
   * One stage check. Off stage after being on: camera and microphone go off
   * and stay off (the room says why) until the host puts the guest back on.
   * A 403: the host removed the guest, so the room closes. Any other failure
   * waits for the next check. A hidden tab skips the check.
   */
  private async checkStage(code: string, signal: AbortSignal): Promise<void> {
    if (typeof document !== 'undefined' && document.hidden) return;
    let onStage: boolean;
    try {
      onStage = await this.source.myStage(code, signal);
    } catch (e) {
      if (signal.aborted || !this.current(code)) return;
      if (e instanceof HttpErrorResponse && e.status === 403) {
        this.hub.releaseMedia(code, 'offstage');
        this.$removed.set(true);
        this.$open.set(false);
        this.$guest.set(false);
      }
      return;
    }
    if (signal.aborted || !this.current(code)) return;
    const before = this.$onStage();
    this.$onStage.set(onStage);
    if (onStage) this.hub.releaseMedia(code, 'offstage');
    else if (before === true) this.hub.holdMediaOff(code, 'offstage');
  }

  /**
   * N8: withdraw broadcast consent. Narrow first (L68): camera and
   * microphone go off in the call before the request and stay off until the
   * server confirms it; a failure keeps them off and offers a retry.
   */
  protected async withdraw(): Promise<void> {
    const code = this.code();
    if (this.$withdrawing()) return;
    this.hub.holdMediaOff(code, 'withdrawal');
    this.$withdrawing.set(true);
    this.$withdrawProblem.set('');
    try {
      const a = await this.consentSource.withdraw(code, this.life.signal);
      const consent = (a as { consent?: unknown } | null)?.consent;
      if (consent !== 'withdrawn' && consent !== 'absent') throw Error();
      // Saved: the hold ends even if the guest has left this show's page
      // meanwhile (releaseMedia is scoped by code).
      this.hub.releaseMedia(code, 'withdrawal');
      if (!this.current(code)) return;
      this.$consent.set(consent);
      this.$withdrawn.set(true);
      this.$open.set(false);
    } catch {
      if (this.current(code)) this.$withdrawProblem.set(WITHDRAW_FAILED);
    } finally {
      if (!this.life.signal.aborted) this.$withdrawing.set(false);
    }
  }

  /** One entry per code: a different show remounts the room. */
  protected readonly entry = computed(() =>
    createShowRoomEntry(
      this.admission,
      this.code(),
      () => this.$open() && this.signedIn(),
    ),
  );

  protected closedText(status: GuestInviteView['status']): string {
    return CLOSED_TEXT[status] ?? 'This invite is not valid.';
  }

  private current(code: string): boolean {
    return this.code() === code && !this.life.signal.aborted;
  }

  private async load(
    code: string,
    signedIn: boolean,
    invite: GuestInviteRef | undefined,
  ): Promise<void> {
    this.$view.set(undefined);
    this.$problem.set('');
    this.$removed.set(false);
    this.$withdrawn.set(false);
    this.$withdrawProblem.set('');
    if (!signedIn) {
      this.$guest.set(false);
      return;
    }
    try {
      const guest = await this.source.isGuest(code, this.life.signal);
      if (!this.current(code)) return;
      this.$guest.set(guest);
      if (guest) {
        if (invite) this.dropInvite();
        await this.loadConsent(code);
        return;
      }
    } catch {
      // Not a guest (or the show is not public yet): fall through to the invite.
    }
    if (!invite) return;
    try {
      const view = await this.source.view(invite, this.life.signal);
      if (this.current(code)) this.$view.set(view);
    } catch (e) {
      if (this.current(code))
        this.$problem.set(errorText(e, 'This invite link is not valid.'));
    }
  }

  private async loadConsent(code: string): Promise<void> {
    try {
      const consent = await this.source.myConsent(code, this.life.signal);
      if (this.current(code)) this.$consent.set(consent);
    } catch {
      if (this.current(code)) this.$consent.set('absent');
    }
  }

  /** The invite is used: keep the guest on /show/{code} without its query. */
  private dropInvite(): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { invite: null, pin: null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  protected signIn(): void {
    this.router
      .navigateByUrl(loginRedirectPath(this.router.url))
      .catch(console.error);
  }

  protected async answer(accept: boolean): Promise<void> {
    const invite = this.$invite();
    if (!invite || this.$busy()) return;
    await this.run(
      async () => {
        const v = await this.source.answer(invite, accept, this.life.signal);
        this.$view.set(v);
        if (accept) {
          this.$guest.set(true);
          this.dropInvite();
          await this.loadConsent(invite.code);
        }
      },
      accept
        ? 'The invite could not be accepted. Try again.'
        : 'The invite could not be declined. Try again.',
    );
  }

  protected async agree(): Promise<void> {
    await this.run(async () => {
      const a = await this.source.consent(
        this.code(),
        this.notice.wording,
        this.life.signal,
      );
      if (a?.consent !== 'yes') throw new Error();
      // Agreeing again is the guest's own choice to be seen and heard.
      this.hub.releaseMedia(this.code(), 'withdrawal');
      this.$withdrawn.set(false);
      this.$withdrawProblem.set('');
      this.$consent.set('yes');
    }, 'Your answer could not be saved. Try again.');
  }

  private async run(fn: () => Promise<void>, failure: string): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set(true);
    this.$problem.set('');
    try {
      await fn();
    } catch (e) {
      if (this.life.signal.aborted) return;
      this.$problem.set(errorText(e, failure));
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
