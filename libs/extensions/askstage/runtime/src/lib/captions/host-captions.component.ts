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
import {
  bannerOf,
  CaptionSource,
  effectiveLine,
  MAX_BANNER_CHARS,
  MAX_CAPTION_CHARS,
  pendingLine,
  StreamBannerSource,
  validCaptionLine,
  type ShowCaption,
} from './caption-source';

const STATE_TEXT: Record<ShowCaption['state'], string> = {
  agreed: 'Agreed',
  'awaiting-user': 'Waiting for them to accept your line',
  'awaiting-moderator': 'They suggest another line',
  'rejected-by-user': 'They rejected your line: they join once you agree',
};

/**
 * Studio "Captions and lower third" (A8, A16) on the host dashboard of a
 * video show: each participant's caption (the line under their video and on
 * the stream) with the moderator's field, Accept for their counter-proposal,
 * Apply now (reconnects only that person so the line reaches the stream),
 * and Feature (puts their caption in the lower third); plus the lower third
 * itself, from a caption or free text, shown or hidden on the live stream.
 * Entry: the host dashboard. No exit: it works in place.
 */
@Component({
  selector: 'askstage-host-captions',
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
        <ion-label><h2>Captions and lower third</h2></ion-label>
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
            <ion-button
              slot="end"
              size="small"
              fill="clear"
              [attr.data-test]="'edit-caption-' + c.userID"
              [disabled]="$busy()"
              (click)="edit(c)"
              >Edit</ion-button
            >
            <ion-button
              slot="end"
              size="small"
              fill="clear"
              data-test="apply-now"
              [disabled]="$busy()"
              (click)="applyNow(c)"
              >Apply now</ion-button
            >
            @if (streaming()) {
              <ion-button
                slot="end"
                size="small"
                fill="clear"
                data-test="feature"
                [disabled]="$busy() || !effective(c)"
                (click)="feature(c)"
                >Feature</ion-button
              >
            }
          </ion-item>
          @if ($editing() === c.userID) {
            <ion-item>
              <ion-input
                data-test="moderator-line"
                label="Their caption"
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
        @if (streaming()) {
          <ion-item>
            <ion-input
              data-test="banner-title"
              label="Lower third"
              labelPlacement="stacked"
              placeholder="Alex T"
              [maxlength]="maxBanner"
              [value]="$title()"
              [disabled]="$busy()"
              (ionInput)="$title.set($any($event).detail.value ?? '')"
            />
          </ion-item>
          <ion-item>
            <ion-input
              data-test="banner-subtitle"
              label="Second line"
              labelPlacement="stacked"
              placeholder="Founder of AskStage.tv"
              [maxlength]="maxBanner"
              [value]="$subtitle()"
              [disabled]="$busy()"
              (ionInput)="$subtitle.set($any($event).detail.value ?? '')"
            />
          </ion-item>
          <ion-item>
            <ion-button
              data-test="show-banner"
              [disabled]="$busy() || !$title().trim()"
              (click)="showBanner()"
              >Show on stream</ion-button
            >
            <ion-button
              fill="outline"
              color="medium"
              data-test="hide-banner"
              [disabled]="$busy()"
              (click)="hideBanner()"
              >Hide</ion-button
            >
            @if ($bannerOn()) {
              <ion-note slot="end" color="success" data-test="banner-on"
                >On the stream</ion-note
              >
            }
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
  private readonly source = inject(CaptionSource);
  private readonly banners = inject(StreamBannerSource);
  private readonly life = new AbortController();
  protected readonly maxCaption = MAX_CAPTION_CHARS;
  protected readonly maxBanner = MAX_BANNER_CHARS;
  protected readonly valid = validCaptionLine;
  protected readonly effective = effectiveLine;
  readonly $captions = signal<readonly ShowCaption[]>([]);
  readonly $editing = signal<string | undefined>(undefined);
  readonly $draft = signal('');
  readonly $title = signal('');
  readonly $subtitle = signal('');
  readonly $bannerOn = signal(false);
  readonly $busy = signal(false);
  readonly $problem = signal('');

  constructor() {
    inject(DestroyRef).onDestroy(() => this.life.abort());
    effect(() => {
      const code = this.code();
      untracked(() => void this.load(code));
    });
  }

  protected stateText(c: ShowCaption): string {
    return STATE_TEXT[c.state] ?? '';
  }

  protected pending(c: ShowCaption): string | undefined {
    return pendingLine(c, 'moderator');
  }

  async load(code: string = this.code()): Promise<void> {
    try {
      const list = await this.source.list(code, this.life.signal);
      if (!this.life.signal.aborted) this.$captions.set(list);
    } catch (e) {
      if (!this.life.signal.aborted)
        this.$problem.set(errorText(e, 'Captions could not be loaded.'));
    }
  }

  edit(c: ShowCaption): void {
    this.$draft.set(c.moderatorLine || effectiveLine(c));
    this.$editing.set(this.$editing() === c.userID ? undefined : c.userID);
  }

  async save(c: ShowCaption): Promise<void> {
    if (
      await this.change(() =>
        this.source.set(
          this.code(),
          this.$draft(),
          c.rev,
          this.life.signal,
          c.userID,
        ),
      )
    )
      this.$editing.set(undefined);
  }

  accept(c: ShowCaption): Promise<boolean> {
    return this.change(() =>
      this.source.accept(this.code(), c.rev, this.life.signal, c.userID),
    );
  }

  applyNow(c: ShowCaption): Promise<boolean> {
    return this.change(() =>
      this.source.requestRejoin(this.code(), c.rev, c.userID, this.life.signal),
    );
  }

  /** Fills the lower third from their caption and shows it. */
  async feature(c: ShowCaption): Promise<void> {
    const b = bannerOf(effectiveLine(c));
    this.$title.set(b.title);
    this.$subtitle.set(b.subtitle);
    await this.showBanner();
  }

  showBanner(): Promise<boolean> {
    return this.run(async () => {
      await this.banners.set(
        this.code(),
        { title: this.$title(), subtitle: this.$subtitle() },
        this.life.signal,
      );
      this.$bannerOn.set(true);
    }, 'The lower third could not be shown. Try again.');
  }

  hideBanner(): Promise<boolean> {
    return this.run(async () => {
      await this.banners.set(this.code(), undefined, this.life.signal);
      this.$bannerOn.set(false);
    }, 'The lower third could not be hidden. Try again.');
  }

  private change(fn: () => Promise<ShowCaption>): Promise<boolean> {
    return this.run(async () => {
      const c = await fn();
      this.$captions.update((list) =>
        list.map((x) => (x.userID === c.userID ? c : x)),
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
