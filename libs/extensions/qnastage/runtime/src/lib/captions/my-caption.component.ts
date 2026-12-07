import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonNote } from '@ionic/angular/ion-note';
import { errorCode, errorText } from '../api-errors';
import {
  CaptionSource,
  effectiveLine,
  OwnCaption,
  MAX_CAPTION_CHARS,
  pendingLine,
  validCaptionLine,
  type ShowCaption,
} from './caption-source';
import { CaptionTick } from './caption-tick';

/**
 * Join is blocked while the person rejected the moderator's line (R4d/R4e).
 * Editing one's own line does not unblock it (it stays a counter-proposal):
 * the person accepts the host's line, or the host accepts theirs.
 */
export const CAPTION_BLOCKED =
  'You join once you and the host agree on your caption: accept their line, or wait for the host to accept yours.';

/**
 * "Your caption" at join (A8): the line under your video and on the stream.
 * Shows the agreed line, the host's proposal with Accept or Reject, and lets
 * you propose your own; after a rejection Accept stays offered. Rendered as
 * items inside the parent card's list (never a card in a card). Hidden until
 * the show has a caption for you. Read again on the page's caption tick
 * (15 s, while visible). Tells the parent the state, which blocks Join
 * while rejected.
 */
@Component({
  selector: 'qnastage-my-caption',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonInput, IonItem, IonLabel, IonNote],
  styles: `
    :host {
      display: contents;
    }
  `,
  template: `
    @if ($caption(); as c) {
      <ion-item data-test="my-caption">
        <ion-label class="ion-text-wrap">
          <p>Your caption</p>
          <h3>{{ effective(c) || '—' }}</h3>
          @if (c.state === 'awaiting-moderator') {
            <p data-test="caption-counter">
              You suggested "{{ c.userLine }}"; the host has not accepted it
              yet.
            </p>
          }
        </ion-label>
        @if (!$editing()) {
          <ion-button
            slot="end"
            fill="clear"
            size="small"
            data-test="edit-my-caption"
            [disabled]="$busy()"
            (click)="startEdit(c)"
            >Edit</ion-button
          >
        }
      </ion-item>
      @if (pending(c); as line) {
        <ion-item data-test="caption-proposal">
          <ion-label class="ion-text-wrap">
            @if (c.state === 'rejected-by-user') {
              <p>You rejected your host's caption “{{ line }}”.</p>
            } @else {
              <p>
                Your host set your caption to “{{ line }}”. Rejecting keeps you
                out of the room until you both agree.
              </p>
            }
          </ion-label>
          <ion-button
            slot="end"
            size="small"
            data-test="accept-caption"
            [disabled]="$busy()"
            (click)="accept(c)"
            >Accept</ion-button
          >
          @if (c.state !== 'rejected-by-user') {
            <ion-button
              slot="end"
              size="small"
              fill="outline"
              color="medium"
              data-test="reject-caption"
              [disabled]="$busy()"
              (click)="reject(c)"
              >Reject</ion-button
            >
          }
        </ion-item>
      }
      @if (c.state === 'rejected-by-user') {
        <ion-item color="warning" data-test="caption-blocked">
          <ion-label class="ion-text-wrap" role="status">{{
            blocked
          }}</ion-label>
        </ion-item>
      }
      @if ($editing()) {
        <ion-item>
          <ion-input
            data-test="my-caption-input"
            label="Your line"
            labelPlacement="stacked"
            [maxlength]="max"
            [counter]="true"
            placeholder="Alex T - Founder of AskStage.TV"
            [value]="$draft()"
            [disabled]="$busy()"
            (ionInput)="$draft.set($any($event).detail.value ?? '')"
          />
        </ion-item>
        <ion-item>
          <ion-button
            data-test="save-my-caption"
            [disabled]="$busy() || !valid($draft())"
            (click)="save(c)"
            >Save</ion-button
          >
          <ion-button
            fill="clear"
            color="medium"
            [disabled]="$busy()"
            (click)="$editing.set(false)"
            >Cancel</ion-button
          >
        </ion-item>
      }
      @if ($problem(); as p) {
        <ion-item>
          <ion-note color="danger" role="alert" class="ion-text-wrap">{{
            p
          }}</ion-note>
        </ion-item>
      }
    }
  `,
})
export class MyCaptionComponent {
  readonly code = input.required<string>();
  readonly stateChange = output<ShowCaption | undefined>();
  private readonly source = inject(CaptionSource);
  private readonly own = inject(OwnCaption);
  private readonly life = new AbortController();
  protected readonly blocked = CAPTION_BLOCKED;
  protected readonly max = MAX_CAPTION_CHARS;
  readonly $caption = signal<ShowCaption | undefined>(undefined);
  readonly $editing = signal(false);
  readonly $draft = signal('');
  readonly $busy = signal(false);
  readonly $problem = signal('');
  protected readonly valid = validCaptionLine;

  constructor() {
    const destroy = inject(DestroyRef);
    destroy.onDestroy(() => this.life.abort());
    effect(() => {
      const code = this.code();
      untracked(() => void this.load(code));
    });
    inject(CaptionTick).every(() => {
      if (!this.$busy()) void this.load(this.code());
    }, destroy);
  }

  protected effective(c: ShowCaption): string {
    return effectiveLine(c);
  }

  protected pending(c: ShowCaption): string | undefined {
    return pendingLine(c, 'self');
  }

  async load(code: string): Promise<void> {
    try {
      this.show(await this.own.get(code));
    } catch {
      // No caption yet (first entry creates it) or not readable: say nothing.
      this.show(undefined);
    }
  }

  protected startEdit(c: ShowCaption): void {
    this.$draft.set(c.userLine || effectiveLine(c));
    this.$editing.set(true);
  }

  async save(c: ShowCaption): Promise<void> {
    await this.run(() =>
      this.source.set(this.code(), this.$draft(), c.rev, this.life.signal),
    );
    if (!this.$problem()) this.$editing.set(false);
  }

  accept(c: ShowCaption): Promise<void> {
    return this.run(() =>
      this.source.accept(this.code(), c.rev, this.life.signal),
    );
  }

  reject(c: ShowCaption): Promise<void> {
    return this.run(() =>
      this.source.reject(this.code(), c.rev, this.life.signal),
    );
  }

  private show(c: ShowCaption | undefined): void {
    if (this.life.signal.aborted) return;
    this.$caption.set(c);
    this.stateChange.emit(c);
  }

  private async run(fn: () => Promise<ShowCaption>): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set(true);
    this.$problem.set('');
    try {
      this.show(await fn());
      this.own.forget();
    } catch (e) {
      if (this.life.signal.aborted) return;
      this.$problem.set(
        errorCode(e) === 'stale'
          ? 'Your caption changed meanwhile. Check it and try again.'
          : errorText(e, 'Your caption could not be saved. Try again.'),
      );
      if (errorCode(e) === 'stale') {
        this.own.forget();
        await this.load(this.code());
      }
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
