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
import {
  CaptionSource,
  effectiveLine,
  type ShowCaption,
} from './caption-source';
import { RoomCallHub } from './room-call';

/** How often the joined person's caption is read (the realtime show state). */
export const CAPTION_POLL_MS = 15000;

export const SHOWS_AFTER_REJOIN =
  'Your new caption shows on the stream after you rejoin.';

/**
 * A changed caption while in the call (founder 2026-11-19, "Rejoin + Apply
 * now"). The stream keeps the name the entry token carried (F-S1), so a new
 * effective line is pending until this person rejoins: the room's list is
 * renamed at once (setUserName), the note says it shows after a rejoin, and
 * Apply now reconnects only this person with a fresh entry. When the staff
 * press Apply now for them, the next read sees rejoinRequestedAt and the
 * client reconnects itself. Nobody is ever kicked.
 */
@Component({
  selector: 'askstage-caption-rejoin',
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
  private readonly source = inject(CaptionSource);
  private readonly hub = inject(RoomCallHub);
  private readonly life = new AbortController();
  protected readonly note = SHOWS_AFTER_REJOIN;
  /** The line the current entry token carried (read at this join). */
  private joinedLine?: string;
  /** The staff's last Apply now seen at this join (server time, compared as is). */
  private joinedAsk?: string;
  private renamedTo?: string;
  readonly $pending = signal<string | undefined>(undefined);
  readonly $busy = signal(false);

  constructor() {
    inject(DestroyRef).onDestroy(() => this.life.abort());
    // Each join (a fresh entry token) takes a new snapshot of the line.
    effect(() => {
      const joins = this.hub.joins();
      const joined = this.hub.joined();
      untracked(() => {
        if (joined && joins) void this.snapshot();
        if (!joined) this.$pending.set(undefined);
      });
    });
    const timer = setInterval(() => void this.poll(), CAPTION_POLL_MS);
    inject(DestroyRef).onDestroy(() => clearInterval(timer));
  }

  private async read(): Promise<ShowCaption | undefined> {
    try {
      return await this.source.get(this.code(), this.life.signal);
    } catch {
      return undefined; // a missed read is retried on the next tick
    }
  }

  async snapshot(): Promise<void> {
    const c = await this.read();
    this.joinedLine = c ? effectiveLine(c) : undefined;
    this.joinedAsk = c?.rejoinRequestedAt;
    this.renamedTo = this.joinedLine;
    this.$pending.set(undefined);
  }

  async poll(): Promise<void> {
    if (!this.hub.joined() || this.joinedLine === undefined) return;
    const c = await this.read();
    if (!c || this.life.signal.aborted) return;
    const line = effectiveLine(c);
    if (!line || line === this.joinedLine) {
      this.$pending.set(undefined);
      return;
    }
    if (line !== this.renamedTo) {
      this.hub.rename(line); // the room's list now, the stream at rejoin
      this.renamedTo = line;
    }
    this.$pending.set(line);
    if (c.rejoinRequestedAt && c.rejoinRequestedAt !== this.joinedAsk) {
      this.joinedAsk = c.rejoinRequestedAt; // once per request
      await this.applyNow();
    }
  }

  async applyNow(): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set(true);
    try {
      await this.hub.rejoin();
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
