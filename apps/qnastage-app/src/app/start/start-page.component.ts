// askstage.tv/start: "Host your AMA" (every landing button links here).
// Sign-up at submit (rule signup-at-submit-principle): the channel first,
// sign-in in place only when the user presses Continue.
//
// Flow map:
//   landing [data-host] ──▶ /start ─Continue─▶ (signed out) sign in here
//        ─▶ setting up: organiser Space (OrganiserSpace.ensure) · YouTube
//           channel claim (videostreaming claim_channel) · first show drafted
//           (qnastage create_show, with the channel)
//        ─▶ YouTube: "Prove it's your channel" (the claim's code; Check →
//           verify_channel + link_space) ─▶ /studio/show/{code} (replaceUrl)
//        ─▶ Twitch, or a claim YouTube refused: /studio/show/{code} directly
//   Signed in, with a verified channel and no channel asked ─▶ /studio
//   Back: the toolbar's AskStage.TV (the app home); a refusal stays here
//   with its words and a Retry.
// Entry params: ?channel=&platform=&topic= (kept across a redirect sign-in
// through the auth panel's returnTo) and ?voucher= / ?code= (a discount
// link): kept on this device by #155's discount links once the account is
// known, and never put in Studio's URL (a voucher is a bearer ID).
// No new storage: every write is an existing endpoint.

import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  OnInit,
  signal,
  untracked,
} from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { IonAvatar } from '@ionic/angular/ion-avatar';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  type AuthPanelAccountReadyChange,
  AuthPanelComponent,
} from '@sneat/auth-ui';
import {
  QNASTAGE_DEVICE_STORE,
  QNASTAGE_PLANNER,
  QNASTAGE_PLANNING_API,
  QNASTAGE_TAB_STORE,
  QnastageDiscountLinks,
  errorCode,
  isDiscountCodeID,
  isVoucherID,
  COUNTERS_OF,
  DEFAULT_CALLER_SECONDS,
  DEFAULT_VISIBILITY,
  LAST_PLANNING_SPACE_KEY,
  newPlanRequestID,
  normalizeAskHandle,
  OrganiserSpace,
  OrganiserSpaceError,
  PlanLookup,
  validateAskHandle,
  type PlannedShow,
  type PlanningSpace,
} from '@sneat/extension-qnastage';
import { filter, firstValueFrom, timeout } from 'rxjs';
import { landingRootHref } from '../landing-root-href';
import {
  QNASTAGE_START_CHANNEL_API,
  type ChannelClaim,
  channelErrorCode,
  channelErrorText,
  claimGone,
  DEFINITE_CHANNEL_REFUSALS,
} from './start-channel-api';
import {
  parseStartChannel,
  START_CHANNEL_HINT,
  platformName,
  type StartChannel,
  type StartPlatform,
} from './start-channel';

export type StartStep = 'checking' | 'channel' | 'signin' | 'setup' | 'verify';
type TaskState = 'waiting' | 'busy' | 'done' | 'failed' | 'skipped';

/** A topic becomes the show title; the server takes 120 bytes, keep well under. */
export const TOPIC_MAX_CHARS = 80;
/**
 * This tab's note that it left /start for a redirect sign-in with what was
 * typed (the resume URL). Only a return that matches it continues on its own:
 * a /start?channel= link opened any other way waits for Continue, so a link
 * can never draft a show without the user's click (Neon review).
 */
export const START_PENDING_KEY = 'qnastage.startPending';
/** How long a return from sign-in waits for the account record. */
const ACCOUNT_WAIT_MS = 15_000;

/** A query param's first value, as queryParamMap.get() reads it. */
export function firstQueryValue(value: unknown): string | undefined {
  if (typeof value === 'string') return value;
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0];
  return undefined;
}

/** The draft's title: the topic, or "AMA with <handle>". */
export function draftTitle(topic: string, channel: StartChannel): string {
  const t = topic.trim().slice(0, TOPIC_MAX_CHARS);
  return t || `AMA with ${channel.handle}`;
}

