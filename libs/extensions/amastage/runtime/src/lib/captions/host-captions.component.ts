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
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { errorCode, errorText } from '../api-errors';
import type { StaffRole } from '../host/host-source';
import {
  applicableLine,
  CaptionSource,
  effectiveLine,
  MAX_CAPTION_CHARS,
  pendingLine,
  StreamBannerSource,
  validCaptionLine,
  type CaptionRow,
  type ShowCaption,
} from './caption-source';
import { CaptionTick } from './caption-tick';

const STATE_TEXT: Record<ShowCaption['state'], string> = {
  agreed: 'Agreed',
  'awaiting-user': 'Waiting for them to accept your line',
  'awaiting-moderator': 'They suggest another line',
  'rejected-by-user':
    'They rejected your line: they join once you accept theirs or they accept yours',
};

const MY_STATE_TEXT: Record<ShowCaption['state'], string> = {
  agreed: 'Your caption',
  'awaiting-user': 'Your co-host set your caption',
  'awaiting-moderator': 'Your suggestion waits for your co-host',
  'rejected-by-user': 'You rejected the line your co-host set',
};

/**
 * Studio "Captions and lower third" (A8, A16) on the host dashboard of a
 * video show: each participant's caption (the line under their video and on
 * the stream) with the moderator's field and Accept for their line. A host
 * or co-host also gets Apply now on someone else's agreed line (reconnects
 * only that person so the line reaches the stream) and, while streaming,
 * Feature on the agreed line of someone on the picture (the host, or a broadcast guest on stage) (their caption becomes the
 * lower third) and Hide. A moderator never changes a host's or co-host's
 * line, and the lower third is the host's. The caller's own row is answered
 * as the person (Accept or Reject their co-host's line, edit their own).
 * Read again on the page's caption tick (15 s, while visible).
 * Entry: the host dashboard. No exit: it works in place.
 */
@Component({
  selector: 'amastage-host-captions',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonCard,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSpinner,
  ],
  template: `
    <ion-card data-test="host-captions">
      <ion-item-divider color="light">
        <ion-label
          ><h2>
            {{ isHost() ? 'Captions and lower third' : 'Captions' }}
          </h2></ion-label
        >
        @if ($busy()) {
          <ion-spinner slot="end" name="dots" />
        }
      </ion-item-divider>
      <ion-list lines="full">
        @for (c of $captions(); track c.userID) {
          <ion-item [attr.data-test]="'caption-' + c.userID">
            <ion-label class="ion-text-wrap">
              <h3>{{ effective(c) || c.userID }}</h3>
              <p>{{ stateText(c) }}</p>
              @if (pending(c); as line) {
                <p data-test="counter-proposal">“{{ line }}”</p>
              }
            </ion-label>
            @if (pending(c)) {
              <ion-button
                slot="end"
                size="small"
                data-test="accept-counter"
                [disabled]="$busy()"
                (click)="accept(c)"
                >Accept</ion-button
              >
            }
            @if (c.mine && c.state !== 'rejected-by-user' && pending(c)) {
              <ion-button
                slot="end"
                size="small"
                fill="outline"
                color="medium"
                data-test="reject-own"
                [disabled]="$busy()"
                (click)="reject(c)"
                >Reject</ion-button
              >
            }
            @if (canEdit(c)) {
              <ion-button
                slot="end"
                size="small"
                fill="clear"
                [attr.data-test]="'edit-caption-' + c.userID"
                [disabled]="$busy()"
                (click)="edit(c)"
                >Edit</ion-button
              >
            }
            @if (canApply(c)) {
              <ion-button
                slot="end"
                size="small"
                fill="clear"
                data-test="apply-now"
                [disabled]="$busy()"
                (click)="applyNow(c)"
                >Apply now</ion-button
              >
            }
            @if (canFeature(c)) {
              <ion-button
                slot="end"
                size="small"
                fill="clear"
                data-test="feature"
                [disabled]="$busy()"
                (click)="feature(c)"
                >Feature</ion-button
              >
            }
          </ion-item>
          @if ($editing() === c.userID) {
            <ion-item>
              <ion-input
                data-test="moderator-line"
                [label]="c.mine ? 'Your caption' : 'Their caption'"
                labelPlacement="stacked"
                [maxlength]="maxCaption"
                [counter]="true"
                [value]="$draft()"
                [disabled]="$busy()"
                (ionInput)="$draft.set($any($event).detail.value ?? '')"
              />
              <ion-button
                slot="end"
                data-test="set-moderator-line"
                [disabled]="$busy() || !valid($draft())"
                (click)="save(c)"
                >Set</ion-button
              >
            </ion-item>
          }
        } @empty {
          <ion-item>
            <ion-note class="ion-text-wrap" data-test="no-captions"
              >People get a caption when they first join the room. It starts as
              their name.</ion-note
            >
          </ion-item>
        }
        @if (streaming() && isHost()) {
          <ion-item>
            <ion-label class="ion-text-wrap">
              @if ($featured(); as name) {
                <p data-test="banner-on">Lower third: “{{ name }}”</p>
              } @else {
                <p>
                  Lower third: Feature an on-air person to show their caption.
                </p>
              }
            </ion-label>
            <ion-button
              slot="end"
              fill="outline"
              color="medium"
              data-test="hide-banner"
              [disabled]="$busy()"
              (click)="hideBanner()"
              >Hide</ion-button
            >
          </ion-item>
        }
        @if ($problem(); as p) {
          <ion-item color="danger">
            <ion-label
              class="ion-text-wrap"
              role="alert"
              data-test="captions-problem"
              >{{ p }}</ion-label
            >
          </ion-item>
        }
      </ion-list>
    </ion-card>
  `,
})
export class HostCaptionsComponent {
  readonly code = input.required<string>();
  /** The show is live and streaming: the lower third can be used. */
  readonly streaming = input(false);
  /** The caller's staff role: a moderator gets no lower third or Apply now. */
  readonly role = input<StaffRole | undefined>(undefined);
  private readonly source = inject(CaptionSource);
  private readonly banners = inject(StreamBannerSource);
  private readonly life = new AbortController();
  protected readonly maxCaption = MAX_CAPTION_CHARS;
  protected readonly valid = validCaptionLine;
  protected readonly effective = effectiveLine;
  readonly $captions = signal<readonly CaptionRow[]>([]);
  readonly $editing = signal<string | undefined>(undefined);
  readonly $draft = signal('');
  /** The featured line on the stream, once shown. */
  readonly $featured = signal<string | undefined>(undefined);
  readonly $busy = signal(false);
  readonly $problem = signal('');

