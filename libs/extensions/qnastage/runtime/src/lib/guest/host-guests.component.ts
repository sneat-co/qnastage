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
import { DOCUMENT } from '@angular/common';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { errorCode, errorText } from '../api-errors';
import { QNASTAGE_PLANNING_DIALOGS } from '../planning/planning-dialogs';
import {
  GuestInviteSource,
  guestInviteUrl,
  type GuestInvite,
  type ShowGuest,
  type ShowGuests,
} from './guest-invite-source';

/**
 * The "no longer a guest" refusal, keeping the error that revealed it as its
 * cause (the library's ES2020 lib has no Error options argument).
 */
function notAGuest(cause: unknown): Error {
  return Object.assign(new Error('not_a_guest'), { cause });
}

const STATUS_TEXT: Record<GuestInvite['status'], string> = {
  pending: 'Not used yet',
  accepted: 'Accepted',
  declined: 'Declined',
  revoked: 'Revoked',
  expired: 'Expired',
};

/**
 * Guests of a video show, on the host dashboard (R7.1a). The host creates a
 * single-use invite link and sends it to one guest; the guest opens it, signs
 * in, accepts, and joins backstage on the show page with camera and
 * microphone, never on air until the host puts them on stage and they agreed
 * to be broadcast. A pending link can be copied again or revoked; an accepted
 * guest can be removed (they cannot re-enter the call).
 * Entry: the host dashboard of a video show. No exit: it works in place.
 */
