// Studio's "Where to watch" card (stream.watch, founder-approved 2026-11-19):
// the host pastes the YouTube watch URL and types the Twitch channel, and the
// show page plays it (AP-4) with a link to the platform (B1). Saved through
// POST askstage/set_stream_watch (host or organiser), never to Firestore.
// Flow map:
//   /studio/show/{code} (host, a video show; the list from the staff board) ──▶ this card
//   Save ──▶ stays; "Saved", and /show/{code} shows the player on its next read
//   "Open the show page" ──▶ /show/{code} in a new tab

import {
  ChangeDetectionStrategy,
  Component,
  Injectable,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { firstValueFrom } from 'rxjs';
import { errorText } from '../api-errors';
import type { StreamWatch } from '../board/board-answers';
import {
  twitchChannelFrom,
  youtubeVideoIDFrom,
} from '../audience/stream-player';
import { newRequestID } from '../audience/question-form';

/** POST askstage/set_stream_watch. */
@Injectable({ providedIn: 'root' })
export class StreamWatchSource {
  private readonly api = inject(SneatApiService);

  async set(
    code: string,
    watch: readonly StreamWatch[],
  ): Promise<readonly StreamWatch[]> {
    const answer = await firstValueFrom(
      this.api.post<{ watch: readonly StreamWatch[] }>(
        'askstage/set_stream_watch',
        { code, requestID: newRequestID(), watch },
      ),
    );
    return answer.watch;
  }
}

/**
 * The list the host's two fields make: YouTube first (the creator default),
 * then Twitch, then any second link per platform already stored (the form
 * edits the first of each; storage allows two), so a save never drops one.
 */
export function watchFrom(
  videoID: string | undefined,
  channel: string | undefined,
  previous: readonly StreamWatch[] | undefined,
): StreamWatch[] {
  const out: StreamWatch[] = [];
  const firstOf = (platform: StreamWatch['platform']) =>
    previous?.find((w) => w.platform === platform);
  const extras = (previous ?? [])
    .filter((w) => w !== firstOf(w.platform))
    .filter((w) =>
      w.platform === 'youtube' ? w.videoID !== videoID : w.channel !== channel,
    )
    // The server sets each entry's source.
    .map((w): StreamWatch => ({
      platform: w.platform,
      ...(w.videoID && { videoID: w.videoID }),
      ...(w.channel && { channel: w.channel }),
      ...(w.interval && { interval: w.interval }),
      ...(w.offsetSec && { offsetSec: w.offsetSec }),
    }));
  if (videoID) {
    const before = previous?.find(
      (w) => w.platform === 'youtube' && w.videoID === videoID,
    );
    out.push({
      platform: 'youtube',
      videoID,
      ...(before?.interval && { interval: before.interval }),
      ...(before?.offsetSec && { offsetSec: before.offsetSec }),
    });
  }
  if (channel) out.push({ platform: 'twitch', channel });
  return [...out, ...extras];
}

@Component({
  selector: 'askstage-stream-watch-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonCard,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
    IonInput,
    IonButton,
    IonNote,
  ],
  template: `
    <ion-card data-test="watch-editor">
      <ion-item-divider color="light">
        <ion-label
          ><h2>Where to watch</h2>
          <p>Plays on the show page, with a link to the platform</p></ion-label
        >
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-input
            data-test="youtube-url"
            [disabled]="$busy()"
            label="YouTube watch URL"
            labelPlacement="stacked"
            placeholder="https://www.youtube.com/watch?v=…"
            inputmode="url"
            autocapitalize="off"
            [value]="$youtube()"
            (ionInput)="$youtube.set(value($event))"
            [errorText]="
              $youtubeBad()
                ? 'Paste the link of the YouTube live video, like youtube.com/watch?v=…'
                : ''
            "
            [class.ion-invalid]="$youtubeBad()"
            [class.ion-touched]="$youtubeBad()"
          />
        </ion-item>
        <ion-item>
          <ion-input
            data-test="twitch-channel"
            [disabled]="$busy()"
            label="Twitch channel"
            labelPlacement="stacked"
            placeholder="thecreator"
            autocapitalize="off"
            [value]="$twitch()"
            (ionInput)="$twitch.set(value($event))"
            [errorText]="
              $twitchBad()
                ? 'A Twitch channel is 4 to 25 letters, digits or _.'
                : ''
            "
            [class.ion-invalid]="$twitchBad()"
            [class.ion-touched]="$twitchBad()"
          />
        </ion-item>
        <ion-item>
          <ion-button
            data-test="save-watch"
            [disabled]="!$canSave()"
            (click)="save()"
            >{{ $busy() ? 'Saving…' : 'Save' }}</ion-button
          >
          <ion-note
            slot="end"
            role="status"
            aria-live="polite"
            class="ion-text-wrap"
            >{{ $said() }}</ion-note
          >
        </ion-item>
      </ion-list>
    </ion-card>
  `,
})
export class StreamWatchEditorComponent {
  readonly code = input.required<string>();
  /** The stored list, from the staff board (never cached); undefined until it is read. */
  readonly current = input<readonly StreamWatch[] | undefined>();
  /** The board answer it came with, so an unchanged list still reconciles. */
  readonly read = input<unknown>();