  constructor() {
    const destroy = inject(DestroyRef);
    destroy.onDestroy(() => this.life.abort());
    effect(() => {
      const code = this.code();
      untracked(() => void this.load(code));
    });
    inject(CaptionTick).every(() => {
      if (!this.$busy() && this.$editing() === undefined) void this.load();
    }, destroy);
  }

  protected isHost(): boolean {
    return this.role() === 'host';
  }

  protected stateText(c: CaptionRow): string {
    return (c.mine ? MY_STATE_TEXT : STATE_TEXT)[c.state] ?? '';
  }

  protected pending(c: CaptionRow): string | undefined {
    if (!this.canEdit(c)) return undefined;
    return pendingLine(c, c.mine ? 'self' : 'moderator');
  }

  /**
   * Only where the server allows a change: an on-air person's line (host,
   * guest, speaker), never a host's or co-host's line for a moderator.
   */
  protected canEdit(c: CaptionRow): boolean {
    if (!c.onAir) return false;
    return !!c.mine || !c.host || this.isHost();
  }

  /** Someone else's agreed line, for a host or co-host (R4f). */
  protected canApply(c: CaptionRow): boolean {
    return !c.mine && this.isHost() && !!applicableLine(c);
  }

  /**
   * The lower third (A16): the agreed line of someone on the picture now
   * (the host, or a guest on stage with broadcast consent), while streaming.
   */
  protected canFeature(c: CaptionRow): boolean {
    return (
      this.streaming() && this.isHost() && !!c.onStream && !!applicableLine(c)
    );
  }

  async load(code: string = this.code()): Promise<void> {
    try {
      const list = await this.source.list(code, this.life.signal);
      if (this.life.signal.aborted) return;
      this.$captions.set(list);
      // The server hides the lower third once its person left the picture.
      const featured = list.find((c) => c.featured);
      this.$featured.set(featured ? applicableLine(featured) : undefined);
    } catch (e) {
      if (!this.life.signal.aborted)
        this.$problem.set(errorText(e, 'Captions could not be loaded.'));
    }
  }

  edit(c: CaptionRow): void {
    this.$draft.set(
      (c.mine ? c.userLine : c.moderatorLine) || effectiveLine(c),
    );
    this.$editing.set(this.$editing() === c.userID ? undefined : c.userID);
  }

  /** Whose caption a change addresses: none for one's own. */
  private target(c: CaptionRow): string | undefined {
    return c.mine ? undefined : c.userID;
  }

  async save(c: CaptionRow): Promise<void> {
    if (
      await this.change(c, () =>
        this.source.set(
          this.code(),
          this.$draft(),
          c.rev,
          this.life.signal,
          this.target(c),
        ),
      )
    )
      this.$editing.set(undefined);
  }

  accept(c: CaptionRow): Promise<boolean> {
    return this.change(c, () =>
      this.source.accept(this.code(), c.rev, this.life.signal, this.target(c)),
    );
  }

  /** One's own answer to a co-host's line. */
  reject(c: CaptionRow): Promise<boolean> {
    return this.change(c, () =>
      this.source.reject(this.code(), c.rev, this.life.signal),
    );
  }

  applyNow(c: CaptionRow): Promise<boolean> {
    return this.change(c, () =>
      this.source.requestRejoin(this.code(), c.rev, c.userID, this.life.signal),
    );
  }

  /** Shows their agreed caption as the lower third. */
  feature(c: CaptionRow): Promise<boolean> {
    return this.run(async () => {
      await this.banners.set(this.code(), c.userID, this.life.signal);
      this.$featured.set(applicableLine(c));
    }, 'The lower third could not be shown. Try again.');
  }

  hideBanner(): Promise<boolean> {
    return this.run(async () => {
      await this.banners.set(this.code(), undefined, this.life.signal);
      this.$featured.set(undefined);
    }, 'The lower third could not be hidden. Try again.');
  }

  private change(
    row: CaptionRow,
    fn: () => Promise<ShowCaption>,
  ): Promise<boolean> {
    return this.run(async () => {
      const c = await fn();
      this.$captions.update((list) =>
        list.map((x) => (x.userID === c.userID ? { ...row, ...c } : x)),
      );
    }, 'The caption could not be changed. Try again.');
  }

  private async run(
    fn: () => Promise<void>,
    failure: string,
  ): Promise<boolean> {
    if (this.$busy()) return false;
    this.$busy.set(true);
    this.$problem.set('');
    try {
      await fn();
      return true;
    } catch (e) {
      if (this.life.signal.aborted) return false;
      const stale = errorCode(e) === 'stale';
      this.$problem.set(
        stale
          ? 'The caption changed meanwhile; the list is refreshed.'
          : errorText(e, failure),
      );
      if (stale) await this.load();
      return false;
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
