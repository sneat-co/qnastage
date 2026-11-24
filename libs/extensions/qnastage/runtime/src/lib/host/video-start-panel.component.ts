import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnDestroy,
  output,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCheckbox } from '@ionic/angular/ion-checkbox';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonNote } from '@ionic/angular/ion-note';
import { IonList } from '@ionic/angular/ion-list';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonToggle } from '@ionic/angular/ion-toggle';
import type { PlannedShow } from '../planning/planning-api';
import {
  type BackgroundChoice,
  type BackgroundOption,
  backgroundOptions,
  choiceKey,
  defaultBackground,
  defaultVertical,
  destinationText,
  landscapeDestinations,
  MANAGE_CHANNELS_ROUTE,
  optionChoice,
  portraitDestination,
  PRESETS,
  savedDestinationIDs,
  thumbURL,
  type StreamChannel,
  VERTICAL_STOPPED,
} from './video-picture';
import {
  GoLiveRefused,
  UNKNOWN_VIDEO_START,
  type VideoStartPicture,
  VideoStartSource,
} from './video-start-source';

export interface VideoStartContext {
  readonly code: string;
  /** Rechecked immediately before dispatch and after every await. Not server authority. */
  readonly current: () => boolean;
}

/** Go live without streaming: both fields empty. Nobody outside the call will see the show. */
export function noVideoTarget(url: string, key: string): boolean {
  return !url && !key;
}

/**
 * A destination is valid when both fields are empty (no streaming) or both are
 * a good RTMP(S) URL and key. One field alone is not.
 */
export function validOptionalVideoTarget(url: string, key: string): boolean {
  return noVideoTarget(url, key) || validVideoTarget(url, key);
}

export function validVideoTarget(url: string, key: string): boolean {
  const size = (s: string) => new TextEncoder().encode(s).length;
  if (!key || size(key) > 512 || size(url) > 512) return false;
  try {
    const target = new URL(url);
    return ['rtmp:', 'rtmps:'].includes(target.protocol) && !!target.host;
  } catch {
    return false;
  }
}

// Invoked only for valid URLs. RTMP path and stream key retain case.
function endpointIdentity(url: string, key: string): string {
  const parsed = new URL(url);
  parsed.hostname = parsed.hostname.toLowerCase();
  return parsed.href.replace(/\/+$/, '') + '/' + key;
}

