// The player on /show/{code} (AP-4, "Player first, link kept"): the host's
// YouTube or Twitch stream plays muted on top of the page, and the link to the
// platform's own page (B1, for chat and full screen) stays under it. When an
// embed cannot play (YouTube embedding off, a removed video), the link is the
// fallback. Interactivity stays on this page; the video is information only.
// Flow map:
//   show page (live, stream.watch set) ──▶ this player
//   a stream tab ──▶ the same page, ?stream=<id> (replaceUrl; never on its own)
//   "Watch on YouTube/Twitch" ──▶ the platform, in a new tab

import { DOCUMENT } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  linkedSignal,
  input,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { DomSanitizer, type SafeResourceUrl } from '@angular/platform-browser';
import { ActivatedRoute, Router } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { map } from 'rxjs';
import type { ShowState, StreamWatch } from '../board/board-answers';
import {
  lagText,
  pickStream,
  playableStreams,
  type PlayableStream,
  youtubeEmbedFailed,
} from './stream-player';

/** The viewer's remembered stream (a per-viewer convenience only). */
export const STREAM_PREFERENCE_KEY = 'qnastage.stream';

@Component({
  selector: 'qnastage-stream-player',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonLabel,
    IonSegment,
    IonSegmentButton,
    IonSelect,
    IonSelectOption,
  ],
  template: `
    @if (choice(); as c) {
      <section
        class="player-wrap"
        aria-label="Watch the show"
        data-test="player"
      >
        @if (streams().length === 2) {
          <ion-segment
            [value]="c.stream.id"
            (ionChange)="pick($any($event).detail.value)"
            aria-label="Watch on"
          >
            @for (s of streams(); track s.id) {
              <ion-segment-button
                [value]="s.id"
                [attr.data-test]="'stream-' + s.id"
              >
                <ion-label>{{ s.title }}</ion-label>
              </ion-segment-button>
            }
          </ion-segment>
        } @else if (streams().length > 2) {
          <ion-select
            label="Watch on"
            interface="popover"
            [value]="c.stream.id"
            (ionChange)="pick($any($event).detail.value)"
          >
            @for (s of streams(); track s.id) {
              <ion-select-option [value]="s.id">{{
                s.title
              }}</ion-select-option>
            }
          </ion-select>
        }
        @if (failed().has(c.stream.embedURL)) {
          <div class="poster" role="alert" data-test="player-fallback">
            <b>This video can't play here.</b>
            <ion-button
              size="small"
              [href]="c.stream.watchURL"
              target="_blank"
              rel="noopener"
              >Watch on {{ c.stream.title }}</ion-button
            >
          </div>
        } @else if (playing(c.stream)) {
          <div class="frame">
            <iframe
              #frame
              data-test="player-frame"
              [src]="embed(c.stream)"
              [title]="c.stream.title + ' player'"
              allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
              allowfullscreen
              referrerpolicy="strict-origin-when-cross-origin"
              (load)="listen(c.stream)"
            ></iframe>
          </div>
          @if (state() === 'live') {
            <p class="hint" data-test="lag">{{ lag(c.stream) }}</p>
          }
        } @else {
          <div class="poster" data-test="player-poster">
            @if (state() === 'scheduled' || state() === 'planning') {
              <b>The player appears here when the show goes live.</b>
            } @else {
              <b>The live stream has ended.</b>
            }
          </div>
        }
        <div class="links" data-test="watch-links">
          @for (s of streams(); track s.id) {
            <ion-button
              size="small"
              [fill]="s.id === c.stream.id ? 'solid' : 'outline'"
              [href]="s.watchURL"
              target="_blank"
              rel="noopener"
              [attr.data-test]="'watch-on-' + s.id"
              >Watch on {{ s.title }}</ion-button
            >
          }
          <span class="hint">For chat and full screen.</span>
        </div>
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .player-wrap {
      margin: 0 0 16px;
    }
    ion-segment,
    ion-select {
      margin-bottom: 8px;
    }
    .frame {
      position: relative;
      width: 100%;
      aspect-ratio: 16 / 9;
      background: #000;
      border-radius: 12px;
      overflow: hidden;
    }
    .frame iframe {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      border: 0;
    }
    .poster {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 8px;
      aspect-ratio: 16 / 9;
      padding: 16px;
      text-align: center;
      border-radius: 12px;
      background: var(--ion-color-light);
      color: var(--ion-color-light-contrast);
    }
    .hint {
      margin: 6px 4px 0;
      font-size: 0.85em;
      color: var(--ion-color-medium);
    }
    .links {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px 8px;
      margin-top: 6px;
    }
    .links .hint {
      margin: 0;
    }
  `,
})
export class StreamPlayerComponent {
  readonly watch = input<readonly StreamWatch[] | undefined>();
  readonly state = input<ShowState | undefined>();

