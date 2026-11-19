import {
  ChangeDetectionStrategy,
  Component,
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
import { errorText } from '../api-errors';
import {
  GuestInviteSource,
  guestInviteUrl,
  type GuestInvite,
  type ShowGuests,
} from './guest-invite-source';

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
  selector: 'askstage-host-guests',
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
            [disabled]="$busy()"
            (click)="create()"
            >Create invite link</ion-button
          >
          @if ($busy()) {
            <ion-spinner slot="end" name="dots" />
          }
        </ion-item>
        @if ($list(); as list) {
          @for (g of list.guests; track g.contactID) {
            <ion-item data-test="guest-row">
              <ion-label class="ion-text-wrap">
                <h3>{{ g.name || 'Guest' }}</h3>
                <p>Guest</p>
              </ion-label>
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
                  [disabled]="$busy()"
                  (click)="copy(i)"
                  >Copy</ion-button
                >
              }
              @if (i.status === 'pending' || i.status === 'accepted') {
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
  private readonly source = inject(GuestInviteSource);
  private readonly document = inject(DOCUMENT);
  private readonly life = new AbortController();
  protected readonly $busy = signal(false);
  protected readonly $list = signal<ShowGuests | undefined>(undefined);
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

  private urlOf(i: GuestInvite): string {
    return guestInviteUrl(
      this.document.location.origin,
      this.code(),
      i.inviteID,
      i.pin ?? '',
    );
  }

  /** Copies the link; shows it as text too, where the clipboard is blocked. */
  private async share(i: GuestInvite, done: string): Promise<void> {
    const url = this.urlOf(i);
    this.$link.set(url);
    try {
      await this.document.defaultView?.navigator.clipboard.writeText(url);
      this.$message.set(done);
    } catch {
      this.$message.set('Copy the link below and send it to your guest.');
    }
  }

  protected async create(): Promise<void> {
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

  private async run(fn: () => Promise<void>, failure: string): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set(true);
    this.$message.set('');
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