/** Parent remounts this volatile form on show, identity or access-generation changes. */
@Component({
  selector: 'qnastage-video-start-panel',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonButton,
    IonCard,
    IonCheckbox,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSelect,
    IonSelectOption,
    IonSpinner,
    IonToggle,
  ],
  styles: `
    .backgrounds {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(88px, 1fr));
      gap: 8px;
      padding: 0 16px 8px;
    }
    .backgrounds button {
      padding: 0;
      border: 2px solid transparent;
      border-radius: 8px;
      background: none;
      overflow: hidden;
      cursor: pointer;
      transition:
        border-color 160ms ease-out,
        transform 160ms ease-out;
    }
    .backgrounds button:hover {
      transform: translateY(-1px);
    }
    .backgrounds button[aria-pressed='true'] {
      border-color: var(--ion-color-primary);
    }
    .backgrounds img {
      display: block;
      width: 100%;
      aspect-ratio: 16 / 9;
      object-fit: cover;
      background: var(--ion-color-light);
    }
    .backgrounds span {
      display: block;
      font-size: 12px;
      padding: 2px 4px 4px;
      color: var(--ion-color-medium);
      text-align: left;
    }
  `,
  template: `
    <ion-card>
      <ion-item-divider color="light"
        ><ion-label><h2>Video broadcast</h2></ion-label></ion-item-divider
      >
      <ion-list lines="none">
        <ion-item
          ><ion-label class="ion-text-wrap"
            >Joining the room does not start a broadcast. The organiser starts
            it separately.</ion-label
          ></ion-item
        >
        @if (!$show()) {
          <ion-item
            ><ion-button
              data-test="prepare-video"
              [disabled]="$busy()"
              (click)="prepare()"
              >Prepare video broadcast</ion-button
            ></ion-item
          >
        } @else {
          @if ($channelsLoading()) {
            <ion-item
              ><ion-spinner name="dots" /><ion-label
                >Loading your channels…</ion-label
              ></ion-item
            >
          } @else if (!$channelsUnavailable()) {
            @if ($channels().length) {
              <ion-item>
                @if ($channels().length > 1) {
                  <ion-select
                    data-test="channel-select"
                    label="Channel"
                    labelPlacement="stacked"
                    interface="popover"
                    [value]="$channelID()"
                    [disabled]="$busy()"
                    (ionChange)="pickChannel($any($event).detail.value)"
                  >
                    @for (ch of $channels(); track ch.channelID) {
                      <ion-select-option [value]="ch.channelID">{{
                        ch.title
                      }}</ion-select-option>
                    }
                  </ion-select>
                } @else {
                  <ion-label data-test="channel-title"
                    ><p>Channel</p>
                    <h3>{{ $channel()?.title }}</h3></ion-label
                  >
                }
                <ion-button
                  slot="end"
                  fill="clear"
                  size="small"
                  data-test="manage-channel"
                  [routerLink]="manageRoute"
                  [queryParams]="{ spaceID: $show()?.spaceID }"
                  >Manage channel</ion-button
                >
              </ion-item>
            } @else {
              <ion-item
                ><ion-label class="ion-text-wrap"
                  ><p>
                    Save your stream keys once on a channel and pick them here
                    next time.
                  </p></ion-label
                ><ion-button
                  slot="end"
                  fill="outline"
                  size="small"
                  data-test="connect-channel"
                  [routerLink]="manageRoute"
                  [queryParams]="{ spaceID: $show()?.spaceID }"
                  >Connect a YouTube channel</ion-button
                ></ion-item
              >
            }
          }
          @if ($savedMode()) {
            @for (d of $landscape(); track d.id) {
              <ion-item>
                <ion-checkbox
                  justify="start"
                  labelPlacement="end"
                  [attr.data-test]="'destination-' + d.id"
                  [checked]="$selectedIDs().includes(d.id)"
                  [disabled]="
                    $busy() ||
                    (!$selectedIDs().includes(d.id) &&
                      $selectedIDs().length >= $destinationLimit())
                  "
                  (ionChange)="toggleDestination(d.id)"
                  >{{ destinationText(d) }}
                  @if (d.label) {
                    · {{ d.label }}
                  }
                </ion-checkbox>
              </ion-item>
            }
            <ion-item
              ><ion-button
                fill="clear"
                size="small"
                data-test="paste-instead"
                [disabled]="$busy()"
                (click)="$paste.set(true)"
                >Paste a key instead</ion-button
              ></ion-item
            >
          } @else {
            <ion-item
              ><ion-input
                data-test="stream-url"
                label="RTMP ingest URL"
                labelPlacement="stacked"
                type="url"
                autocomplete="off"
                [value]="$url()"
                [disabled]="$busy()"
                (ionInput)="$url.set($any($event).detail.value ?? '')"
            /></ion-item>
            <ion-item
              ><ion-input
                data-test="stream-key"
                label="Stream key"
                labelPlacement="stacked"
                type="password"
                autocomplete="off"
                [value]="$key()"
                [disabled]="$busy()"
                (ionInput)="$key.set($any($event).detail.value ?? '')"
            /></ion-item>
            @if ($second()) {
              <ion-item
                ><ion-input
                  data-test="second-stream-url"
                  label="Second RTMP ingest URL"
                  labelPlacement="stacked"
                  type="url"
                  autocomplete="off"
                  [value]="$secondURL()"
                  [disabled]="$busy()"
                  (ionInput)="$secondURL.set($any($event).detail.value ?? '')"
              /></ion-item>
              <ion-item
                ><ion-input
                  data-test="second-stream-key"
                  label="Second stream key"
                  labelPlacement="stacked"
                  type="password"
                  autocomplete="off"
                  [value]="$secondKey()"
                  [disabled]="$busy()"
                  (ionInput)="$secondKey.set($any($event).detail.value ?? '')"
              /></ion-item>
              <ion-item
                ><ion-button
                  fill="clear"
                  [disabled]="$busy()"
                  (click)="removeSecond()"
                  >Remove second destination</ion-button
                ></ion-item
              >
            } @else {
              <ion-item
                ><ion-button
                  fill="clear"
                  [disabled]="$busy()"
                  (click)="addSecond()"
                  >Add a second destination</ion-button
                ></ion-item
              >
              @if ($demoLimit()) {
                <ion-item color="warning" role="alert"
                  ><ion-label
                    class="ion-text-wrap"
                    data-test="demo-destination-limit"
                    >Demos are limited to 1 destination</ion-label
                  ></ion-item
                >
              }
            }
            @if ($landscape().length) {
              <ion-item
                ><ion-button
                  fill="clear"
                  size="small"
                  data-test="use-saved"
                  [disabled]="$busy()"
                  (click)="$paste.set(false)"
                  >Use a saved key</ion-button
                ></ion-item
              >
            }
          }
          <ion-item>
            <ion-toggle
              data-test="vertical-toggle"
              justify="space-between"
              [checked]="$vertical()"
              [disabled]="$busy() || !!$show()?.level?.demo"
              (ionChange)="setVertical($any($event).detail.checked)"
              >Also stream vertical (9:16)</ion-toggle
            >
          </ion-item>
          @if ($vertical()) {
            @if ($savedMode()) {
              @if ($portrait(); as p) {
                <ion-item
                  ><ion-note data-test="vertical-destination"
                    >Vertical to {{ destinationText(p) }}</ion-note
                  ></ion-item
                >
              } @else {
                <ion-item
                  ><ion-note
                    class="ion-text-wrap"
                    color="warning"
                    data-test="vertical-needs-key"
                    >Save a vertical stream key on the channel page, or paste
                    one, to also stream vertical.</ion-note
                  ></ion-item
                >
              }
            } @else {
              <ion-item
                ><ion-input
                  data-test="vertical-stream-url"
                  label="Vertical RTMP ingest URL"
                  labelPlacement="stacked"
                  type="url"
                  autocomplete="off"
                  [value]="$verticalURL()"
                  [disabled]="$busy()"
                  (ionInput)="
                    $verticalURL.set($any($event).detail.value ?? '')
                  "
              /></ion-item>
              <ion-item
                ><ion-input
                  data-test="vertical-stream-key"
                  label="Vertical stream key"
                  labelPlacement="stacked"
                  type="password"
                  autocomplete="off"
                  [value]="$verticalKey()"
                  [disabled]="$busy()"
                  (ionInput)="
                    $verticalKey.set($any($event).detail.value ?? '')
                  "
              /></ion-item>
            }
          }
          <ion-item lines="none"
            ><ion-label><p>Background</p></ion-label></ion-item
          >
          <div class="backgrounds" role="group" aria-label="Background">
            @for (bg of $backgrounds(); track bg.id + (bg.preset ? 'p' : 'c')) {
              <button
                type="button"
                [attr.data-test]="'background-' + bg.id"
                [attr.aria-pressed]="isBackground(bg)"
                [disabled]="$busy()"
                [title]="bg.title"
                (click)="$background.set(optionChoice(bg))"
              >
                <img [src]="thumb(bg)" [alt]="bg.title" loading="lazy" />
                <span>{{ bg.title }}</span>
              </button>
            }
          </div>
          <ion-item
            ><ion-label class="ion-text-wrap" data-test="destination-hint">{{
              $savedMode()
                ? 'Starting sends the broadcast to the saved destinations you ticked. Their keys stay on the channel; replace or forget a key on the channel page. If a previous attempt was uncertain, check each destination before trying again.'
                : 'Starting sends the broadcast to the destinations you enter. These details are kept only while this form is open. If a previous attempt was uncertain, check each destination before trying again.'
            }}</ion-label></ion-item
          >
          <ion-item
            ><ion-button
              data-test="start-video"
              [disabled]="$busy() || !$validTarget()"
              (click)="start()"
              >{{
                $noStream()
                  ? 'Go live without streaming'
                  : 'Start video broadcast'
              }}</ion-button
            ></ion-item
          >
          @if ($noStream()) {
            <ion-item
              ><ion-note class="ion-text-wrap" data-test="no-stream-hint"
                >Nobody outside the call will see this show. Add a streaming
                destination above to broadcast it.</ion-note
              ></ion-item
            >
          }
        }
        @if ($show() && !$validTarget()) {
          <ion-item
            ><ion-label role="status" class="ion-text-wrap">{{
              invalidText
            }}</ion-label></ion-item
          >
        }
        @if ($busy()) {
          <ion-item
            ><ion-spinner name="dots" /><ion-label
              >Checking the broadcast…</ion-label
            ></ion-item
          >
        }
        @if ($roomFirst()) {
          <ion-item
            ><ion-button
              data-test="open-room-first"
              (click)="openRoomRequested.emit()"
              >Open room</ion-button
            ></ion-item
          >
        }
        @if ($message()) {
          <ion-item
            ><ion-label
              class="ion-text-wrap"
              role="status"
              data-test="video-message"
              >{{ $message() }}</ion-label
            ></ion-item
          >
        }
        @if ($show() || $busy() || $message()) {
          <ion-item
            ><ion-button
              fill="clear"
              data-test="cancel-video"
              [disabled]="$sent()"
              (click)="cancel()"
              >Cancel video setup</ion-button
            ></ion-item
          >
        }
      </ion-list>
    </ion-card>
  `,
})
export class VideoStartPanelComponent implements OnDestroy {
  readonly context = input.required<VideoStartContext>();
  readonly attempted = output<void>();
  /** The host must open the demo room before going live: the dashboard opens it. */
  readonly openRoomRequested = output<void>();
  readonly $roomFirst = signal(false);
  private readonly source = inject(VideoStartSource);
  readonly $show = signal<PlannedShow | undefined>(undefined);
  readonly $url = signal('');
  readonly $key = signal('');
  readonly $second = signal(false);
  readonly $demoLimit = signal(false);
  readonly $secondURL = signal('');
  readonly $secondKey = signal('');
  readonly $busy = signal(false);
  readonly $sent = signal(false);
  // The picture: a linked channel (saved destinations) or a paste,
  // "Also stream vertical" and a background.
  readonly manageRoute = MANAGE_CHANNELS_ROUTE;
  readonly destinationText = destinationText;
  readonly optionChoice = optionChoice;
  readonly thumb = thumbURL;
  readonly $channelsLoading = signal(false);
  readonly $channelsUnavailable = signal(true);
  readonly $channels = signal<readonly StreamChannel[]>([]);
  readonly $presets = signal<readonly BackgroundOption[]>(PRESETS);
  readonly $channelID = signal('');
  readonly $channel = computed(() =>
    this.$channels().find((c) => c.channelID === this.$channelID()),
  );
  readonly $landscape = computed(() => landscapeDestinations(this.$channel()));
  readonly $portrait = computed(() => portraitDestination(this.$channel()));
  /** The host chose to paste a key although the channel has saved ones. */
  readonly $paste = signal(false);
  readonly $savedMode = computed(
    () => !!this.$landscape().length && !this.$paste(),
  );
  readonly $selectedIDs = signal<readonly string[]>([]);
  readonly $destinationLimit = computed(() =>
    this.$show()?.level?.demo ? 1 : 2,
  );
  readonly $vertical = signal(false);
  readonly $verticalURL = signal('');
  readonly $verticalKey = signal('');
  readonly $background = signal<BackgroundChoice>(defaultBackground(undefined));
  readonly $backgrounds = computed(() =>
    backgroundOptions(this.$channel(), this.$presets()),
  );
  /** No destination entered: the button goes live without streaming. */
  readonly $noStream = computed(() =>
    this.$savedMode()
      ? !this.$selectedIDs().length
      : noVideoTarget(this.$url(), this.$key()) && !this.$second(),
  );
  readonly $validTarget = computed(() =>
    this.$savedMode() ? this.validSaved() : this.validPasted(),
  );
  readonly invalidText =
    'To stream, enter a valid RTMP or RTMPS URL and key together for each distinct destination (and a vertical one to also stream vertical). To go live without streaming, leave them empty.';