  private readonly sanitizer = inject(DomSanitizer);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly doc = inject(DOCUMENT);
  private readonly frame = viewChild<ElementRef<HTMLIFrameElement>>('frame');

  private readonly routeAddress = toSignal(
    this.route.queryParamMap.pipe(map((q) => q.get('stream'))),
    { initialValue: null },
  );
  /** A pick waiting for the address to say it (navigation is async). */
  // Reset whenever the address moves (the pick landed, or back/forward).
  private readonly picked = linkedSignal<string | null, string | undefined>({
    source: this.routeAddress,
    computation: () => undefined,
  });
  private readonly address = computed(
    () => this.picked() ?? this.routeAddress(),
  );
  private readonly remembered = signal(this.readPreference());
  protected readonly failed = signal<ReadonlySet<string>>(new Set());

  protected readonly streams = computed(() =>
    playableStreams(this.watch(), this.doc.location?.hostname),
  );
  /** The stream on screen, kept across polls so a new host link never switches it. */
  private readonly onScreen = signal<string | undefined>(undefined);
  protected readonly choice = computed(() =>
    pickStream(
      this.streams(),
      this.address(),
      this.remembered(),
      this.onScreen(),
    ),
  );
  private readonly safe = new Map<string, SafeResourceUrl>();

  constructor() {
    effect(() => {
      const c = this.choice();
      // Latched only once it plays: a poster before the show does not hold
      // the choice against the remembered one.
      // Nothing to choose (another show is loading): the next one starts fresh.
      if (!c)
        untracked(() => {
          this.onScreen.set(undefined);
          this.picked.set(undefined);
        });
      else if (this.playing(c.stream))
        untracked(() => this.onScreen.set(c.stream.id));
    });
    const onMessage = (event: MessageEvent) => {
      if (event.origin !== 'https://www.youtube.com') return;
      const c = this.choice();
      const frame = this.frame()?.nativeElement;
      if (!c || !frame || event.source !== frame.contentWindow) return;
      // Only the error of the player on screen (its id is its embed URL).
      if (youtubeEmbedFailed(event.data) === c.stream.embedURL)
        this.failed.update((s) => new Set(s).add(c.stream.embedURL));
    };
    const win = this.doc.defaultView;
    win?.addEventListener('message', onMessage);
    inject(DestroyRef).onDestroy(() =>
      win?.removeEventListener('message', onMessage),
    );
  }

  /**
   * Live and ending: every stream plays (the platforms run 5–30 s behind, so
   * the host's last words are still on their way when End is pressed).
   * Ended: a YouTube video still plays (replay); a Twitch channel no longer
   * has the show.
   */
  protected playing(s: PlayableStream): boolean {
    const state = this.state();
    return (
      state === 'live' ||
      state === 'ending' ||
      (state === 'ended' && s.platform === 'youtube')
    );
  }

  protected lag(s: PlayableStream): string {
    return lagText(s);
  }

  protected embed(s: PlayableStream): SafeResourceUrl {
    let url = this.safe.get(s.embedURL);
    if (!url) {
      // embedURL is built only from a validated video ID or Twitch login.
      url = this.sanitizer.bypassSecurityTrustResourceUrl(s.embedURL);
      this.safe.set(s.embedURL, url);
    }
    return url;
  }

  /** Asks YouTube's player to report its events, so an embed error shows the link instead. */
  protected listen(s: PlayableStream): void {
    if (s.platform !== 'youtube') return;
    const target = this.frame()?.nativeElement.contentWindow;
    const id = s.embedURL;
    // `listening` is enough for YouTube to post onError (spike S6); asking
    // for onError explicitly costs nothing and does not depend on that.
    target?.postMessage(
      JSON.stringify({ event: 'listening', id, channel: 'widget' }),
      'https://www.youtube.com',
    );
    target?.postMessage(
      JSON.stringify({
        event: 'command',
        func: 'addEventListener',
        args: ['onError'],
        id,
        channel: 'widget',
      }),
      'https://www.youtube.com',
    );
  }

  /** The viewer's choice: kept in the address and remembered on this device. */
  protected pick(id: string): void {
    if (!id || id === this.choice()?.stream.id) return;
    this.remembered.set(id);
    // Switch now, not after the address updates.
    this.picked.set(id);
    this.onScreen.set(id);
    try {
      this.doc.defaultView?.localStorage.setItem(STREAM_PREFERENCE_KEY, id);
    } catch {
      // Storage off (private window): the address still carries the choice.
    }
    this.router
      .navigate([], {
        relativeTo: this.route,
        queryParams: { stream: id },
        queryParamsHandling: 'merge',
        replaceUrl: true,
      })
      .catch(console.error);
  }

  private readPreference(): string | null {
    try {
      return (
        this.doc.defaultView?.localStorage.getItem(STREAM_PREFERENCE_KEY) ??
        null
      );
    } catch {
      return null;
    }
  }
}
