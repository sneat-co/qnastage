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
import { toSignal } from '@angular/core/rxjs-interop';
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
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';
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
 * Exit: Back to the show (closes the room); Decline leaves the normal page.
 */
@Component({
  selector: 'askstage-guest-backstage',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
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
        [captionCode]="code()"
        backLabel="Back to the show"
        description="You are backstage. The live stream does not show you until the host puts you on stage; viewers the host invited into the call can see and hear you."
        (closed)="$open.set(false)"
      />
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
            } @else if ($consent() !== undefined) {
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
                  backstage first; the live stream does not show you until the
                  host puts you on stage.</ion-label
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
    }
  `,
})
export class GuestBackstageComponent {
  readonly code = input.required<string>();
  readonly signedIn = input(false);
  private readonly source = inject(GuestInviteSource);
  private readonly admission = inject(SneatRoomAdmissionSource);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly life = new AbortController();
  protected readonly notice = CALLER_BROADCAST_NOTICE;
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