  private validSaved(): boolean {
    const n = this.$selectedIDs().length;
    return (
      n <= this.$destinationLimit() &&
      (!this.$vertical() || !n || !!this.$portrait())
    );
  }

  private validPasted(): boolean {
    const url = this.$url(),
      key = this.$key();
    const ids = [
      url && key && validVideoTarget(url, key)
        ? endpointIdentity(url, key)
        : '',
    ];
    const firstOK =
      validOptionalVideoTarget(url, key) &&
      (!this.$second() ||
        // A second destination needs a first one.
        (!noVideoTarget(url, key) &&
          validVideoTarget(this.$secondURL(), this.$secondKey()) &&
          ids[0] !== endpointIdentity(this.$secondURL(), this.$secondKey())));
    if (!firstOK || !this.$vertical() || noVideoTarget(url, key))
      return firstOK;
    if (!validVideoTarget(this.$verticalURL(), this.$verticalKey()))
      return false;
    const v = endpointIdentity(this.$verticalURL(), this.$verticalKey());
    return (
      v !== ids[0] &&
      (!this.$second() ||
        v !== endpointIdentity(this.$secondURL(), this.$secondKey()))
    );
  }

  isBackground(option: BackgroundOption): boolean {
    return choiceKey(optionChoice(option)) === choiceKey(this.$background());
  }