@Component({
  selector: 'qnastage-start-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    AuthPanelComponent,
    IonAvatar,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonIcon,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSegment,
    IonSegmentButton,
    IonSpinner,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title
          ><a [href]="landingHref()" class="brand">AskStage.TV</a></ion-title
        >
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <main class="page">
        <header class="head">
          <h1>Host your AMA</h1>
          <p class="hint">
            Add your channel, sign in, and your first show is drafted in Studio,
            ready for a demo or to book.
          </p>
          <ol class="steps" aria-label="Steps">
            @for (s of stepNames; track s.id; let i = $index) {
              <li
                [class.current]="$stepIndex() === i"
                [class.done]="$stepIndex() > i"
                [attr.aria-current]="$stepIndex() === i ? 'step' : null"
              >
                {{ s.label }}
              </li>
            }
          </ol>
        </header>

        @let step = $step();
        @let ch = $channel();
        @if (step === 'checking') {
          <p class="checking enter" role="status" data-test="checking">
            <ion-spinner name="dots" aria-hidden="true" /> Opening your shows…
          </p>
        } @else if (step === 'channel') {
          <ion-card class="enter" data-test="channel-card">
            <ion-item-divider color="light" class="channel-head">
              <ion-label
                ><h2 tabindex="-1" data-step-heading>
                  Your channel
                </h2></ion-label
              >
              <ion-segment
                slot="end"
                data-test="platform"
                aria-label="Platform"
                [value]="$platform()"
                (ionChange)="setPlatform($any($event).detail.value)"
              >
                <ion-segment-button value="youtube"
                  ><ion-label>YouTube</ion-label></ion-segment-button
                >
                <ion-segment-button value="twitch"
                  ><ion-label>Twitch</ion-label></ion-segment-button
                >
              </ion-segment>
            </ion-item-divider>
            <form (submit)="$event.preventDefault(); continue()">
              <ion-list lines="none">
                <ion-item>
                  <ion-input
                    data-test="channel"
                    label="Channel link or @handle"
                    labelPlacement="stacked"
                    autocomplete="off"
                    autocapitalize="off"
                    inputmode="url"
                    enterkeyhint="next"
                    [placeholder]="
                      $platform() === 'twitch'
                        ? 'twitch.tv/yourname'
                        : 'youtube.com/@yourname'
                    "
                    [value]="$raw()"
                    (ionInput)="setRaw($event.detail.value ?? '')"
                    (ionBlur)="$touched.set(true)"
                  />
                </ion-item>
                <!-- One live region for the preview and the problem: it stays
                     in the page, so screen readers hear each change once. -->
                <div aria-live="polite">
                  @if (ch) {
                    <ion-item class="preview enter" data-test="preview">
                      <ion-avatar slot="start" [class]="ch.platform">
                        <span aria-hidden="true">{{ initial(ch) }}</span>
                      </ion-avatar>
                      <ion-label>
                        <h3 class="handle">{{ ch.handle }}</h3>
                        <p>
                          {{ platformName(ch.platform) }} ·
                          <a
                            data-test="open-channel"
                            [href]="ch.url"
                            target="_blank"
                            rel="noopener noreferrer"
                            aria-label="Open channel (opens in a new tab)"
                            >Open channel
                            <ion-icon name="open-outline" aria-hidden="true"
                          /></a>
                        </p>
                      </ion-label>
                    </ion-item>
                  } @else if ($touched() && $problem(); as problem) {
                    <ion-item class="enter" data-test="channel-problem">
                      <ion-note color="danger" class="ion-text-wrap">{{
                        problem
                      }}</ion-note>
                    </ion-item>
                  }
                </div>
                <ion-item>
                  <ion-input
                    data-test="ask-handle"
                    label="Your Ask page handle (optional)"
                    labelPlacement="stacked"
                    autocomplete="off"
                    autocapitalize="off"
                    [placeholder]="$askSuggestion() || 'alex'"
                    [value]="$askHandle()"
                    (ionInput)="setAskHandle($event.detail.value ?? '')"
                    (ionBlur)="$askTouched.set(true)"
                  />
                </ion-item>
                @let askCheck = $askEffectiveCheck();
                @if (($askHandle().trim() || $askSuggestion()) && !askCheck.problem) {
                  <ion-item lines="none" data-test="ask-handle-preview">
                    <ion-note class="ion-text-wrap"
                      >Audience link: askstage.tv/ask/{{
                        askCheck.handle
                      }}</ion-note
                    >
                  </ion-item>
                } @else if (
                  $askTouched() && $askHandle().trim() && askCheck.problem
                ) {
                  <ion-item lines="none" data-test="ask-handle-problem">
                    <ion-note color="danger" class="ion-text-wrap">{{
                      askCheck.problem
                    }}</ion-note>
                  </ion-item>
                }
                <ion-item>
                  <ion-input
                    data-test="topic"
                    label="Topic of your first AMA (optional)"
                    labelPlacement="stacked"
                    placeholder="Ask me anything about home studios"
                    enterkeyhint="go"
                    [maxlength]="topicMax"
                    [counter]="true"
                    [value]="$topic()"
                    (ionInput)="$topic.set($event.detail.value ?? '')"
                  />
                </ion-item>
              </ion-list>
              <div class="actions">
                <ion-button
                  type="submit"
                  data-test="continue"
                  [disabled]="
                    !ch || (!!$askHandle().trim() && !!$askHandleCheck().problem)
                  "
                  >Continue</ion-button
                >
              </div>
            </form>
          </ion-card>
          @if ($discountNote(); as note) {
            <p class="hint pad enter" data-test="discount-note">{{ note }}</p>
          }
        } @else if (step === 'signin') {
          @if (ch) {
            <ion-card class="enter" data-test="channel-summary">
              <ion-item-divider color="light">
                <ion-label><h2>Your channel</h2></ion-label>
                <ion-button
                  slot="end"
                  fill="clear"
                  size="small"
                  data-test="change-channel"
                  (click)="$step.set('channel')"
                  >Change</ion-button
                >
              </ion-item-divider>
              <ion-item lines="none">
                <ion-avatar slot="start" [class]="ch.platform">
                  <span aria-hidden="true">{{ initial(ch) }}</span>
                </ion-avatar>
                <ion-label>
                  <h3 class="handle">{{ ch.handle }}</h3>
                  <p>{{ platformName(ch.platform) }}</p>
                </ion-label>
              </ion-item>
            </ion-card>
          }
          <section class="signin enter" data-test="signin">
            <h2 tabindex="-1" data-step-heading>Sign in to save your show</h2>
            <sneat-auth-panel
              [returnTo]="$resumeUrl()"
              [showIntro]="false"
              (accountReadyChange)="accountReady($event)"
            />
          </section>
        } @else if (step === 'setup') {
          <ion-card class="enter" data-test="setup">
            <ion-item-divider color="light">
              <ion-label
                ><h2 tabindex="-1" data-step-heading>
                  Setting up your show
                </h2></ion-label
              >
            </ion-item-divider>
            <ion-list lines="none">
              @for (t of $tasks(); track t.id) {
                <ion-item [attr.data-test]="'task-' + t.id">
                  <span
                    slot="start"
                    class="task-state"
                    [class]="t.state"
                    aria-hidden="true"
                  >
                    @switch (t.state) {
                      @case ('busy') {
                        <ion-spinner name="crescent" />
                      }
                      @case ('done') {
                        <ion-icon name="checkmark-circle" color="success" />
                      }
                      @case ('failed') {
                        <ion-icon name="alert-circle" color="danger" />
                      }
                      @case ('skipped') {
                        <ion-icon name="remove-circle-outline" color="medium" />
                      }
                      @default {
                        <ion-icon name="ellipse-outline" color="medium" />
                      }
                    }
                  </span>
                  <ion-label class="ion-text-wrap">
                    {{ t.label }}
                    <span class="sr-only">: {{ taskWords[t.state] }}</span>
                    @if (t.note) {
                      <p>{{ t.note }}</p>
                    }
                  </ion-label>
                </ion-item>
              }
            </ion-list>
            @if ($error(); as error) {
              <p class="problem pad enter" role="alert" data-test="error">
                {{ error }}
              </p>
              @if ($askHandleFailed()) {
                <form (submit)="$event.preventDefault(); retryAskHandle()">
                  <ion-list lines="none">
                    <ion-item>
                      <ion-input
                        data-test="retry-ask-handle"
                        label="Try a different Ask page handle"
                        labelPlacement="stacked"
                        [placeholder]="$askSuggestion() || 'alex'"
                        autocomplete="off"
                        autocapitalize="off"
                        [value]="$askHandle()"
                        (ionInput)="setAskHandle($event.detail.value ?? '')"
                      />
                    </ion-item>
                    @if ($askHandle().trim() && !$askHandleCheckView().problem) {
                      <ion-item lines="none">
                        <ion-note
                          class="ion-text-wrap"
                          data-test="retry-ask-handle-preview"
                        >
                          Audience link: askstage.tv/ask/{{
                            $askHandleCheckView().handle
                          }}
                        </ion-note>
                      </ion-item>
                    }
                  </ion-list>
                  <div class="actions">
                    <ion-button
                      type="submit"
                      data-test="retry-ask-handle-save"
                      [disabled]="
                        $busy() ||
                        !$askHandle().trim() ||
                        !!$askHandleCheckView().problem
                      "
                      >Save handle &amp; continue</ion-button
                    >
                    <ion-button
                      fill="outline"
                      data-test="continue-without-handle"
                      [disabled]="$busy()"
                      (click)="continueWithoutAskHandle()"
                      >Continue anyway</ion-button
                    >
                  </div>
                </form>
              } @else {
                <div class="actions">
                  <ion-button data-test="retry" (click)="setUp()"
                    >Retry</ion-button
                  >
                  <ion-button
                    fill="outline"
                    data-test="back-to-channel"
                    (click)="backToChannel()"
                    >Change channel</ion-button
                  >
                </div>
              }
            }
          </ion-card>
        } @else if (step === 'verify') {
          @let claim = $claim();
          <ion-card class="enter" data-test="verify">
            <ion-item-divider color="light">
              <ion-label
                ><h2 tabindex="-1" data-step-heading>
                  Prove it's your channel
                </h2></ion-label
              >
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap">
                  Your show "{{ $show()?.title }}" is drafted. To stream to
                  {{ claim?.title || ch?.handle }} from Studio, show us it is
                  yours: add this code anywhere in its YouTube description.
                </ion-label>
              </ion-item>
              <ion-item>
                <ion-label>
                  <p>Your code</p>
                  <h2 class="code" data-test="claim-code">
                    {{ claim?.code }}
                  </h2>
                </ion-label>
                <ion-button
                  slot="end"
                  fill="outline"
                  data-test="copy-code"
                  (click)="copyCode()"
                  >{{ $copied() ? 'Copied' : 'Copy' }}</ion-button
                >
              </ion-item>
              <ion-item>
                <ion-label class="ion-text-wrap">
                  <a
                    href="https://studio.youtube.com/channel/editing/details"
                    target="_blank"
                    rel="noopener noreferrer"
                    >Open YouTube Studio<span class="sr-only">
                      (opens in a new tab)</span
                    ></a
                  >, paste the code into the description, save, then check. You
                  can remove it once we confirm.
                </ion-label>
              </ion-item>
            </ion-list>
            @if ($error(); as error) {
              <p class="problem pad enter" role="alert" data-test="error">
                {{ error }}
              </p>
            }
            @if ($verified()) {
              <p class="pad enter" role="status" data-test="verified">
                <ion-icon
                  name="checkmark-circle"
                  color="success"
                  aria-hidden="true"
                />
                Channel verified.{{ $error() ? '' : ' Opening your show…' }}
              </p>
            }
            <div class="actions">
              @if ($claimGone()) {
                <ion-button
                  data-test="new-code"
                  [disabled]="$busy()"
                  (click)="newCode()"
                  >Get a new code</ion-button
                >
              }
              <ion-button
                data-test="check"
                [disabled]="$busy() || $verified()"
                (click)="check()"
              >
                @if ($busy()) {
                  <ion-spinner name="dots" aria-hidden="true" />
                  <span class="sr-only">Checking</span>
                } @else {
                  Check now
                }
              </ion-button>
              <ion-button
                fill="outline"
                data-test="later"
                [disabled]="$busy()"
                (click)="openShow()"
                >{{
                  $verified() ? 'Open my show' : 'Later: open my show'
                }}</ion-button
              >
            </div>
          </ion-card>
        }
      </main>
    </ion-content>
  `,
  styles: `
    .page {
      max-width: 720px;
      margin: 0 auto;
      padding: 8px 0 32px;
    }
    .brand {
      color: inherit;
      text-decoration: none;
      font-weight: 700;
    }
    .head {
      padding: 8px 16px 0;
      h1 {
        margin: 0 0 4px;
        font-size: 24px;
      }
      p {
        margin: 0 0 8px;
      }
    }
    .hint {
      color: var(--ion-color-medium, #636469);
      font-size: 14px;
    }
    .pad {
      padding: 0 16px;
    }
    .sr-only {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
    [data-step-heading]:focus {
      outline: none;
    }
    .problem {
      color: var(--ion-color-danger, #c5000f);
    }
    .steps {
      display: flex;
      gap: 6px;
      list-style: none;
      margin: 4px 0 0;
      padding: 0;
      font-size: 12px;
      li {
        flex: 1;
        padding-top: 6px;
        border-top: 3px solid var(--ion-color-light-shade, #d7d8da);
        color: var(--ion-color-medium, #636469);
        transition:
          border-color 240ms ease,
          color 240ms ease;
      }
      li.done {
        border-color: var(--ion-color-primary-tint, #4c8dff);
      }
      li.current {
        border-color: var(--ion-color-primary, #3880ff);
        color: inherit;
        font-weight: 600;
      }
    }
    .checking {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 16px;
    }
    // The platform tabs sit in the card header, beside its title.
    .channel-head ion-label {
      flex: 1 0 auto;
    }
    // ion-segment's host is width: 100%; in the header it fits its tabs.
    .channel-head ion-segment {
      flex: 0 0 auto;
      width: fit-content;
      max-width: 60%;
      margin: 0;
    }
    .channel-head ion-segment-button {
      min-height: 36px;
      min-width: 84px;
    }
    ion-avatar {
      display: grid;
      place-items: center;
      width: 40px;
      height: 40px;
      font-weight: 700;
      color: #fff;
      background: var(--ion-color-medium, #636469);
    }
    ion-avatar.youtube {
      background: #c4302b;
    }
    ion-avatar.twitch {
      background: #6441a5;
    }
    .handle {
      font-weight: 700;
    }
    .preview a {
      color: inherit;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      padding: 8px 16px 16px;
    }
    .signin {
      padding: 8px 0 0;
      h2 {
        margin: 8px 16px 0;
        font-size: 18px;
      }
    }
    .task-state {
      display: grid;
      place-items: center;
      width: 24px;
      font-size: 22px;
    }
    .task-state.done ion-icon {
      animation: start-pop 320ms ease-out both;
    }
    .code {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 22px;
      letter-spacing: 0.08em;
      user-select: all;
    }
    // Transitions (UI bible: always add transitions): each step's card
    // enters with a short fade and slide; a finished task pops its check.
    .enter {
      animation: start-enter 200ms ease-out both;
    }
    @keyframes start-enter {
      from {
        opacity: 0;
        transform: translateY(8px);
      }
      to {
        opacity: 1;
        transform: none;
      }
    }
    @keyframes start-pop {
      0% {
        transform: scale(0.6);
        opacity: 0;
      }
      70% {
        transform: scale(1.15);
        opacity: 1;
      }
      100% {
        transform: none;
      }
    }
    @media (prefers-reduced-motion: reduce) {
      .enter,
      .task-state.done ion-icon {
        animation: none;
      }
      .steps li {
        transition: none;
      }
    }
  `,
})
export class StartPageComponent implements OnInit {
  // Query params (withComponentInputBinding).
  // A repeated key (?code=A&code=B) binds as an array: read its first value,
  // as queryParamMap.get() does (Carbon review).
  readonly channel = input(undefined, { transform: firstQueryValue });
  readonly platform = input(undefined, { transform: firstQueryValue });
  readonly handle = input(undefined, { transform: firstQueryValue });
  readonly topic = input(undefined, { transform: firstQueryValue });
  readonly voucher = input(undefined, { transform: firstQueryValue });
  readonly code = input(undefined, { transform: firstQueryValue });
  readonly lang = input(undefined, { transform: firstQueryValue });

  protected readonly landingHref = computed(() =>
    landingRootHref({ queryLang: this.lang() }),
  );
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly planner = inject(QNASTAGE_PLANNER);
  private readonly organiserSpace = inject(OrganiserSpace);
  private readonly planning = inject(QNASTAGE_PLANNING_API);
  private readonly channels = inject(QNASTAGE_START_CHANNEL_API);
  private readonly lookup = inject(PlanLookup);
  private readonly device = inject(QNASTAGE_DEVICE_STORE);
  private readonly tab = inject(QNASTAGE_TAB_STORE);
  /** #155's discount links: the one place a voucher or code is kept. */
  private readonly discountLinks = inject(QnastageDiscountLinks);
  /** Signed in: undefined while auth is still being restored. */
  private readonly $signedIn = toSignal(this.planner.signedIn, {
    initialValue: undefined,
  });
  private readonly $userID = toSignal(this.planner.userID, {
    initialValue: undefined,
  });
  /** What #155's discount links hold for this visitor (the voucher wins). */
  private readonly $discountHeld = signal<'voucher' | 'code' | undefined>(
    undefined,
  );
  /** Set once the page is gone: late answers never navigate (Neon review). */
  private destroyed = false;

  protected readonly platformName = platformName;
  protected readonly taskWords: Record<TaskState, string> = {
    waiting: 'waiting',
    busy: 'in progress',
    done: 'done',
    failed: 'failed',
    skipped: 'skipped',
  };
  protected readonly topicMax = TOPIC_MAX_CHARS;
  protected readonly stepNames = [
    { id: 'channel', label: '1 · Channel' },
    { id: 'signin', label: '2 · Sign in' },
    { id: 'show', label: '3 · Your show' },
  ] as const;

  protected readonly $step = signal<StartStep>('checking');
  protected readonly $platform = signal<StartPlatform>('youtube');
  protected readonly $raw = signal('');
  protected readonly $askHandle = signal('');
  private readonly $askEdited = signal(false);
  protected readonly $askTouched = signal(false);
  protected readonly $topic = signal('');
  private readonly $askHandleCheck = computed(() =>
    validateAskHandle(this.$askHandle()),
  );
  protected readonly $askHandleCheckView = this.$askHandleCheck;
  private readonly $parsed = computed(() =>
    parseStartChannel(this.$raw(), this.$platform()),
  );
  protected readonly $channel = computed(() => this.$parsed()?.channel);
  protected readonly $askSuggestion = computed(() => {
    const ch = this.$channel();
    return ch ? normalizeAskHandle(ch.handle) : '';
  });
  protected readonly $askEffectiveCheck = computed(() => {
    const raw = this.$askHandle().trim() || this.$askSuggestion();
    return raw ? validateAskHandle(raw) : { handle: '' };
  });
  protected readonly $problem = computed(() => this.$parsed()?.problem);

  protected readonly $space = signal<PlanningSpace | undefined>(undefined);
  protected readonly $claim = signal<ChannelClaim | undefined>(undefined);
  /** The channel as YouTube names it, once known (claim or the user's own). */
  private readonly $resolved = signal<
    { readonly channelID: string; readonly handle?: string } | undefined
  >(undefined);
  /** verify_channel succeeded; a retry only links (Neon review). */
  private readonly $proved = signal(false);
  /** The claim expired or is gone: offer a new code. */
  protected readonly $claimGone = signal(false);
  /** The channel field was left once: its problem shows from then on. */
  protected readonly $touched = signal(false);
  /** The channel is already the user's own and linked: nothing to prove. */
  private readonly $owned = signal(false);
  protected readonly $show = signal<PlannedShow | undefined>(undefined);
  private readonly $channelState = signal<{
    state: TaskState;
    note?: string;
  }>({ state: 'waiting' });
  private readonly $askClaimState = signal<{
    state: TaskState;
    note?: string;
    handle?: string;
  }>({ state: 'waiting' });
  protected readonly $askHandleFailed = computed(
    () => this.$askClaimState().state === 'failed',
  );
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $verified = signal(false);
  protected readonly $copied = signal(false);
  /**
   * One create per channel: a retry after a lost answer never makes a second
   * show; "Change channel" draws a new one (a new channel is a new show).
   */
  private requestID = newPlanRequestID();

  protected readonly $stepIndex = computed(() => {
    const step = this.$step();
    return step === 'signin'
      ? 1
      : step === 'setup' || step === 'verify'
        ? 2
        : 0;
  });

  protected readonly $tasks = computed(() => {
    const space = this.$space();
    const show = this.$show();
    const ch = this.$channel();
    const busy = this.$busy();
    const failed = !!this.$error();
    const pending = (done: boolean, current: boolean): TaskState =>
      done
        ? 'done'
        : current
          ? failed
            ? 'failed'
            : busy
              ? 'busy'
              : 'waiting'
          : 'waiting';
    const channel = this.$channelState();
    const askState = this.$askClaimState();
    const askHandle = this.$askEffectiveCheck().handle;
    const baseTasks: {
      id: string;
      label: string;
      state: TaskState;
      note?: string;
    }[] = [
      {
        id: 'space',
        label: 'Your shows',
        state: pending(!!space, !space),
      },
      {
        id: 'channel',
        label: ch
          ? `${platformName(ch.platform)} channel ${ch.handle}`
          : 'Your channel',
        state: channel.state,
        note: channel.note,
      },
      {
        id: 'show',
        label: 'First show drafted',
        state: pending(
          !!show,
          !!space && channel.state !== 'waiting' && channel.state !== 'busy',
        ),
      },
    ];
    if (
      (this.$askHandle().trim() || this.$askSuggestion()) &&
      this.planning.claimAskPage
    ) {
      baseTasks.push({
        id: 'ask',
        label: askHandle
          ? `Ask page askstage.tv/ask/${askHandle}`
          : 'Your Ask page',
        state: askState.state,
        note: askState.note,
      });
    }
    return baseTasks;
  });

  /**
   * The link's valid discount IDs, for this page's own return URL only, and
   * only while this visitor still holds a discount: after another account
   * signs out here, the next one's sign-in never carries its IDs (Neon).
   */
  protected readonly $discount = computed(() => {
    const out: Record<string, string> = {};
    if (!this.$discountHeld()) return out;
    const voucher = this.voucher()?.trim();
    const code = this.code()?.trim();
    if (isVoucherID(voucher)) out['voucher'] = voucher;
    if (isDiscountCodeID(code)) out['code'] = code;
    return out;
  });

  protected readonly $discountNote = computed(() => {
    const held = this.$discountHeld();
    if (held === 'voucher')
      return 'Your gift voucher comes with you to checkout.';
    if (held === 'code')
      return 'Your discount code comes with you to checkout.';
    return undefined;
  });

  /** Where a redirect sign-in returns: this page, with what was typed. */
  protected readonly $resumeUrl = computed(() => {
    const ch = this.$channel();
    const q = new URLSearchParams();
    if (ch) {
      q.set('channel', this.$raw().trim());
      q.set('platform', ch.platform);
    }
    const askHandle = this.$askEdited() ? this.$askHandle().trim() : '';
    if (askHandle) q.set('handle', askHandle);
    const topic = this.$topic().trim();
    if (topic) q.set('topic', topic);
    for (const [k, v] of Object.entries(this.$discount())) q.set(k, v);
    const query = q.toString();
    return query ? `/start?${query}` : '/start';
  });

  protected initial(ch: StartChannel): string {
    return ch.handle.replace(/^@/, '').charAt(0).toUpperCase() || '?';
  }

  protected setPlatform(value: unknown): void {
    if (value === 'youtube' || value === 'twitch') this.$platform.set(value);
  }

  protected setRaw(value: string): void {
    this.$raw.set(value);
    // A pasted link names its platform: follow it in the segment.
    const ch = this.$channel();
    if (ch && ch.platform !== this.$platform()) this.$platform.set(ch.platform);
  }

  protected setAskHandle(value: string): void {
    this.$askEdited.set(true);
    this.$askHandle.set(value);
    if (this.$step() !== 'setup') this.$askClaimState.set({ state: 'waiting' });
  }

  constructor() {
    this.destroyRef.onDestroy(() => (this.destroyed = true));
    // A link's voucher or code is kept as /studio?voucher= or ?code= keeps it
    // (discount-links.ts, #155): the first show's create_show and checkout
    // send it from there, so it survives sign-in and reaches checkout
    // whatever page comes next. Read again if the query changes in place.
    // Only once auth is known (Carbon review): /start mounts before a
    // returning account is restored, and a capture then would read as
    // signed out and replace that account's held links. The note follows
    // sign-out and account changes. enter() also syncs before it acts.
    // A signed-in user's address bar loses the IDs once they are kept (a
    // voucher is a bearer ID; Carbon review). The account ID is read too, so
    // an account switch updates the note.
    effect(() => {
      const signedIn = this.$signedIn();
      this.$userID();
      this.voucher();
      this.code();
      if (signedIn === undefined) return;
      untracked(() => {
        this.syncDiscount();
        if (this.entered) this.dropDiscountFromUrl();
      });
    });
    // Each new step's heading takes focus, so keyboard and screen-reader
    // users land on it (not on the first view: the page keeps its focus).
    const host = inject(ElementRef<HTMLElement>);
    const injector = inject(Injector);
    let first = true;
    effect(() => {
      const step = this.$step();
      if (step === 'checking') return;
      if (first) {
        first = false;
        return;
      }
      afterNextRender(
        () =>
          (
            host.nativeElement.querySelector(
              '[data-step-heading]',
            ) as HTMLElement | null
          )?.focus(),
        { injector },
      );
    });
  }

  ngOnInit(): void {
    const platform = this.platform();
    if (platform === 'youtube' || platform === 'twitch')
      this.$platform.set(platform);
    if (this.channel()) this.setRaw(this.channel() ?? '');
    const handle = this.handle();
    if (handle) {
      this.$askEdited.set(true);
      this.$askHandle.set(handle);
    }
    const topic = this.topic();
    if (topic) this.$topic.set(topic.slice(0, TOPIC_MAX_CHARS));
    void this.enter();
  }

  /** enter() has read the first view (and its sign-in return URL). */
  private entered = false;
  /** Set while the URL clean-up, or a way off this page, is in flight. */
  private stripping = false;
  /** Each clean-up's own token: a late answer never clears a newer one. */
  private stripOp = 0;
  private leaving = false;
  /**
   * Signed in, the IDs are kept: they leave this page's URL, once, and
   * never while the page is leaving (a navigation here would cancel that
   * one; Neon review).
   */
  private dropDiscountFromUrl(): void {
    if (this.stripping || this.leaving || this.destroyed) return;
    if (this.$signedIn() !== true) return;
    if (this.voucher() === undefined && this.code() === undefined) return;
    this.stripping = true;
    const op = ++this.stripOp;
    const done = () => {
      if (this.stripOp === op) this.stripping = false;
    };
    // Done: the inputs clear and nothing re-runs. Cancelled: retried by the
    // next query change or a refused way off this page.
    this.router
      .navigate([], {
        relativeTo: this.route,
        queryParams: { voucher: null, code: null },
        queryParamsHandling: 'merge',
        preserveFragment: true,
        replaceUrl: true,
      })
      .then(done, done);
  }

  /** Leaves /start; false (and the page stays usable) if it was cancelled. */
  private async leave(commands: unknown[]): Promise<boolean> {
    this.leaving = true;
    try {
      if (await this.router.navigate(commands, { replaceUrl: true }))
        return true;
    } catch {
      // A failed navigation: the page stays.
    }
    this.leaving = false;
    // A clean-up this way superseded is over: retry it now.
    this.stripOp++;
    this.stripping = false;
    this.dropDiscountFromUrl();
    return false;
  }

  /** The link's IDs, each kept once per page; the note shows what is held. */
  private discountSeen?: string;
  private syncDiscount(): void {
    const voucher = this.voucher()?.trim();
    const code = this.code()?.trim();
    const key = `${voucher ?? ''}|${code ?? ''}`;
    if (key !== this.discountSeen) {
      this.discountSeen = key;
      this.discountLinks.capture(voucher, code);
    }
    this.$discountHeld.set(this.discountLinks.effective());
  }

  /** First view: a signed-in user skips ahead; everyone else starts at the channel. */
  private async enter(): Promise<void> {
    let signedIn: boolean | undefined;
    try {
      signedIn = await firstValueFrom(
        this.planner.signedIn.pipe(
          filter((s) => s !== undefined),
          takeUntilDestroyed(this.destroyRef),
        ),
      );
    } catch {
      return; // destroyed
    }
    // Kept before anything navigates or drafts (Neon review): the effect
    // may not have run yet when auth resolves.
    this.syncDiscount();
    if (!signedIn) {
      this.entered = true;
      this.$step.set('channel');
      return;
    }
    if (this.$channel()) {
      // Back from this tab's redirect sign-in: continue once the account is
      // ready. Any other link with a channel waits for Continue.
      const pending = this.tab.get(START_PENDING_KEY);
      this.tab.remove(START_PENDING_KEY);
      const resumed = pending === this.$resumeUrl();
      this.entered = true;
      this.dropDiscountFromUrl();
      if (resumed) {
        await this.accountSettled();
        if (this.destroyed) return;
        void this.setUp();
      } else {
        this.$step.set('channel');
      }
      return;
    }
    this.entered = true;
    this.dropDiscountFromUrl();
    try {
      const mine = await this.channels.myChannels();
      if (this.destroyed) return;
      if (mine.some((c) => c.status === 'verified')) {
        if (await this.leave(['/studio'])) return;
      }
    } catch {
      // No channel module or no answer: the channel step still works.
    }
    this.$step.set('channel');
  }

  /** The user record is read (or failed, or slow): setUp's own steps say why if not. */
  private async accountSettled(): Promise<void> {
    try {
      await firstValueFrom(
        this.planner.account.pipe(
          filter((a) => a !== 'loading'),
          timeout(ACCOUNT_WAIT_MS),
          takeUntilDestroyed(this.destroyRef),
        ),
      );
    } catch {
      // Slow or destroyed: OrganiserSpace.ensure waits and explains.
    }
  }

  protected async continue(): Promise<void> {
    if (!this.$channel()) return;
    const signedIn = await firstValueFrom(this.planner.signedIn);
    if (signedIn) {
      void this.setUp();
    } else {
      // A redirect sign-in (Google, Microsoft, an email link) comes back to
      // the resume URL: this tab remembers that it sent the user there.
      this.tab.set(START_PENDING_KEY, this.$resumeUrl());
      this.$step.set('signin');
    }
  }

  protected accountReady(change: AuthPanelAccountReadyChange): void {
    if (change.ready && this.$step() === 'signin') {
      this.tab.remove(START_PENDING_KEY);
      void this.setUp();
    }
  }

  protected backToChannel(): void {
    this.$error.set(undefined);
    this.$claim.set(undefined);
    this.$resolved.set(undefined);
    this.$proved.set(false);
    this.$claimGone.set(false);
    this.$owned.set(false);
    this.$show.set(undefined);
    this.$channelState.set({ state: 'waiting' });
    this.$askClaimState.set({ state: 'waiting' });
    this.requestID = newPlanRequestID();
    this.$step.set('channel');
  }

  protected async retryAskHandle(): Promise<void> {
    this.$error.set(undefined);
    this.$askClaimState.set({ state: 'waiting' });
    await this.setUp();
  }

  protected async continueWithoutAskHandle(): Promise<void> {
    this.$error.set(undefined);
    this.$askClaimState.set({ state: 'skipped', note: 'Set later in Studio.' });
    if (this.$claim() && !this.$owned()) this.$step.set('verify');
    else await this.openShow();
  }

  /** Space, channel, show: each done once, so Retry picks up where it failed. */
  async setUp(): Promise<void> {
    const ch = this.$channel();
    if (!ch || this.$busy()) return;
    this.$step.set('setup');
    this.$error.set(undefined);
    this.$busy.set(true);
    try {
      let space = this.$space();
      if (!space) {
        try {
          space = await this.organiserSpace.ensure();
          if (this.destroyed) return;
        } catch (err) {
          this.$error.set(
            err instanceof OrganiserSpaceError && err.message === 'member only'
              ? 'Only your team’s owner or an admin can plan shows. Ask them to make you an admin.'
              : 'We could not set up your shows. Check the connection and try again.',
          );
          return;
        }
        this.$space.set(space);
      }
      if (this.destroyed) return;
      // Waiting, or refused last time: (re)claim, so a retry says why again.
      const claimState = this.$channelState().state;
      if (claimState === 'waiting' || claimState === 'failed')
        await this.claimChannel(ch, space);
      if (this.destroyed || this.$channelState().state === 'failed') return;
      if (!this.$show()) {
        try {
          const resolved = this.$resolved();
          const show = await this.planning.createShow({
            spaceID: space.id,
            requestID: this.requestID,
            title: draftTitle(this.$topic(), ch),
            channel: {
              platform: ch.platform,
              handle: resolved?.handle || ch.handle,
              ...(resolved ? { channelID: resolved.channelID } : {}),
            },
            settings: {
              visibility: DEFAULT_VISIBILITY,
              callerSeconds: DEFAULT_CALLER_SECONDS,
              counters: COUNTERS_OF.small,
            },
            level: { kind: 'video' },
          });
          this.$show.set(show);
        } catch {
          this.$error.set(
            'We could not tell whether your show was drafted. Retry: it will not be made twice.',
          );
          return;
        }
      }
      if (this.destroyed) return;
      const rawWanted = this.$askHandle().trim() || this.$askSuggestion();
      const wanted = this.$askEffectiveCheck();
      if (
        rawWanted &&
        wanted.handle &&
        !wanted.problem &&
        this.planning.claimAskPage &&
        this.$askClaimState().state !== 'done'
      ) {
        this.$askClaimState.set({ state: 'busy' });
        let skipClaim = false;
        if (!this.$askEdited() && this.planning.getAskPage) {
          const existing = await this.planning
            .getAskPage(space.id)
            .catch(() => undefined);
          if (this.destroyed) return;
          if (existing) {
            this.$askClaimState.set({
              state: 'done',
              note: `askstage.tv/ask/${existing.handle}`,
              handle: existing.handle,
            });
            skipClaim = true;
          } else if (existing === undefined) {
            this.$askClaimState.set({
              state: 'skipped',
              note: 'Set later in Studio.',
            });
            skipClaim = true;
          }
        }
        if (!skipClaim) {
          try {
            const claimed = await this.planning.claimAskPage(
              space.id,
              wanted.handle,
            );
            if (this.destroyed) return;
            this.$askClaimState.set({
              state: 'done',
              note: `askstage.tv/ask/${claimed.handle}`,
              handle: claimed.handle,
            });
          } catch (err) {
            if (this.destroyed) return;
            const unavailable = errorCode(err) === 'ask_handle_unavailable';
            this.$askClaimState.set({
              state: 'failed',
              note: unavailable
                ? 'That handle is already taken.'
                : 'Could not claim this handle.',
            });
            this.$error.set(
              unavailable
                ? `Handle "${wanted.handle}" is unavailable. Choose another handle or continue to Studio to pick one later.`
                : 'Your show was drafted, but we could not claim your Ask page handle. Choose another handle or continue to Studio to set it later.',
            );
            return;
          }
        }
      }
    } finally {
      this.$busy.set(false);
    }
    if (this.destroyed) return;
    if (this.$claim() && !this.$owned()) this.$step.set('verify');
    else await this.openShow();
  }

  /** YouTube: start the description-code claim. Never blocks the draft. */
  private async claimChannel(
    ch: StartChannel,
    space: PlanningSpace,
  ): Promise<void> {
    if (ch.platform !== 'youtube') {
      this.$channelState.set({
        state: 'skipped',
        note: 'Twitch channels are verified later.',
      });
      return;
    }
    this.$channelState.set({ state: 'busy' });
    try {
      const claim = await this.channels.claim(ch.locator);
      this.$claim.set(claim);
      this.$resolved.set({ channelID: claim.channelID, handle: claim.handle });
      this.$channelState.set({ state: 'done', note: 'Verification started' });
    } catch (err) {
      const code = channelErrorCode(err);
      if (code === 'channel_already_verified') {
        // Already the user's own: link it to these shows, nothing to prove.
        const own = (await this.channels.myChannels().catch(() => []))
          .filter((c) => c.status === 'verified')
          .find(
            (c) =>
              c.handle?.toLowerCase() === ch.handle.toLowerCase() ||
              c.channelID === ch.handle,
          );
        if (own) {
          await this.channels
            .linkSpace(own.channelID, space.id)
            .catch(() => undefined);
          this.$resolved.set({ channelID: own.channelID, handle: own.handle });
          this.$owned.set(true);
          this.$channelState.set({ state: 'done', note: 'Already verified' });
          return;
        }
      }
      if (code && DEFINITE_CHANNEL_REFUSALS.has(code)) {
        // This channel cannot be used as typed: stop before drafting a show.
        const text = channelErrorText(err, START_CHANNEL_HINT);
        this.$channelState.set({ state: 'failed', note: text });
        this.$error.set(text);
        return;
      }
      // YouTube or the network is down: draft anyway, verify later.
      this.$channelState.set({
        state: 'skipped',
        note: channelErrorText(
          err,
          'We could not reach YouTube. Verify the channel later from Studio.',
        ),
      });
    }
  }

  protected async check(): Promise<void> {
    const claim = this.$claim();
    const space = this.$space();
    if (!claim || !space || this.$busy() || this.leaving) return;
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      // Proven once is proven: a retry after a failed link only links.
      if (!this.$proved()) {
        await this.channels.verify(claim.channelID);
        this.$proved.set(true);
      }
      await this.channels.linkSpace(claim.channelID, space.id);
      this.$verified.set(true);
    } catch (err) {
      this.$claimGone.set(!this.$proved() && claimGone(err));
      this.$error.set(
        channelErrorText(err, 'We could not check right now. Try again soon.'),
      );
      return;
    } finally {
      this.$busy.set(false);
    }
    await this.openShow();
  }

  /** The code expired: ask for a new one (claim_channel repeats as a new code). */
  protected async newCode(): Promise<void> {
    const ch = this.$channel();
    if (!ch || this.$busy() || this.leaving) return;
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      const claim = await this.channels.claim(ch.locator);
      this.$claim.set(claim);
      this.$claimGone.set(false);
      this.$copied.set(false);
    } catch (err) {
      this.$error.set(
        channelErrorText(err, 'We could not get a new code. Try again soon.'),
      );
    } finally {
      this.$busy.set(false);
    }
  }

  protected async copyCode(): Promise<void> {
    const code = this.$claim()?.code;
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code);
      this.$copied.set(true);
    } catch {
      // No clipboard: the code is selectable (user-select: all).
    }
  }

  /** Exit: Studio on the drafted show, with the demo and booking choices. */
  protected async openShow(): Promise<void> {
    const show = this.$show();
    if (!show || this.destroyed || this.leaving) return; // one way out
    this.device.set(LAST_PLANNING_SPACE_KEY, show.spaceID);
    this.lookup.hold(show);
    this.$error.set(undefined);
    let handle = this.$askClaimState().handle;
    if (!handle) {
      try {
        const ap = await this.planning.getAskPage?.(show.spaceID);
        handle = ap?.handle;
      } catch {
        // Fall back to /studio when handle cannot be read.
      }
    }
    const target: string[] = handle
      ? ['/studio/p', handle, show.code]
      : ['/studio'];
    if (!(await this.leave(target)) && !this.destroyed)
      this.$error.set('We could not open your show. Try again.');
  }
}