@Component({
  selector: 'qnastage-host-guests',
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
  ],
  styles: `
    .consent {
      transition:
        color 0.2s ease,
        opacity 0.2s ease;
    }
    .consent-yes {
      color: var(--ion-color-success-shade, #1a7f37);
      font-weight: 600;
    }
    .consent-wait {
      color: var(--ion-color-warning-shade, #8a6100);
      font-weight: 600;
    }
    @media (prefers-reduced-motion: reduce) {
      .consent {
        transition: none;
      }
    }
  `,
  template: `
    <ion-card data-test="host-guests">
      <ion-item-divider color="light">
        <ion-label><h2>Guests</h2></ion-label>
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-note class="ion-text-wrap"
            >Send each guest their own link. They join backstage to check their
            camera and microphone and go on air only when you put them on
            stage.</ion-note
          >
        </ion-item>
        <ion-item>
          <ion-button
            data-test="create-guest-invite"
            [disabled]="$busy() || !$hasInviteTarget()"
            (click)="create()"
            >Create invite link</ion-button
          >
          @if ($busy()) {
            <ion-spinner slot="end" name="dots" />
          }
        </ion-item>
        @if ($list(); as list) {
          @for (lane of $guestLanes(); track lane.name) {
            <section [attr.aria-label]="lane.name">
              <ion-item-divider color="light">
                <ion-label
                  ><h3>{{ lane.name }}</h3></ion-label
                >
                <ion-note slot="end">{{ lane.guests.length }}</ion-note>
              </ion-item-divider>
              @for (g of lane.guests; track g.contactID) {
                <ion-item data-test="guest-row">
                  <ion-label class="ion-text-wrap">
                    <h3>{{ g.name || 'Guest' }}</h3>
                    @if (g.broadcast === 'yes') {
                      <p data-test="consent-badge" class="consent consent-yes">
                        Agreed to broadcast
                      </p>
                    } @else {
                      <p data-test="consent-badge" class="consent consent-wait">
                        Waiting for consent
                      </p>
                      <p data-test="consent-note">
                        {{
                          g.broadcast === 'withdrawn'
                            ? 'They withdrew consent, so they will not appear on the stream until they agree again.'
                            : 'They will not appear on the stream until they agree.'
                        }}
                      </p>
                    }
                  </ion-label>
                  @if ($staging() === g.contactID) {
                    <ion-spinner
                      slot="end"
                      name="dots"
                      data-test="stage-busy"
                    />
                  }
                  <ion-button
                    slot="end"
                    fill="outline"
                    size="small"
                    data-test="toggle-stage"
                    [disabled]="$busy()"
                    (click)="toggleStage(g)"
                    >{{
                      g.onStage ? 'Take off stage' : 'Put on stage'
                    }}</ion-button
                  >
                  <ion-button
                    slot="end"
                    fill="clear"
                    size="small"
                    data-test="remove-guest"
                    [disabled]="$busy()"
                    (click)="removeGuest(g.contactID)"
                    >Remove</ion-button
                  >
                </ion-item>
              } @empty {
                <ion-item>
                  <ion-note>{{ lane.empty }}</ion-note>
                </ion-item>
              }
            </section>
          }
          @if (list.invites.length) {
            <ion-item-divider color="light">
              <ion-label><h3>Invites</h3></ion-label>
            </ion-item-divider>
          }
          @for (i of list.invites; track i.inviteID) {
            <ion-item data-test="invite-row">
              <ion-label class="ion-text-wrap">
                <h3>Invite link</h3>
                <p>{{ statusText(i.status) }}</p>
              </ion-label>
              @if (i.status === 'pending' && i.pin) {
                <ion-button
                  slot="end"
                  fill="clear"
                  size="small"
                  data-test="copy-invite"
                  [disabled]="$busy() || !$hasInviteTarget()"
                  (click)="copy(i)"
                  >Copy</ion-button
                >
              }
              @if (i.status === 'pending') {
                <ion-button
                  slot="end"
                  fill="clear"
                  size="small"
                  color="medium"
                  data-test="revoke-invite"
                  [disabled]="$busy()"
                  (click)="revoke(i.inviteID)"
                  >Revoke</ion-button
                >
              }
            </ion-item>
          } @empty {
            @if (!list.guests.length) {
              <ion-item>
                <ion-note class="ion-text-wrap">No guests yet.</ion-note>
              </ion-item>
            }
          }
        } @else if ($listProblem()) {
          <ion-item>
            <ion-note class="ion-text-wrap" data-test="guests-list-problem"
              >The guest list is not available right now.</ion-note
            >
          </ion-item>
        }
        @if ($link(); as link) {
          <ion-item data-test="guest-link">
            <ion-label class="ion-text-wrap"
              ><p>{{ link }}</p></ion-label
            >
          </ion-item>
        }
        @if ($message(); as m) {
          <ion-item>
            <ion-label
              class="ion-text-wrap"
              role="status"
              data-test="guests-message"
              >{{ m }}</ion-label
            >
          </ion-item>
        }
        @if ($problem(); as p) {
          <ion-item color="danger">
            <ion-label
              class="ion-text-wrap"
              role="alert"
              data-test="guests-problem"
              >{{ p }}</ion-label
            >
          </ion-item>
        }
      </ion-list>
    </ion-card>
  `,
})
export class HostGuestsComponent {
  readonly code = input.required<string>();
  /** Public show path (e.g. `/ask/{handle}/{slug}`) for guest invite links. */
  readonly publicPath = input<string | undefined>(undefined);
  protected readonly $hasInviteTarget = computed(() => {
    const p = this.publicPath();
    return Boolean(p && /^\/ask\/[^/]+\/[^/]+$/.test(p));
  });
  private readonly source = inject(GuestInviteSource);
  private readonly document = inject(DOCUMENT);
  private readonly dialogs = inject(QNASTAGE_PLANNING_DIALOGS);
  private readonly life = new AbortController();
  protected readonly $busy = signal(false);
  /** The guest whose stage change is in flight. */
  protected readonly $staging = signal('');
  protected readonly $list = signal<ShowGuests | undefined>(undefined);
  protected readonly $guestLanes = computed(() => {
    const guests = this.$list()?.guests;
    if (!guests?.length) return [];
    return [
      {
        name: 'On stage',
        empty: 'Nobody is on stage.',
        guests: guests.filter((guest) => guest.onStage),
      },
      {
        name: 'Backstage',
        empty: 'Nobody is backstage.',
        guests: guests.filter((guest) => !guest.onStage),
      },
    ];
  });
  protected readonly $listProblem = signal(false);
  protected readonly $link = signal('');
  protected readonly $message = signal('');
  protected readonly $problem = signal('');

  constructor() {
    inject(DestroyRef).onDestroy(() => this.life.abort());
    effect(() => {
      const code = this.code();
      untracked(() => void this.refresh(code));
    });
  }

  protected statusText(s: GuestInvite['status']): string {
    return STATUS_TEXT[s] ?? s;
  }

  private async refresh(code: string): Promise<void> {
    try {
      const list = await this.source.list(code, this.life.signal);
      if (this.code() !== code || this.life.signal.aborted) return;
      this.$list.set(list);
      this.$listProblem.set(false);
    } catch {
      if (this.code() !== code || this.life.signal.aborted) return;
      this.$list.set(undefined);
      this.$listProblem.set(true);
    }
  }

  private urlOf(i: GuestInvite): string | undefined {
    const path = this.publicPath();
    if (!path || !/^\/ask\/[^/]+\/[^/]+$/.test(path)) return undefined;
    return guestInviteUrl(
      this.document.location.origin,
      path,
      i.inviteID,
      i.pin ?? '',
    );
  }