  /** A new channel resets the picture to that channel's defaults. */
  pickChannel(channelID: string): void {
    this.$channelID.set(channelID);
    const channel = this.$channel();
    this.$paste.set(false);
    this.$selectedIDs.set(
      landscapeDestinations(channel)
        .slice(0, 1)
        .map((d) => d.id),
    );
    this.$vertical.set(!this.$show()?.level?.demo && defaultVertical(channel));
    this.$background.set(defaultBackground(channel));
  }

  toggleDestination(id: string): void {
    const ids = this.$selectedIDs();
    if (ids.includes(id)) this.$selectedIDs.set(ids.filter((x) => x !== id));
    else if (ids.length < this.$destinationLimit())
      this.$selectedIDs.set([...ids, id]);
  }

  setVertical(on: boolean): void {
    this.$vertical.set(on && !this.$show()?.level?.demo);
    if (!this.$vertical()) {
      this.$verticalURL.set('');
      this.$verticalKey.set('');
    }
  }

  private async loadChannels(
    context: VideoStartContext,
    controller: AbortController,
    spaceID: string,
  ): Promise<void> {
    this.$channelsLoading.set(true);
    try {
      const answer = await this.source.channels(spaceID, controller.signal);
      if (!this.current(context, controller)) return;
      this.$channelsUnavailable.set(!!answer?.channelsUnavailable);
      this.$channels.set(answer?.channels ?? []);
      if (answer?.presets?.length) this.$presets.set(answer.presets);
      const first = answer?.channels?.[0];
      if (first) this.pickChannel(first.channelID);
      if (this.pasteNext) this.$paste.set(true);
      this.pasteNext = false;
    } catch {
      // No picker: the host can still paste a key and pick a preset.
      if (this.current(context, controller))
        this.$channelsUnavailable.set(true);
    } finally {
      if (this.current(context, controller)) this.$channelsLoading.set(false);
    }
  }

