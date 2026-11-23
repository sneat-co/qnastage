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
import { IonButton } from '@ionic/angular/ion-button';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { applicableLine, OwnCaption, type CaptionRow } from './caption-source';
import { CaptionTick } from './caption-tick';
import { RoomCallHub } from './room-call';

export { CAPTION_POLL_MS } from './caption-tick';

export const SHOWS_AFTER_REJOIN =
  'Your new caption shows on the stream after you rejoin.';

/**
 * The person's caption while in the call (founder 2026-11-19, "Rejoin +
 * Apply now"). The stream keeps the name the entry token carried (F-S1): the
 * line the person joined with is their own name in the call, read from the
 * call at each join (never a later read). A newly AGREED line is pending
 * until this person rejoins: the room's list is renamed at once
 * (setUserName), the note says it shows after a rejoin, and Apply now
 * reconnects only this person with a fresh entry. When the host presses
 * Apply now for them, the client reconnects itself once, and only for a
 * request later than its own entry token. Nothing is applied while the
 * caption is not agreed (while the person rejects the moderator's line a
 * reconnect would be refused entry). Nobody is ever kicked. Without a
 * pending line it shows the person's line: "On the stream as …" only while
 * they are on the picture (a host, or a guest on stage with broadcast
 * consent), else "Your caption: …". The read is shared with "your caption"
 * (OwnCaption: one show_caption read per tick).
 */
@Component({
  selector: 'amastage-caption-rejoin',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonItem, IonLabel],
  template: `
    @if ($pending(); as line) {
      <ion-item lines="none" data-test="caption-rejoin" class="rejoin">
        <ion-label class="ion-text-wrap" role="status">
          <h3>“{{ line }}”</h3>
          <p>{{ note }}</p>
        </ion-label>
        <ion-button
          slot="end"
          size="small"
          data-test="apply-caption-now"
          [disabled]="$busy()"
          (click)="applyNow()"
          >Apply now</ion-button
        >
      </ion-item>
    } @else if ($onStream(); as line) {
      <ion-item lines="none" data-test="caption-on-stream">
        <ion-label class="ion-text-wrap">
          @if ($broadcast()) {
            <p>On the stream as “{{ line }}”</p>
          } @else {
            <p data-test="caption-backstage">Your caption: “{{ line }}”</p>
          }
        </ion-label>
      </ion-item>
    }
  `,
  styles: `
    .rejoin {
      animation: rejoin-in 200ms ease-out;
    }
    @keyframes rejoin-in {
      from {
        opacity: 0;
        transform: translateY(-4px);
      }
    }
  `,
})
export class CaptionRejoinComponent {
  readonly code = input.required<string>();
  private readonly own = inject(OwnCaption);
  private readonly hub = inject(RoomCallHub);
  private readonly life = new AbortController();
  protected readonly note = SHOWS_AFTER_REJOIN;
  /** The join the snapshot below belongs to. */
  private join = 0;
  /** The line this join's entry token carried (the person's name in the call). */
  private joinedLine?: string;
  /** The host's Apply now already acted on. */
  private handledAsk?: string;
  private renamedTo?: string;
  readonly $pending = signal<string | undefined>(undefined);
  /** The line the person is on the stream with (this join's token). */
  readonly $onStream = signal<string | undefined>(undefined);
  /** The person is on the picture now (host, or on stage and broadcast). */
  readonly $broadcast = signal(false);
  readonly $busy = signal(false);

  constructor() {
    const destroy = inject(DestroyRef);
    destroy.onDestroy(() => this.life.abort());
    // Each join (a fresh entry token) takes the line the call shows for the
    // person, once, before any rename.
    effect(() => {
      const joins = this.hub.joins();
      const joined = this.hub.joined();
      const name = this.hub.localName();
      untracked(() => {
        if (!joined) {
          this.$pending.set(undefined);
          this.$onStream.set(undefined);
          return;
        }
        if (joins !== this.join) {
          this.join = joins;
          this.joinedLine = this.renamedTo = undefined;
          this.$pending.set(undefined);
        }
        if (this.joinedLine === undefined && name) {
          this.joinedLine = this.renamedTo = name;
          this.$onStream.set(name);
          void this.poll();
        }
      });
    });
    inject(CaptionTick).every(() => void this.poll(), destroy);
  }

  private async read(): Promise<CaptionRow | undefined> {
    try {
      return await this.own.get(this.code());
    } catch {
      return undefined; // a missed read is retried on the next tick
    }
  }

  async poll(): Promise<void> {
    if (!this.hub.joined() || this.joinedLine === undefined) return;
    const c = await this.read();
    if (!c || this.life.signal.aborted) return;
    this.$broadcast.set(!!c.onStream);
    const line = applicableLine(c);
    if (!line || line === this.joinedLine) {
      this.$pending.set(undefined);
      return;
    }
    if (line !== this.renamedTo) {
      this.hub.rename(line); // the room's list now, the stream at rejoin
      this.renamedTo = line;
    }
    this.$pending.set(line);
    const ask = c.rejoinRequestedAt;
    if (
      ask &&
      ask !== this.handledAsk &&
      Date.parse(ask) > (this.hub.joinedAt() ?? Infinity)
    ) {
      this.handledAsk = ask; // once per request
      await this.applyNow();
    }
  }

  async applyNow(): Promise<void> {
    if (this.$busy() || !this.$pending()) return;
    this.$busy.set(true);
    try {
      await this.hub.rejoin();
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