  private readonly source = inject(StreamWatchSource);
  protected readonly $youtube = signal('');
  protected readonly $twitch = signal('');
  protected readonly $busy = signal(false);
  protected readonly $said = signal('');
  /** The list last saved or read, so the fields are filled once and kept while typing. */
  private readonly $saved = signal<readonly StreamWatch[] | undefined>(
    undefined,
  );

  private readonly $videoID = computed(() =>
    youtubeVideoIDFrom(this.$youtube()),
  );
  private readonly $channel = computed(() => twitchChannelFrom(this.$twitch()));
  protected readonly $youtubeBad = computed(
    () => !!this.$youtube().trim() && !this.$videoID(),
  );
  protected readonly $twitchBad = computed(
    () => !!this.$twitch().trim() && !this.$channel(),
  );
  private readonly $next = computed(() =>
    watchFrom(this.$videoID(), this.$channel(), this.$saved()),
  );
  protected readonly $canSave = computed(
    () =>
      !this.$busy() &&
      !this.$youtubeBad() &&
      !this.$twitchBad() &&
      JSON.stringify(this.$next()) !==
        JSON.stringify(
          watchFrom(...this.fieldsOf(this.$saved()), this.$saved()),
        ),
  );

  /** The host has typed: a later read never overwrites the fields. */
  private edited = false;
  /** The last board list seen, so an unchanged (or stale) poll changes nothing. */
  private board?: string;
  /** Just saved: the next disagreeing read may predate the save. */
  private skipStale = false;

  constructor() {
    effect(() => {
      const current = this.current();
      this.read(); // every poll counts, even one answering the same empty list
      if (current === undefined) return;
      // A poll answers a fresh array: only a changed list counts.
      const seen = JSON.stringify(current);
      untracked(() => {
        if (this.$busy()) {
          // Mid-save: remember what the board says without touching the form.
          this.board = seen;
          this.$saved.set(current);
          return;
        }
        if (seen === this.board) {
          this.skipStale = false;
          return;
        }
        // One read may have left before the save: it answers the old list.
        // A list that still differs on the next read is a real change.
        if (this.skipStale) {
          this.skipStale = false;
          return;
        }
        this.board = seen;
        // A later staff-board read (a co-host's save) fills the form until
        // the host types; after that it only updates what a save compares to.
        if (this.edited) this.$saved.set(current);
        else this.fill(current);
      });
    });
  }

  protected value(ev: Event): string {
    this.edited = true;
    return String((ev as CustomEvent).detail?.value ?? '');
  }

  protected async save(): Promise<void> {
    if (!this.$canSave()) return;
    this.$busy.set(true);
    this.$said.set('');
    try {
      const stored = await this.source.set(this.code(), this.$next());
      this.board = JSON.stringify(stored);
      this.skipStale = true;
      this.edited = false;
      this.fill(stored);
      this.$said.set(
        stored.length ? 'Saved. The show page plays it.' : 'Removed.',
      );
    } catch (err) {
      this.$said.set(
        errorText(err, 'Not saved. Check the links and try again.'),
      );
    } finally {
      this.$busy.set(false);
    }
  }

  private fill(watch: readonly StreamWatch[]): void {
    this.$saved.set(watch);
    const [videoID, channel] = this.fieldsOf(watch);
    this.$youtube.set(
      videoID ? `https://www.youtube.com/watch?v=${videoID}` : '',
    );
    this.$twitch.set(channel ?? '');
  }

  private fieldsOf(
    watch: readonly StreamWatch[] | undefined,
  ): [string | undefined, string | undefined] {
    return [
      watch?.find((w) => w.platform === 'youtube')?.videoID,
      watch?.find((w) => w.platform === 'twitch')?.channel,
    ];
  }
}