  private picture(): VideoStartPicture {
    const channel = this.$channel();
    const background = this.$background();
    const ref = channel && {
      platform: channel.platform,
      channelID: channel.channelID,
    };
    if (this.$savedMode() && channel) {
      const destinationIDs = savedDestinationIDs(
        channel,
        this.$selectedIDs(),
        this.$vertical(),
      );
      return {
        channel: ref,
        destinationIDs,
        vertical: this.$vertical() && destinationIDs.length > 0,
        background,
      };
    }
    const vertical =
      this.$vertical() && !noVideoTarget(this.$url(), this.$key());
    return {
      ...(ref && { channel: ref }),
      vertical,
      ...(vertical && {
        verticalTarget: { url: this.$verticalURL(), key: this.$verticalKey() },
      }),
      background,
    };
  }
  readonly $message = signal('');
  private controller?: AbortController;
  /** Set by an unreadable saved key: the next form opens on paste. */
  private pasteNext = false;
  private destroyed = false;

  private current(
    context: VideoStartContext,
    controller: AbortController,
  ): boolean {
    return (
      !this.destroyed &&
      this.context() === context &&
      context.current() &&
      this.controller === controller &&
      !controller.signal.aborted
    );
  }

  private eligible(show: PlannedShow, code: string): boolean {
    return (
      show?.code === code &&
      !!show.id &&
      !!show.spaceID &&
      show.level?.kind === 'video' &&
      (show.state === 'scheduled' || show.state === 'live')
    );
  }