  /** Copies the link; shows it as text too, where the clipboard is blocked. */
  private async share(i: GuestInvite, done: string): Promise<void> {
    const url = this.urlOf(i);
    if (!url) {
      this.$problem.set('Show link is not ready yet. Try again in a moment.');
      return;
    }
    this.$link.set(url);
    try {
      await this.document.defaultView?.navigator.clipboard.writeText(url);
      this.$message.set(done);
    } catch {
      this.$message.set('Copy the link below and send it to your guest.');
    }
  }

  protected async create(): Promise<void> {
    if (!this.$hasInviteTarget()) return;
    await this.run(async () => {
      const i = await this.source.create(this.code(), this.life.signal);
      if (!i?.inviteID || !i.pin) throw new Error();
      await this.share(
        i,
        'Invite link copied. Send it to one guest; it works once.',
      );
      await this.refresh(this.code());
    }, 'The invite link could not be created. Try again.');
  }

  protected async copy(i: GuestInvite): Promise<void> {
    this.$problem.set('');
    await this.share(i, 'Invite link copied.');
  }

  protected async revoke(inviteID: string): Promise<void> {
    await this.run(async () => {
      await this.source.revoke(this.code(), inviteID, this.life.signal);
      this.$link.set('');
      this.$message.set('Invite revoked. The link no longer works.');
      await this.refresh(this.code());
    }, 'The invite could not be revoked. Try again.');
  }

  protected async removeGuest(contactID: string): Promise<void> {
    if (this.$busy()) return;
    const ok = await this.dialogs.confirm({
      header: 'Remove this guest?',
      message: 'Removing is permanent for this show',
      confirmText: 'Remove',
      keepText: 'Keep',
    });
    if (!ok || this.life.signal.aborted) return;
    await this.run(async () => {
      const a = await this.source.removeGuest(
        this.code(),
        contactID,
        this.life.signal,
      );
      if (a?.contactID !== contactID) throw new Error();
      this.$message.set('Guest removed. They cannot re-enter the call.');
      await this.refresh(this.code());
    }, 'The guest could not be removed. Try again.');
  }

  /** Puts a guest on (or off) the stage; one retry after a `stale` answer. */
  protected async toggleStage(g: ShowGuest): Promise<void> {
    const want = !g.onStage;
    const name = g.name || 'The guest';
    await this.run(
      async () => {
        this.$staging.set(g.contactID);
        const code = this.code();
        const send = (rev: number) =>
          this.source.setGuestStage(
            code,
            g.contactID,
            want,
            rev,
            this.life.signal,
          );
        let r;
        try {
          r = await send(this.$list()?.stageRev ?? 0);
        } catch (e) {
          const c = errorCode(e);
          if (c === 'guest_not_found') {
            await this.refresh(code);
            throw notAGuest(e);
          }
          if (c !== 'stale') throw e;
          // The stage changed under us: take the new revision and try once more.
          const fresh = await this.source.list(code, this.life.signal);
          this.$list.set(fresh);
          const now = fresh.guests.find((x) => x.contactID === g.contactID);
          if (!now) throw notAGuest(e);
          if (now.onStage === want) {
            this.$message.set(stageDone(name, want));
            return;
          }
          r = await send(fresh.stageRev);
        }
        if (r?.contactID !== g.contactID) throw new Error();
        this.$message.set(stageDone(name, r.onStage));
        await this.refresh(code);
      },
      'The stage could not be changed. Try again.',
      (e) => {
        if (errorCode(e) === 'stage_full')
          return 'The stage is full: at most 6 people can be on air (host, callers and guests together). Take someone off first.';
        if (errorCode(e) === 'invalid_state')
          return 'Guests can go on stage once the show is live.';
        if (errorCode(e) === 'stale')
          return 'The stage kept changing. Check the list and try again.';
        if (e instanceof Error && e.message === 'not_a_guest')
          return 'This person is no longer a guest of the show.';
        return undefined;
      },
    );
  }

  private async run(
    fn: () => Promise<void>,
    failure: string,
    explain?: (e: unknown) => string | undefined,
  ): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set(true);
    this.$message.set('');
    this.$problem.set('');
    try {
      await fn();
    } catch (e) {
      if (this.life.signal.aborted) return;
      this.$problem.set(explain?.(e) ?? errorText(e, failure));
    } finally {
      this.$staging.set('');
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}

function stageDone(name: string, onStage: boolean): string {
  return onStage ? `${name} is on stage.` : `${name} is off stage.`;
}
