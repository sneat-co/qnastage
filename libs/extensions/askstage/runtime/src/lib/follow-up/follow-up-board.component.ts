import { DOCUMENT } from '@angular/common';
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
} from '@sneat/ext-meeting';
import { provideDailyRoomAdapter } from '@sneat/ext-meeting/daily';
import { errorText } from '../api-errors';
import { createShowRoomEntry } from '../room/show-room-entry';
import {
  FollowUpSource,
  defaultThanks,
  type FollowUpStatus,
  type TransferBody,
} from './follow-up-source';

@Component({
  selector: 'askstage-follow-up-board',
  imports: [IonButton, MeetingRoomComponent],
  providers: [provideDailyRoomAdapter()],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './follow-up-board.component.html',
  styleUrl: './follow-up-board.component.scss',
})
export class FollowUpBoardComponent implements OnInit {
  readonly code = input.required<string>();
  readonly sameActor = input.required<() => boolean>();
  private attemptedRoom?: string;
  private readonly api = inject(FollowUpSource);
  private readonly doc = inject(DOCUMENT);
  private readonly life = new AbortController();
  private readonly destroy = inject(DestroyRef);
  private readonly device = crypto.randomUUID();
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
  protected readonly defaultThanks = defaultThanks;
  protected readonly labels = MEETING_ROOM_LABELS_EN;
  protected readonly session = signal<
    | {
        id: string;
        name: string;
        enter: (signal: AbortSignal) => Promise<IMeetingRoomEntry>;
      }
    | undefined
  >(undefined);
  private lastTransfer?: { body: string; id: string };
  private leavePending?: string;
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
      if (this.attemptedRoom && this.sameActor()()) {
        // Page navigation destroys Daily locally. Release the server membership
        // only while this is still the identity that requested the pass.
        void this.api
          .leave(this.code(), this.attemptedRoom, AbortSignal.timeout(10000))
          .catch(() => undefined);
      }
      this.reading?.abort();
      clearTimeout(this.timer);
      this.doc.removeEventListener('visibilitychange', visibility);
    });
    void this.refresh();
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
        this.leavePending = next.leavingRoomID;
        this.session.set(undefined);
      }
      this.data.set(next);
      this.error.set('');
      const room = this.session();
      if (room && !this.allowed(room.id)) {
        this.attemptedRoom = undefined;
        this.session.set(undefined);
      }
    } catch {
      if (!op.signal.aborted) {
        this.data.set(undefined);
        this.leavePending = this.attemptedRoom;
        this.session.set(undefined);
        this.selected.set([]);
        this.error.set(
          'Private follow-up status is unavailable. Please try again.',
        );
      }
    } finally {
      if (this.reading === op) this.reading = undefined;
      if (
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
        (d.canFollowUp && d.rooms.some((r) => r.id === id)))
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
    if (!id || !this.data()?.canEditThanks) return;
    await this.act(async (s) => {
      const a = await this.api.grant(this.code(), id, s);
      s.throwIfAborted();
      if (a?.contactID !== id || a.role !== 'follow-upper') throw Error();
      this.contact.set('');
      this.feedback.set('Follow-upper role assigned.');
    }, 'The role could not be assigned. Check the space contact ID and your permission to assign roles.');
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
    if (this.busy() || this.leavePending || !this.allowed(id)) return;
    const current = () =>
      this.session()?.id === id &&
      !this.life.signal.aborted &&
      this.sameActor()() &&
      this.allowed(id);
    this.session.set({
      id,
      name,
      enter: createShowRoomEntry(
        {
          enter: (_req, s) => {
            this.attemptedRoom = id;
            return this.api.enter(
              this.code(),
              id,
              this.device,
              s ?? this.life.signal,
            );
          },
        },
        this.code(),
        current,
      ),
    });
  }
  async leave(id: string) {
    if (this.busy() || (!this.allowed(id) && this.leavePending !== id)) return;
    this.session.set(undefined);
    this.leavePending = id;
    await this.act(async (s) => {
      if (!(await this.api.leave(this.code(), id, s))?.ok) throw Error();
      s.throwIfAborted();
      this.leavePending = undefined;
      this.attemptedRoom = undefined;
      this.feedback.set('You left private follow-up.');
    }, 'Your devices are off. Leaving could not be confirmed. Please retry.');
  }
  protected pendingLeave() {
    return this.leavePending;
  }
}