  async prepare(): Promise<void> {
    const context = this.context();
    if (this.$busy() || !context.current()) return;
    this.cancel();
    const controller = (this.controller = new AbortController());
    this.$busy.set(true);
    try {
      const show = await this.source.resolve(context.code, controller.signal);
      if (!this.current(context, controller)) return;
      if (!this.eligible(show, context.code)) {
        this.$message.set(
          'Only a scheduled or live video show can use this setup.',
        );
        return;
      }
      this.$show.set(show);
      await this.loadChannels(context, controller, show.spaceID);
    } catch {
      if (this.current(context, controller))
        this.$message.set(
          'We could not prepare this broadcast. Only the organiser can start it; check your access and connection.',
        );
    } finally {
      if (this.current(context, controller)) this.$busy.set(false);
    }
  }

  async start(): Promise<void> {
    const context = this.context();
    const selected = this.$show();
    if (!selected || this.$busy() || !context.current()) return;
    if (!this.$validTarget()) {
      this.$message.set(
        'To stream, enter a valid RTMP or RTMPS URL and key together for each distinct destination. To go live without streaming, leave them empty.',
      );
      return;
    }
    const controller = (this.controller = new AbortController());
    this.$busy.set(true);
    this.$message.set('');
    this.$roomFirst.set(false);
    const saved = this.$savedMode();
    const target =
      saved || this.$noStream()
        ? undefined
        : { url: this.$url(), key: this.$key() };
    const secondTarget =
      !saved && this.$second()
        ? { url: this.$secondURL(), key: this.$secondKey() }
        : undefined;
    const picture = this.picture();
    const streams = !!target || !!picture.destinationIDs?.length;
    let sent = false;
    try {
      // Re-resolve current organiser access; the write still reauthorizes on the server.
      const show = await this.source.resolve(context.code, controller.signal);
      if (!this.current(context, controller)) return;
      if (
        !this.eligible(show, context.code) ||
        show.id !== selected.id ||
        show.spaceID !== selected.spaceID
      ) {
        this.clearTarget();
        this.$show.set(undefined);
        this.$message.set('The show changed. Prepare the broadcast again.');
        return;
      }
      sent = true;
      this.$sent.set(true);
      const result = await this.source.start(
        show,
        target,
        controller.signal,
        secondTarget,
        picture,
      );
      if (!this.current(context, controller)) return;
      this.clearTarget();
      this.$show.set(undefined);
      this.$message.set(
        result?.id === show.id &&
          result.spaceID === show.spaceID &&
          result.code === show.code &&
          result.state === 'live'
          ? streams
            ? result.verticalStatus === 'failed'
              ? `The server accepted video Start. ${VERTICAL_STOPPED}`
              : 'The server accepted video Start. Check each streaming destination for the broadcast.'
            : 'The show is live in the call. Nothing is streamed out.'
          : UNKNOWN_VIDEO_START,
      );
    } catch (err) {
      this.$roomFirst.set(err instanceof GoLiveRefused && err.roomNotOpen);
      // An unreadable saved key: the next attempt offers the paste fields.
      this.pasteNext = err instanceof GoLiveRefused && err.keyUnreadable;
      // Never display or log transport errors, even if a future source includes the body.
      // A refusal of ours (the demo's) carries fixed product text and is safe to show.
      if (this.current(context, controller)) {
        this.clearTarget();
        this.$show.set(undefined);
        this.$message.set(
          err instanceof GoLiveRefused
            ? err.message
            : sent
              ? UNKNOWN_VIDEO_START
              : 'Access could not be confirmed. Prepare the broadcast again.',
        );
      }
    } finally {
      if (this.current(context, controller)) {
        this.$busy.set(false);
        this.$sent.set(false);
        if (sent) this.attempted.emit();
      }
    }
  }

  addSecond(): void {
    if (this.$show()?.level.demo) {
      this.$demoLimit.set(true);
      return;
    }
    this.$second.set(true);
  }
  removeSecond(): void {
    this.$demoLimit.set(false);
    this.$second.set(false);
    this.$secondURL.set('');
    this.$secondKey.set('');
  }
  private clearTarget(): void {
    this.removeSecond();
    this.$url.set('');
    this.$key.set('');
    this.$verticalURL.set('');
    this.$verticalKey.set('');
  }
  cancel(): void {
    if (this.$sent() && !this.destroyed) return;
    this.controller?.abort();
    this.controller = undefined;
    this.clearTarget();
    this.$show.set(undefined);
    this.$message.set('');
    this.$busy.set(false);
    this.$sent.set(false);
  }
  ngOnDestroy(): void {
    this.destroyed = true;
    this.cancel();
  }
}
