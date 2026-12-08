import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, type Observable } from 'rxjs';

/** One guest invite as the host sees it; `pin` only while pending. */
export interface GuestInvite {
  readonly inviteID: string;
  readonly pin?: string;
  readonly status: 'pending' | 'accepted' | 'declined' | 'revoked' | 'expired';
  readonly created?: string;
}

/** A guest's broadcast consent: not given, given, or taken back. */
export type GuestBroadcast = 'yes' | 'absent' | 'withdrawn';

export interface ShowGuest {
  readonly contactID: string;
  readonly name: string;
  readonly onStage: boolean;
  readonly broadcast: GuestBroadcast;
}

/** `POST qnastage/set_guest_stage` answer. */
export interface GuestStageResult {
  readonly contactID: string;
  readonly onStage: boolean;
  readonly rev: number;
  readonly broadcast: GuestBroadcast;
}

/** `GET qnastage/show_guests?code=`: invites (newest first) and current guests. */
export interface ShowGuests {
  readonly invites: readonly GuestInvite[];
  readonly guests: readonly ShowGuest[];
  readonly limit: number;
  /** The stage revision to send back with `set_guest_stage`. */
  readonly stageRev: number;
}

/** What the invited person sees; `claimed` = someone else used the link. */
export interface GuestInviteView {
  readonly status:
    'pending' | 'accepted' | 'declined' | 'revoked' | 'expired' | 'claimed';
  readonly mine?: boolean;
}

/** The invite a guest carries in `/ask/{handle}/{slug}?invite=…&pin=…`. */
export interface GuestInviteRef {
  readonly code: string;
  readonly inviteID: string;
  readonly pin: string;
}

/** The guest link: the public show page with the invite as a query (no new route). */
export function guestInviteUrl(
  origin: string,
  showPath: string,
  inviteID: string,
  pin: string,
): string {
  const q = new URLSearchParams({ invite: inviteID, pin });
  const clean = showPath.replace(/^\/+/, '');
  const path = clean.startsWith('ask/') ? `/${clean}` : `/ask/${encodeURIComponent(clean)}`;
  return `${origin.replace(/\/+$/, '')}${path}?${q}`;
}

/** Guest invites by link (R7.1a) and a guest's broadcast consent (R7.4a). */
@Injectable({ providedIn: 'root' })
export class GuestInviteSource {
  private readonly api = inject(SneatApiService);

  list(code: string, signal: AbortSignal): Promise<ShowGuests> {
    return this.run(
      this.api.get<ShowGuests>(
        'qnastage/show_guests',
        new HttpParams({ fromObject: { code } }),
      ),
      signal,
    );
  }

  create(code: string, signal: AbortSignal): Promise<GuestInvite> {
    return this.run(
      this.api.post<GuestInvite>('qnastage/create_guest_invite', {
        code,
        requestID: crypto.randomUUID(),
      }),
      signal,
    );
  }

  revoke(code: string, inviteID: string, signal: AbortSignal) {
    return this.run(
      this.api.post<{ inviteID: string; status: string }>(
        'qnastage/revoke_guest_invite',
        { code, inviteID },
      ),
      signal,
    );
  }

  /** Removes an accepted guest's role (they cannot re-enter the call). */
  removeGuest(code: string, contactID: string, signal: AbortSignal) {
    return this.run(
      this.api.post<{ contactID: string; role: string }>(
        'qnastage/revoke_staff_role',
        { code, contactID, role: 'guest' },
      ),
      signal,
    );
  }

  /** Puts a guest on, or takes them off, the stage (at most 6 on air). */
  setGuestStage(
    code: string,
    contactID: string,
    onStage: boolean,
    rev: number,
    signal: AbortSignal,
  ): Promise<GuestStageResult> {
    return this.run(
      this.api.post<GuestStageResult>('qnastage/set_guest_stage', {
        code,
        contactID,
        onStage,
        rev,
      }),
      signal,
    );
  }

  view(ref: GuestInviteRef, signal: AbortSignal): Promise<GuestInviteView> {
    return this.run(
      this.api.post<GuestInviteView>('qnastage/guest_invite', ref),
      signal,
    );
  }

  answer(
    ref: GuestInviteRef,
    accept: boolean,
    signal: AbortSignal,
  ): Promise<GuestInviteView> {
    return this.run(
      this.api.post<GuestInviteView>(
        accept
          ? 'qnastage/accept_guest_invite'
          : 'qnastage/decline_guest_invite',
        ref,
      ),
      signal,
    );
  }

  /** The guest's "yes" to being broadcast live, with the caller notice ID. */
  consent(code: string, wording: string, signal: AbortSignal) {
    return this.run(
      this.api.post<{ consent: string }>(
        'qnastage/give_guest_broadcast_consent',
        { code, wording },
      ),
      signal,
    );
  }

  /** `my_show_participation`: whether the signed-in caller is a guest. */
  async isGuest(code: string, signal: AbortSignal): Promise<boolean> {
    const a = await this.run(
      this.api.get<{ guest?: boolean }>(
        'qnastage/my_show_participation',
        new HttpParams({ fromObject: { code } }),
      ),
      signal,
    );
    return a?.guest === true;
  }

  /**
   * `my_guest_stage`: whether the signed-in guest is on the show's stage now
   * (N7). A 403 means the caller is not (or no longer) a guest.
   */
  async myStage(code: string, signal: AbortSignal): Promise<boolean> {
    const a = await this.run(
      this.api.get<{ onStage?: boolean }>(
        'qnastage/my_guest_stage',
        new HttpParams({ fromObject: { code } }),
      ),
      signal,
    );
    return a?.onStage === true;
  }

  /** `my_broadcast_consent`: absent, yes or withdrawn. */
  async myConsent(code: string, signal: AbortSignal): Promise<string> {
    const a = await this.run(
      this.api.get<{ consent?: string }>(
        'qnastage/my_broadcast_consent',
        new HttpParams({ fromObject: { code } }),
      ),
      signal,
    );
    return a?.consent ?? 'absent';
  }

  private run<T>(o: Observable<T>, signal: AbortSignal): Promise<T> {
    return firstValueFrom(o.pipe(takeUntil(fromEvent(signal, 'abort'))));
  }
}
