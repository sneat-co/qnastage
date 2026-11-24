import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import {
  MeetingRoomComponent,
  MEETING_ROOM_LABELS_EN,
  type IMeetingRoomEntry,
} from '@sneat/extension-meetingus-ui';
import { provideDailyRoomAdapter } from '@sneat/extension-meetingus-ui/daily';
import { errorCode, errorText, viewerLimitText } from '../api-errors';
import type { RoomAdmissionResponse } from '../room/room-admission-source';
import { createShowRoomEntry } from '../room/show-room-entry';
import {
  FollowUpSource,
  defaultThanks,
  isTemporaryFollowUpFailure,
  withFollowUpDeadline,
  type FollowUpStatus,
  type GrantableRole,
  type TransferBody,
} from './follow-up-source';

interface Visit {
  id: string;
  version: number;
}
interface RoomSession {
  id: string;
  name: string;
  device: string;
  attempt?: Promise<RoomAdmissionResponse>;
  firstReadAfterRefusal?: number;
  initialVersion: number;
  activeVersion: number;
  enter: (signal: AbortSignal) => Promise<IMeetingRoomEntry>;
}

@Component({
  selector: 'qnastage-follow-up-board',
  imports: [IonButton, MeetingRoomComponent],
  providers: [provideDailyRoomAdapter()],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './follow-up-board.component.html',
  styleUrl: './follow-up-board.component.scss',
})
export class FollowUpBoardComponent implements OnInit {
  readonly code = input.required<string>();
  readonly sameActor = input.required<() => boolean>();
  private admittedVisit?: Visit;
  private readonly api = inject(FollowUpSource);
  private readonly doc = inject(DOCUMENT);
  private readonly life = new AbortController();
  private readonly destroy = inject(DestroyRef);
  private readonly unsettledClaims = new Set<RoomSession>();
  private readsStarted = 0;
  private reading?: AbortController;
  private timer?: ReturnType<typeof setTimeout>;
  protected readonly data = signal<FollowUpStatus | undefined>(undefined);
  protected readonly error = signal('');
  protected readonly feedback = signal('');
  protected readonly busy = signal(false);
  protected readonly selected = signal<readonly string[]>([]);
  protected readonly destination = signal('');
  protected readonly name = signal('');
  protected readonly thanks = signal<string | undefined>(undefined);
  protected readonly contact = signal('');
  protected readonly grantRole = signal<GrantableRole>('follow-upper');
  protected readonly defaultThanks = defaultThanks;
  protected readonly labels = MEETING_ROOM_LABELS_EN;
  protected readonly session = signal<RoomSession | undefined>(undefined);
  protected readonly closingClaim = signal<RoomSession | undefined>(undefined);
  private lastTransfer?: { body: string; id: string };
  private leavePending?: Visit;
  protected readonly canSend = computed(() => {
    const v = this.data();
    return (
      !!v?.canTransfer &&
      !this.busy() &&
      this.selected().length > 0 &&
      (this.destination()
        ? v.rooms.some((r) => r.id === this.destination())
        : this.name().trim() !== '' && [...this.name().trim()].length <= 60)
    );
  });
  protected readonly canSaveThanks = computed(
    () =>
      this.data()?.canEditThanks &&
      !this.busy() &&
      this.thanks() !== undefined &&
      [...(this.thanks() ?? '')].length <= 300,
  );
  ngOnInit() {
    const visibility = () => {
      if (this.doc.visibilityState === 'visible') void this.refresh();
      else clearTimeout(this.timer);
    };
    this.doc.addEventListener('visibilitychange', visibility);
    this.destroy.onDestroy(() => {
      this.life.abort();
      const room = this.session();
      if (room?.attempt && !this.admittedVisit) this.unsettledClaims.add(room);
      if (this.unsettledClaims.size && this.sameActor()())
        void this.releaseClaimsAfterNavigation([...this.unsettledClaims]);
      // The widget disconnects this device on navigation. Keep the confirmed
      // invitation for refresh and other tabs until the participant chooses Leave.
      this.reading?.abort();
      clearTimeout(this.timer);
      this.doc.removeEventListener('visibilitychange', visibility);
    });
    void this.refresh();
  }
  private async releaseClaimsAfterNavigation(claims: RoomSession[]) {
    try {
      await Promise.allSettled(claims.map((claim) => claim.attempt));
      if (!this.sameActor()()) return;
      await withFollowUpDeadline(10000, undefined, async (signal) => {
        const state = await this.api.status(this.code(), signal);
        const claim = claims.find((candidate) =>
          this.matchesClaim(candidate, state),
        );
        if (this.sameActor()() && claim)
          await this.api.leave(
            this.code(),
            claim.id,
            claim.activeVersion,
            signal,
          );
      });
    } catch {
      /* The authenticated status page still offers Leave after reconnect. */
    }
  }
  private matchesClaim(claim: RoomSession, state: FollowUpStatus) {
    return (
      state.placementVersion === claim.activeVersion &&
      state.invitation?.roomID === claim.id &&
      state.invitation.entryRequestID === claim.device
    );
  }
  protected backToQueue() {
    this.closingClaim.set(undefined);
    this.feedback.set('We will keep checking your previous room request.');
  }
  private settleClaims(state: FollowUpStatus, readNumber: number) {
    for (const claim of this.unsettledClaims) {
      const matches = this.matchesClaim(claim, state);
      const declined =
        claim.firstReadAfterRefusal !== undefined &&
        readNumber >= claim.firstReadAfterRefusal &&
        state.placementVersion === claim.initialVersion;
      if (!declined && state.placementVersion < claim.activeVersion) continue;
      this.unsettledClaims.delete(claim);
      if (this.closingClaim() === claim) {
        this.closingClaim.set(undefined);
        if (!matches)
          this.feedback.set(
            declined
              ? 'Room entry was declined. You can select another room.'
              : 'The private placement changed. Check your current invitation.',
          );
      }
      if (matches && !this.leavePending) {
        this.leavePending = { id: claim.id, version: claim.activeVersion };
        queueMicrotask(() => void this.leave(claim.id, claim.activeVersion));
      }
    }
  }
  async refresh() {
    if (
      this.life.signal.aborted ||
      !this.sameActor()() ||
      this.reading ||
      this.busy()
    )
      return;
    clearTimeout(this.timer);
    const op = new AbortController();
    this.reading = op;
    const readNumber = ++this.readsStarted;
    let repeat = true;
    try {
      const next = await this.api.status(this.code(), op.signal);
      if (op.signal.aborted || !this.sameActor()()) return;
      const previous = this.data();
      if (
        previous &&
        previous.stageVersion !== next.stageVersion &&
        this.selected().length
      ) {
        this.selected.set([]);
        this.feedback.set('The stage changed. Select the callers again.');
      }
      this.selected.update((ids) =>
        ids.filter(
          (id) => next.canTransfer && next.onAir.some((p) => p.id === id),
        ),
      );
      if (
        this.destination() &&
        !next.rooms.some((r) => r.id === this.destination())
      ) {
        this.destination.set('');
        this.selected.set([]);
      }
      if (next.leavingRoomID) {
        this.leavePending = {
          id: next.leavingRoomID,
          version: next.placementVersion,
        };
        this.session.set(undefined);
      }
      if (
        this.leavePending &&
        this.leavePending.version !== next.placementVersion &&
        !next.leavingRoomID
      )
        this.leavePending = undefined;
      this.data.set(next);
      this.settleClaims(next, readNumber);
      this.error.set('');
      const room = this.session();
      if (
        room &&
        (!this.allowed(room.id) ||
          (next.placementVersion !== room.initialVersion &&
            !(
              next.placementVersion === room.activeVersion &&
              next.invitation?.roomID === room.id
            )) ||
          (this.admittedVisit &&
            (next.invitation?.roomID !== room.id ||
              next.placementVersion !== this.admittedVisit.version)))
      ) {
        this.admittedVisit = undefined;
        this.session.set(undefined);
      }
    } catch (error) {
      if (op.signal.aborted || !this.sameActor()()) return;
      const status =
        error instanceof HttpErrorResponse ? error.status : undefined;
      const temporary = isTemporaryFollowUpFailure(error);
      repeat = temporary;
      const denied = status === 401 || status === 403 || status === 404;
      if (!temporary || !this.admittedVisit || !this.session()) {
        this.data.set(undefined);
        this.session.set(undefined);
        this.admittedVisit = undefined;
        this.selected.set([]);
      }
      if (denied) {
        this.leavePending = undefined;
        this.closingClaim.set(undefined);
        this.unsettledClaims.clear();
      }
      this.error.set(
        denied
          ? 'You no longer have access to this private follow-up.'
          : temporary
            ? 'Private follow-up status is unavailable. Retrying…'
            : 'Could not confirm your private follow-up status. Check again.',
      );
    } finally {
      if (this.reading === op) this.reading = undefined;
      if (
        repeat &&
        !this.life.signal.aborted &&
        !this.busy() &&
        this.doc.visibilityState !== 'hidden'
      ) {
        this.timer = setTimeout(() => void this.refresh(), 8000);
      }
    }
  }
  toggle(id: string) {
    if (this.busy() || !this.data()?.onAir.some((p) => p.id === id)) return;
    this.selected.update((ids) =>
      ids.includes(id) ? ids.filter((i) => i !== id) : [...ids, id],
    );
  }
  private allowed(id: string) {
    const d = this.data();
    return (
      !!d &&
      (d.invitation?.roomID === id ||
        (d.canFollowUp && !d.invitation && d.rooms.some((r) => r.id === id)))
    );
  }
  private async act(fn: (s: AbortSignal) => Promise<void>, failure: string) {
    if (this.busy() || this.life.signal.aborted || !this.sameActor()()) return;
    clearTimeout(this.timer);
    this.reading?.abort();
    this.reading = undefined;
    this.busy.set(true);
    this.error.set('');
    this.feedback.set('');
    try {
      await fn(this.life.signal);
    } catch (e) {
      if (!this.life.signal.aborted) this.error.set(errorText(e, failure));
    } finally {
      this.busy.set(false);
      if (!this.life.signal.aborted) {
        if (!this.error()) await this.refresh();
        else this.timer = setTimeout(() => void this.refresh(), 8000);
      }
    }
  }
  async transfer() {
    const board = this.data();
    if (!board || !this.canSend()) return;
    const body = {
      code: this.code(),
      stageVersion: board.stageVersion,
      participantIDs: [...this.selected()].sort(),
      ...(this.destination()
        ? { roomID: this.destination() }
        : { newRoomName: this.name().trim() }),
    };
    const key = JSON.stringify(body);
    if (this.lastTransfer?.body !== key)
      this.lastTransfer = { body: key, id: crypto.randomUUID() };
    const req: TransferBody = { ...body, requestID: this.lastTransfer.id };
    await this.act(async (s) => {
      const answer = await this.api.transfer(req, s);
      s.throwIfAborted();
      if (!answer?.roomID) throw Error();
      this.selected.set([]);
      this.name.set('');
      this.destination.set(answer.roomID);
      this.feedback.set('Private follow-up invitations sent.');
      this.lastTransfer = undefined;
    }, 'The transfer could not be confirmed. Refresh the stage or retry the same selection.');
  }
  async grant() {
    const id = this.contact().trim();
    if (!id || !this.data()?.canGrantFollowUpper) return;
    const role = this.grantRole();
    await this.act(async (s) => {
      let a;
      try {
        a = await this.api.grant(this.code(), id, s, role);
      } catch (e) {
        if (errorCode(e) === 'viewer_limit') {
          this.error.set(viewerLimitText(!!this.data()?.demo));
          return;
        }
        throw e;
      }
      s.throwIfAborted();
      if (a?.contactID !== id || a.role !== role) throw Error();
      this.contact.set('');
      this.feedback.set(
        role === 'viewer'
          ? 'Viewer role assigned. They can watch inside the call.'
          : 'Follow-upper role assigned.',
      );
    }, 'The role could not be assigned. Check the space contact ID and your permission to assign roles.');
  }
  protected setGrantRole(value: string) {
    this.grantRole.set(value === 'viewer' ? 'viewer' : 'follow-upper');
  }
  async saveThanks() {
    if (!this.canSaveThanks()) return;
    const message = (this.thanks() ?? '').trim();
    await this.act(async (s) => {
      if (!(await this.api.thanks(this.code(), message, s))?.ok) throw Error();
      s.throwIfAborted();
      this.thanks.set(undefined);
      this.feedback.set('Thank-you message saved.');
    }, 'Your message could not be saved. Please try again.');
  }
  open(id: string, name: string) {
    const state = this.data();
    if (
      !state ||
      this.busy() ||
      this.closingClaim() ||
      this.leavePending ||
      !this.allowed(id)
    )
      return;
    const initialVersion = state.placementVersion;
    const activeVersion =
      state.invitation?.roomID === id ? initialVersion : initialVersion + 1;
    const device = crypto.randomUUID();
    const current = () =>
      this.session() === room &&
      !this.life.signal.aborted &&
      this.sameActor()() &&
      this.allowed(id);
    const room: RoomSession = {
      id,
      name,
      device,
      initialVersion,
      activeVersion,
      enter: createShowRoomEntry(
        {
          enter: async (_req, s) => {
            const signal = s ?? this.life.signal;
            // Closing the media widget aborts its local join immediately. Keep
            // the originating claim observable so a committed pending visit can be released.
            room.attempt = withFollowUpDeadline(
              65000,
              this.life.signal,
              (signal) =>
                this.api.enter(this.code(), id, device, initialVersion, signal),
            );
            const pass = await room.attempt.catch((error) => {
              const refusal = errorCode(error);
              if (
                refusal &&
                [
                  'forbidden',
                  'stale',
                  'bad_request',
                  'invalid_state',
                  'show_ended',
                  'show_not_found',
                  'unauthenticated',
                ].includes(refusal)
              )
                room.firstReadAfterRefusal = this.readsStarted + 1;
              throw error;
            });
            signal.throwIfAborted();
            if (pass?.outcome === 'admitted') {
              const confirmed = await this.api.status(this.code(), signal);
              if (
                !current() ||
                confirmed.placementVersion !== activeVersion ||
                confirmed.invitation?.roomID !== id ||
                confirmed.leavingRoomID
              )
                throw new Error('The private placement changed');
              this.admittedVisit = { id, version: confirmed.placementVersion };
              this.data.set(confirmed);
            }
            return pass;
          },
        },
        this.code(),
        current,
      ),
    };
    this.session.set(room);
  }
  async closeRoom(room: RoomSession) {
    if (this.session() !== room) return;
    const visit =
      this.admittedVisit ??
      (room.initialVersion === room.activeVersion
        ? { id: room.id, version: room.initialVersion }
        : undefined);
    this.session.set(undefined);
    if (visit) {
      await this.leave(visit.id, visit.version);
      return;
    }
    if (room.attempt) {
      // An organiser's first entry commits its role before asking for media,
      // including when the provider returns pending or the HTTP reply is lost.
      this.unsettledClaims.add(room);
      this.closingClaim.set(room);
      await room.attempt.catch(() => undefined);
    }
    await this.refresh();
  }
  async leave(id: string, version: number) {
    const state = this.data();
    const recover =
      this.leavePending?.id === id && this.leavePending.version === version;
    if (
      this.busy() ||
      (!recover &&
        !(
          state?.invitation?.roomID === id && state.placementVersion === version
        ))
    )
      return;
    this.session.set(undefined);
    this.leavePending = { id, version };
    await this.act(async (s) => {
      if (!(await this.api.leave(this.code(), id, version, s))?.ok)
        throw Error();
      s.throwIfAborted();
      this.leavePending = undefined;
      this.admittedVisit = undefined;
      this.feedback.set('You left private follow-up.');
    }, 'Your devices are off. Leaving could not be confirmed. Please retry.');
  }
  protected pendingLeave() {
    return this.leavePending;
  }
}
