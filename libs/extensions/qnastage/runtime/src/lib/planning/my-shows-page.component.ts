// /studio (AskStage Studio): multi-page creator workspace and aggregated
// dashboard. Each AskStage page is backed by a Sneat group Space (the internal
// word "Space" is never shown in UI copy) and owns a permanent
// askstage.tv/ask/<handle> URL, up to 5 connected channels (YouTube, Twitch,
// Kick, TikTok, X, Instagram, Podcast, Other), and its planned/live/completed
// shows.
//
// Entry: side menu "Studio", planned page "My shows", after delete.
// Exits: "Plan a show" -> /studio/show/new?space=; show -> /studio/show/{code};
// "Open Ask page" -> /ask/{handle}; "Manage show purchases" -> /purchases?space=;
// "Open a show by code" -> /studio/show/{code}.

import { QNASTAGE_APP_HOME } from '../app-home';
import {
  publicShowDisplay,
  publicShowPath,
  studioNewShowPath,
  studioPagePath,
  studioShowPath,
  suggestAskHandle,
} from '../show-urls';
import { showCodeFrom } from '../audience/question-form';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  QNASTAGE_DEVICE_STORE,
  LAST_PLANNING_SPACE_KEY,
} from './organiser-space';
import { QNASTAGE_PLANNER, type PlanningSpace } from './planner';
import { startText, STATE_TEXT } from './plan-labels';
import {
  QNASTAGE_PLANNING_API,
  NOT_STARTED_LIMIT,
  channelExternalUrl,
  normalizeAskHandle,
  platformMeta,
  validateAskHandle,
  type AskPageInfo,
  type PageChannel,
  type PlannedShow,
} from './planning-api';
import { CANCEL_CONFIRM, cancelErrorText } from './planning-actions';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { errorCode } from '../api-errors';
import { planningErrorText } from './planning-errors';
import { ChangeDateFormComponent } from './change-date-form.component';
import { CopyLinkComponent } from './copy-link.component';
import { QnastageDiscountLinks } from './discount-links';
import { StudioDiscountsComponent } from './studio-discounts.component';
import { StudioChannelEditorComponent } from './studio-channel-editor.component';
import {
  StudioCreatePageCardComponent,
  type CreatedAskPage,
} from './studio-create-page-card.component';

type ShowsTab = 'planning' | 'live' | 'completed';

/** Scope value for the aggregated multi-page dashboard view. */
export const STUDIO_ALL_SCOPE = 'all';

/** The near-limit note shows from this many upcoming and live shows. */
const NEAR_LIMIT_FROM = NOT_STARTED_LIMIT - 3;

type ListState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'ready'; readonly shows: readonly PlannedShow[] };

interface PageMetaState {
  readonly loading: boolean;
  readonly askPage?: AskPageInfo | null;
  readonly channels: readonly PageChannel[];
  readonly error?: string;
}

const EMPTY_PAGE_META: PageMetaState = {
  loading: false,
  askPage: undefined,
  channels: [],
};

function compareActiveShows(a: PlannedShow, b: PlannedShow): number {
  const rank = (s: PlannedShow) =>
    s.state === 'live' ? 0 : s.state === 'scheduled' ? 1 : 2;
  const r = rank(a) - rank(b);
  if (r !== 0) return r;
  if (a.state === 'scheduled' && b.state === 'scheduled') {
    return (a.start ?? '').localeCompare(b.start ?? '');
  }
  return b.createdAt.localeCompare(a.createdAt);
}

@Component({
  selector: 'qnastage-my-shows-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrls: ['./planning-page.scss', './studio-page.scss'],
  imports: [
    ChangeDateFormComponent,
    CopyLinkComponent,
    StudioDiscountsComponent,
    StudioChannelEditorComponent,
    StudioCreatePageCardComponent,
    RouterLink,
    IonBadge,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSegment,
    IonSegmentButton,
    IonSkeletonText,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title>
          <span class="studio-brand">
            <a [routerLink]="appHome" class="brand">AskStage.TV</a>
            <span class="studio-pill">Studio</span>
          </span>
        </ion-title>
        @if ($spaces()?.length) {
          <ion-buttons slot="end">
            <ion-button
              shape="round"
              fill="outline"
              size="small"
              data-test="header-new-page"
              (click)="openNewPage()"
              >+ New page</ion-button
            >
            <ion-button
              shape="round"
              fill="solid"
              color="primary"
              size="small"
              data-test="header-plan-show"
              (click)="planShow($spaceID())"
              >Plan a show</ion-button
            >
          </ion-buttons>
        }
      </ion-toolbar>
    </ion-header>

    <ion-content class="cardy">
      <div class="studio-shell">
        @if ($heldDiscount(); as held) {
          <ion-card data-test="discount-held">
            <ion-item-divider color="light">
              <ion-label><h2>Your discount is saved</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap"
                  >{{ held }} off your first paid show: it is applied at
                  checkout. Link your channel to use it.</ion-label
                >
              </ion-item>
            </ion-list>
          </ion-card>
        }

        @let spaces = $spaces();
        @let members = $memberSpaces();

        @if ($account() === 'failed') {
          <div class="page">
            <ion-card data-test="account-failed">
              <ion-item-divider color="light">
                <ion-label><h2>We could not load your account</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap"
                    >Check the connection and try again.</ion-label
                  >
                  <ion-button
                    slot="end"
                    fill="outline"
                    data-test="account-retry"
                    (click)="retryAccount()"
                    >Retry</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          </div>
        } @else if (spaces === undefined || members === undefined) {
          <div class="page">
            <ion-card data-test="loading">
              <ion-item-divider color="light">
                <ion-label><h2>Shows</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item
                  ><ion-skeleton-text animated style="width: 60%"
                /></ion-item>
                <ion-item
                  ><ion-skeleton-text animated style="width: 40%"
                /></ion-item>
              </ion-list>
            </ion-card>
          </div>
        } @else if (!spaces.length && members) {
          <div class="page">
            <ion-card data-test="ask-owner">
              <ion-item-divider color="light">
                <ion-label><h2>Ask your team's owner</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap">
                    You are on a team, but only its owner or an admin can plan
                    shows. Ask the owner to make you an admin.
                  </ion-label>
                </ion-item>
              </ion-list>
            </ion-card>
          </div>
        } @else if (!spaces.length) {
          <div class="page">
            @if ($creatingPage()) {
              <qnastage-studio-create-page-card
                (created)="onPageCreated($event)"
                (cancelled)="closeNewPage()"
              />
            }
            <ion-card data-test="first-plan">
              <ion-item-divider color="light">
                <ion-label><h2>Welcome to AskStage Studio</h2></ion-label>
              </ion-item-divider>
              <div class="hero-band">
                <p class="hero-kicker">Creator Studio</p>
                <h1 class="hero-title">Start your first Ask page or show</h1>
                <p class="hero-sub" data-test="empty">
                  No planned shows yet. Plan your first one: it stays private
                  until you publish it.
                </p>
              </div>
              <div class="actions">
                <ion-button
                  data-test="plan-a-show"
                  (click)="openNewPage()"
                  >Create your first Ask page</ion-button
                >
                <ion-button
                  fill="outline"
                  data-test="new-page-btn"
                  (click)="openNewPage()"
                  >+ Create Ask page</ion-button
                >
                <ion-button
                  fill="clear"
                  data-test="toggle-open-by-code"
                  (click)="toggleOpenByCode()"
                  >Open a show by code</ion-button
                >
              </div>
              @if ($showCodeOpen()) {
                <form
                  class="code-inline enter"
                  data-test="open-by-code-form"
                  (submit)="$event.preventDefault(); openByCode()"
                >
                  <ion-input
                    data-test="show-code"
                    label="Show code"
                    labelPlacement="stacked"
                    placeholder="k7f2xm"
                    autocapitalize="off"
                    [value]="$codeInput()"
                    (ionInput)="onCodeInput($event.detail.value ?? '')"
                  />
                  <div class="code-inline-actions">
                    <ion-button
                      type="submit"
                      size="small"
                      data-test="open-show"
                      [disabled]="!$parsedCode()"
                      >Open in Studio</ion-button
                    >
                    <ion-button
                      type="button"
                      fill="clear"
                      size="small"
                      (click)="toggleOpenByCode()"
                      >Cancel</ion-button
                    >
                  </div>
                  <ion-note class="hint">
                    @if ($codeTouched() && !$parsedCode()) {
                      <span class="problem"
                        >A show code is 6 letters and digits, like k7f2xm.</span
                      >
                    } @else {
                      For a show you host or moderate
                    }
                  </ion-note>
                </form>
              }
            </ion-card>
            <qnastage-studio-discounts />
          </div>
        } @else {
          @let scope = $scope();
          @let isDashboard = scope === allScope;
          @let activePage = $activePage();

          <!-- Mobile / tablet horizontal page switcher -->
          <nav
            class="studio-mobile-switcher"
            aria-label="Switch Ask page"
            data-test="mobile-switcher"
          >
            <button
              type="button"
              class="switcher-chip"
              [class.active]="isDashboard"
              data-test="mobile-scope-all"
              (click)="chooseScope(allScope)"
            >
              @if ($totalLiveCount() > 0) {
                <span class="live-dot" aria-hidden="true"></span>
              }
              All pages ({{ spaces.length }})
            </button>
            @for (p of spaces; track p.id) {
              <button
                type="button"
                class="switcher-chip"
                [class.active]="scope === p.id"
                [attr.data-test]="'mobile-scope-' + p.id"
                (click)="chooseScope(p.id)"
              >
                @if (liveCountFor(p.id) > 0) {
                  <span class="live-dot" aria-hidden="true"></span>
                }
                {{ p.title }}
              </button>
            }
            <button
              type="button"
              class="switcher-chip add"
              data-test="mobile-new-page"
              (click)="openNewPage()"
            >
              + New page
            </button>
          </nav>

          <div class="studio-layout">
            <!-- Desktop left Pages & Channels rail -->
            <aside class="studio-rail-col" aria-label="Studio pages">
              <ion-card class="studio-rail" data-test="studio-rail">
                <ion-item-divider color="light">
                  <ion-label><h2>Studio</h2></ion-label>
                  <ion-button
                    slot="end"
                    fill="clear"
                    size="small"
                    data-test="rail-new-page"
                    (click)="openNewPage()"
                    >+ New</ion-button
                  >
                </ion-item-divider>

                <ion-list lines="none">
                  <ion-item
                    button
                    [detail]="false"
                    class="rail-item"
                    [class.rail-active]="isDashboard"
                    data-test="scope-all"
                    (click)="chooseScope(allScope)"
                  >
                    <ion-label>
                      <p class="rail-title">All pages</p>
                      <p class="rail-sub">Aggregated dashboard</p>
                    </ion-label>
                    @if ($totalLiveCount() > 0) {
                      <ion-badge slot="end" color="danger">
                        {{ $totalLiveCount() }} live
                      </ion-badge>
                    } @else {
                      <ion-badge slot="end" color="medium">
                        {{ spaces.length }}
                      </ion-badge>
                    }
                  </ion-item>
                </ion-list>

                <div class="rail-section-label">Your Ask pages</div>

                <ion-list lines="none">
                  @for (p of spaces; track p.id) {
                    @let pMeta = pageMetaOf(p.id);
                    @let pLive = liveCountFor(p.id);
                    @let pUpcoming = upcomingCountFor(p.id);
                    <ion-item
                      button
                      [detail]="false"
                      class="rail-item"
                      [class.rail-active]="scope === p.id"
                      [attr.data-test]="'scope-page-' + p.id"
                      (click)="chooseScope(p.id)"
                    >
                      <ion-label>
                        <p class="rail-title">{{ p.title }}</p>
                        <p class="rail-sub">
                          @if (pMeta.askPage; as ap) {
                            /ask/{{ ap.handle }}
                          } @else if (pMeta.channels.length) {
                            {{ meta(pMeta.channels[0].platform).shortLabel }} ·
                            {{ pMeta.channels[0].handle }}
                          } @else {
                            Set Ask handle
                          }
                        </p>
                      </ion-label>
                      @if (pLive > 0) {
                        <ion-badge slot="end" color="danger">Live</ion-badge>
                      } @else if (pUpcoming > 0) {
                        <ion-badge slot="end" color="medium">{{
                          pUpcoming
                        }}</ion-badge>
                      }
                    </ion-item>
                  }
                </ion-list>

                <div class="rail-footer">
                  <ion-button
                    fill="outline"
                    size="small"
                    expand="block"
                    data-test="new-page-btn"
                    (click)="openNewPage()"
                    >+ Create Ask page</ion-button
                  >
                  <a
                    class="rail-link"
                    routerLink="/purchases"
                    [queryParams]="$purchasesQueryParams()"
                    >Manage show purchases →</a
                  >
                </div>
              </ion-card>
            </aside>

            <!-- Main Studio workspace -->
            <main class="studio-main">
              @if ($creatingPage()) {
                <qnastage-studio-create-page-card
                  (created)="onPageCreated($event)"
                  (cancelled)="closeNewPage()"
                />
              }

              @if (isDashboard) {
                <!-- AGGREGATED DASHBOARD MODE -->
                <ion-card data-test="dashboard-overview">
                  <ion-item-divider color="light">
                    <ion-label><h2>Overview</h2></ion-label>
                    <ion-button
                      slot="end"
                      fill="clear"
                      size="small"
                      routerLink="/purchases"
                      [queryParams]="$purchasesQueryParams()"
                      >Purchases</ion-button
                    >
                  </ion-item-divider>
                  <div class="hero-band">
                    <div class="hero-top">
                      <div>
                        <p class="hero-kicker">Aggregated Dashboard</p>
                        <h1 class="hero-title">All Ask pages & channels</h1>
                        <p class="hero-sub">
                          Track live shows, upcoming sessions, and every Ask
                          page across your channels in one view.
                        </p>
                      </div>
                      <div class="hero-actions">
                        <ion-button
                          size="small"
                          (click)="planShow()"
                          >Plan a show</ion-button
                        >
                        <ion-button
                          fill="outline"
                          size="small"
                          data-test="dashboard-new-page"
                          (click)="openNewPage()"
                          >+ New page</ion-button
                        >
                      </div>
                    </div>
                  </div>
                  <div class="kpi-strip" data-test="dashboard-kpis">
                    <div class="kpi-cell">
                      <span class="kpi-value" data-test="kpi-pages">{{
                        spaces.length
                      }}</span>
                      <span class="kpi-label">Ask pages</span>
                    </div>
                    <div class="kpi-cell">
                      <span class="kpi-value" data-test="kpi-upcoming">{{
                        $totalUpcomingCount()
                      }}</span>
                      <span class="kpi-label">Upcoming shows</span>
                    </div>
                    <div class="kpi-cell">
                      <span
                        class="kpi-value"
                        [class.kpi-live]="$totalLiveCount() > 0"
                        data-test="kpi-live"
                        >{{ $totalLiveCount() }}</span
                      >
                      <span class="kpi-label">Live now</span>
                    </div>
                    <div class="kpi-cell">
                      <span class="kpi-value" data-test="kpi-channels">{{
                        $totalChannelsCount()
                      }}</span>
                      <span class="kpi-label">Channels linked</span>
                    </div>
                  </div>
                </ion-card>

                <ion-card data-test="pages-overview-card">
                  <ion-item-divider color="light">
                    <ion-label><h2>Your Ask pages & channels</h2></ion-label>
                    <ion-button
                      slot="end"
                      fill="clear"
                      size="small"
                      (click)="openNewPage()"
                      >+ New page</ion-button
                    >
                  </ion-item-divider>
                  <ion-list>
                    @for (p of spaces; track p.id) {
                      @let pMeta = pageMetaOf(p.id);
                      @let pLive = liveCountFor(p.id);
                      @let pUpcoming = upcomingCountFor(p.id);
                      <ion-item
                        class="page-row"
                        [attr.data-test]="'overview-page-' + p.id"
                      >
                        <ion-label class="ion-text-wrap">
                          <div class="page-row-body">
                            <div class="page-row-info">
                              <div class="page-row-top">
                                <h3 class="page-row-title">
                                  <button
                                    type="button"
                                    class="page-row-title-btn"
                                    [attr.data-test]="'open-workspace-' + p.id"
                                    (click)="chooseScope(p.id)"
                                  >
                                    {{ p.title }}
                                  </button>
                                </h3>
                                @if (pLive > 0) {
                                  <ion-badge color="danger"
                                    >{{ pLive }} live</ion-badge
                                  >
                                }
                                @if (pUpcoming > 0) {
                                  <ion-badge color="medium"
                                    >{{ pUpcoming }} upcoming</ion-badge
                                  >
                                }
                              </div>

                              @if (pMeta.askPage || pMeta.channels.length) {
                                <p class="page-links-line">
                                  @if (pMeta.askPage; as ap) {
                                    <a
                                      class="inline-link primary-link"
                                      [routerLink]="['/ask', ap.handle]"
                                      >askstage.tv/ask/{{ ap.handle }}</a
                                    >
                                  }
                                  @for (
                                    ch of pMeta.channels;
                                    track ch.platform + ':' + ch.handle;
                                    let first = $first
                                  ) {
                                    @if (pMeta.askPage || !first) {<span class="link-sep">, </span>}
                                    @if (channelUrl(ch); as href) {
                                      <a
                                        class="inline-link"
                                        [href]="href"
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        >{{ channelLabel(ch) }}</a
                                      >
                                    } @else {
                                      <span class="inline-text">{{
                                        channelLabel(ch)
                                      }}</span>
                                    }
                                  }
                                </p>
                              } @else if (pMeta.loading) {
                                <ion-skeleton-text
                                  animated
                                  style="width: 35%; margin-top: 6px"
                                />
                              } @else {
                                <p class="page-row-stats">
                                  No Ask handle or channels yet
                                </p>
                              }
                            </div>

                            <div class="page-row-actions">
                              @if (pMeta.askPage; as ap) {
                                <qnastage-copy-link
                                  [compact]="true"
                                  action="Copy Ask URL"
                                  [url]="'https://askstage.tv/ask/' + ap.handle"
                                />
                              }
                              <ion-button
                                size="small"
                                fill="outline"
                                (click)="planShow(p.id)"
                                >+ Show</ion-button
                              >
                            </div>
                          </div>
                        </ion-label>
                      </ion-item>
                    }
                  </ion-list>
                </ion-card>
              } @else if (activePage) {
                <!-- FOCUSED SINGLE-PAGE WORKSPACE MODE -->
                @let sid = activePage.id;
                @let pMeta = pageMetaOf(sid);
                @let askPage = pMeta.askPage;

                <ion-card data-test="ask-page-card">
                  <ion-item-divider color="light" class="page-card-head">
                    <ion-label>
                      <h2>{{ activePage.title }}</h2>
                    </ion-label>
                    <ion-buttons slot="end">
                      @if (askPage && !$askEditing()) {
                        <ion-button
                          fill="clear"
                          size="small"
                          data-test="ask-handle-edit"
                          (click)="editAskHandle()"
                          >Handle</ion-button
                        >
                      }
                      @if (!$editingChannels()) {
                        <ion-button
                          fill="clear"
                          size="small"
                          data-test="edit-channels-btn"
                          [disabled]="
                            pMeta.loading ||
                            !!pMeta.error ||
                            pMeta.askPage === undefined
                          "
                          (click)="openChannelEditor()"
                          >{{
                            pMeta.channels.length ? 'Channels' : '+ Channel'
                          }}</ion-button
                        >
                      }
                    </ion-buttons>
                  </ion-item-divider>

                  @if (pMeta.loading && askPage === undefined && !$askEditing()) {
                    <ion-list lines="none">
                      <ion-item
                        ><ion-skeleton-text animated style="width: 55%"
                      /></ion-item>
                    </ion-list>
                  } @else if (pMeta.error; as loadErr) {
                    <ion-list lines="none">
                      <ion-item lines="none" data-test="ask-load-error">
                        <ion-label class="ion-text-wrap problem">{{
                          loadErr
                        }}</ion-label>
                        <ion-button
                          slot="end"
                          fill="outline"
                          data-test="ask-load-retry"
                          (click)="loadPageMeta(sid, true)"
                          >Retry</ion-button
                        >
                      </ion-item>
                    </ion-list>
                  } @else if (askPage && !$askEditing()) {
                    <div class="page-identity-band">
                      <div class="identity-url-row">
                        <div>
                          <p class="hero-kicker">Your Ask page & channels</p>
                          <p
                            class="page-links-line identity-links"
                            data-test="page-channels-list"
                          >
                            <a
                              class="inline-link primary-link"
                              data-test="ask-page-url"
                              [routerLink]="['/ask', askPage.handle]"
                              >askstage.tv/ask/{{ askPage.handle }}</a
                            >@for (
                              ch of pMeta.channels;
                              track ch.platform + ':' + ch.handle
                            ) {<span class="link-sep">, </span>@if (channelUrl(ch); as href) {<a
                                class="inline-link"
                                [href]="href"
                                target="_blank"
                                rel="noopener noreferrer"
                                >{{ channelLabel(ch) }}</a
                              >} @else {<span class="inline-text">{{
                                channelLabel(ch)
                              }}</span>}}
                          </p>
                          @if (!pMeta.channels.length) {
                            <p class="identity-sub">
                              No channels connected yet — click Channels to add
                              YouTube, Twitch, Kick, TikTok, X, or Podcast.
                            </p>
                          }
                          <p class="identity-sub" data-test="cta-shortcuts">
                            Dynamic CTAs:
                            <a
                              class="inline-link"
                              [routerLink]="['/ask', askPage.handle, 'live']"
                              >/ask/{{ askPage.handle }}/live</a
                            ><span class="link-sep">, </span><a
                              class="inline-link"
                              [routerLink]="['/ask', askPage.handle, 'next']"
                              >/ask/{{ askPage.handle }}/next</a
                            >
                          </p>
                        </div>
                        <div class="hero-actions">
                          <qnastage-copy-link
                            [compact]="true"
                            action="Copy Ask URL"
                            [url]="'https://askstage.tv/ask/' + askPage.handle"
                          />
                          <ion-button
                            fill="outline"
                            size="small"
                            data-test="ask-page-open"
                            [routerLink]="['/ask', askPage.handle]"
                            >Open Ask page</ion-button
                          >
                        </div>
                      </div>
                    </div>
                  } @else {
                    @if (pMeta.channels.length) {
                      <div class="page-identity-band">
                        <p
                          class="page-links-line"
                          data-test="page-channels-list"
                          style="margin-top: 0"
                        >
                          @for (
                            ch of pMeta.channels;
                            track ch.platform + ':' + ch.handle;
                            let first = $first
                          ) {@if (!first) {<span class="link-sep">, </span>}@if (channelUrl(ch); as href) {<a
                              class="inline-link"
                              [href]="href"
                              target="_blank"
                              rel="noopener noreferrer"
                              >{{ channelLabel(ch) }}</a
                            >} @else {<span class="inline-text">{{
                              channelLabel(ch)
                            }}</span>}}
                        </p>
                      </div>
                    }
                    <form (submit)="$event.preventDefault(); saveAskHandle()">
                      <ion-list lines="none">
                        <ion-item>
                          <ion-input
                            data-test="ask-handle-input"
                            label="Ask page handle"
                            labelPlacement="stacked"
                            [placeholder]="$askPlaceholder()"
                            autocomplete="off"
                            autocapitalize="off"
                            [value]="$askDraft()"
                            (ionInput)="
                              onAskDraftInput($event.detail.value ?? '')
                            "
                          />
                        </ion-item>
                        @if ($askPreview().handle) {
                          <ion-item lines="none">
                            <ion-note
                              class="ion-text-wrap hint"
                              data-test="ask-handle-preview"
                            >
                              Your public link: askstage.tv/ask/{{
                                $askPreview().handle
                              }}
                            </ion-note>
                          </ion-item>
                        }
                        @if (askPage) {
                          <ion-item lines="none">
                            <ion-note
                              class="ion-text-wrap hint"
                              data-test="ask-handle-rename-note"
                              >Changing your handle permanently retires
                              askstage.tv/ask/{{ askPage.handle }}.</ion-note
                            >
                          </ion-item>
                        }
                        @if ($askError(); as askErr) {
                          <ion-item lines="none" data-test="ask-handle-error">
                            <ion-note color="danger" class="ion-text-wrap">{{
                              askErr
                            }}</ion-note>
                          </ion-item>
                        }
                      </ion-list>
                      <div class="actions">
                        <ion-button
                          type="submit"
                          data-test="ask-handle-save"
                          [disabled]="$askBusy() || !!$askPreview().problem"
                          >{{
                            $askBusy() ? 'Saving…' : 'Save handle'
                          }}</ion-button
                        >
                        @if (askPage) {
                          <ion-button
                            fill="outline"
                            data-test="ask-handle-cancel"
                            [disabled]="$askBusy()"
                            (click)="cancelAskEdit()"
                            >Cancel</ion-button
                          >
                        }
                      </div>
                    </form>
                  }

                  @if ($editingChannels()) {
                    <qnastage-studio-channel-editor
                      [spaceID]="sid"
                      [initial]="pMeta.channels"
                      (saved)="onChannelsSaved(sid, $event)"
                      (closed)="$editingChannels.set(false)"
                    />
                  }
                </ion-card>
              }

              <!-- SHOWS CARD (scoped to active page, or aggregated across all pages) -->
              @let tab = $tab();
              @let st = $activeShowsState();
              <ion-card data-test="shows-card">
                <ion-item-divider color="light" class="shows-head">
                  <ion-label>
                    <h2>{{ isDashboard ? 'All shows' : 'Shows' }}</h2>
                  </ion-label>

                  <ion-segment
                    slot="end"
                    data-test="tabs"
                    aria-label="Shows by state"
                    [value]="tab"
                    (ionChange)="chooseTab($any($event).detail.value)"
                  >
                    <ion-segment-button
                      value="planning"
                      data-test="tab-planning"
                    >
                      <ion-label
                        >Planning
                        @if (st.kind === 'ready') {
                          <ion-badge
                            class="tab-count badge-swap"
                            data-test="count-planning"
                            color="medium"
                            >{{ $planningShows().length }}</ion-badge
                          >
                        }
                      </ion-label>
                    </ion-segment-button>
                    <ion-segment-button value="live" data-test="tab-live">
                      <ion-label
                        >Live
                        @if (st.kind === 'ready') {
                          <ion-badge
                            class="tab-count badge-swap"
                            data-test="count-live"
                            [color]="
                              $liveShows().length ? 'danger' : 'medium'
                            "
                            >{{ $liveShows().length }}</ion-badge
                          >
                        }
                      </ion-label>
                    </ion-segment-button>
                    <ion-segment-button
                      value="completed"
                      data-test="tab-completed"
                    >
                      <ion-label>Completed</ion-label>
                    </ion-segment-button>
                  </ion-segment>
                </ion-item-divider>

                <ion-list>
                  @if (tab === 'completed') {
                    @let ended = $activeEndedState();
                    @switch (ended.kind) {
                      @case ('loading') {
                        <ion-item lines="none"
                          ><ion-skeleton-text animated style="width: 70%"
                        /></ion-item>
                      }
                      @case ('failed') {
                        <ion-item lines="none" data-test="ended-error">
                          <ion-label class="ion-text-wrap problem">{{
                            ended.text
                          }}</ion-label>
                          <ion-button
                            slot="end"
                            fill="outline"
                            (click)="loadEnded()"
                            >Retry</ion-button
                          >
                        </ion-item>
                      }
                      @case ('ready') {
                        @for (show of ended.shows; track show.id) {
                          <ion-item data-test="ended" animate.enter="enter">
                            <ion-label class="ion-text-wrap">
                              <h3 class="row-title">
                                <a
                                  class="row-link"
                                  [routerLink]="
                                    publicShowLink(show) ?? studioShowLink(show)
                                  "
                                  >{{ show.title }}</a
                                >
                              </h3>
                              <p class="page-links-line">
                                @if (isDashboard) {
                                  <span class="show-page-tag">{{
                                    spaceTitle(show.spaceID)
                                  }}</span>
                                }
                                @if (publicShowLink(show); as pubLink) {<a
                                    class="inline-link"
                                    [routerLink]="pubLink"
                                    >{{ publicShowDisplayText(show) }}</a
                                  >}@else {<span class="inline-text">{{
                                    show.code
                                  }}</span>}@if (show.channel; as ch) {<span
                                    class="link-sep"
                                    >, </span
                                  >@if (showChannelUrl(ch); as href) {<a
                                      class="inline-link"
                                      [href]="href"
                                      target="_blank"
                                      rel="noopener noreferrer"
                                      >{{ channelLabel(ch) }}</a
                                    >} @else {<span class="inline-text">{{
                                      channelLabel(ch)
                                    }}</span>}}
                              </p>
                              @if (endedText(show); as when) {
                                <p data-test="ended-at">{{ when }}</p>
                              }
                            </ion-label>
                          </ion-item>
                        } @empty {
                          <ion-item
                            lines="none"
                            data-test="empty"
                            animate.enter="enter"
                          >
                            <ion-label class="ion-text-wrap">{{
                              emptyText.completed
                            }}</ion-label>
                          </ion-item>
                        }
                      }
                    }
                  } @else {
                    @switch (st.kind) {
                      @case ('loading') {
                        <ion-item lines="none"
                          ><ion-skeleton-text animated style="width: 70%"
                        /></ion-item>
                      }
                      @case ('failed') {
                        <ion-item lines="none" data-test="list-error">
                          <ion-label class="ion-text-wrap problem">{{
                            st.text
                          }}</ion-label>
                          <ion-button
                            slot="end"
                            fill="outline"
                            (click)="reload()"
                            >Retry</ion-button
                          >
                        </ion-item>
                      }
                      @case ('ready') {
                        @for (show of $tabShows(); track show.id) {
                          @if (show.state === 'scheduled') {
                            <ion-item
                              data-test="plan"
                              animate.enter="enter"
                            >
                              <ion-label class="ion-text-wrap">
                                <h3 class="row-title">
                                  <a
                                    class="row-link"
                                    [routerLink]="studioShowLink(show)"
                                    >{{ show.title }}</a
                                  >
                                </h3>
                                <p class="page-links-line">
                                  @if (isDashboard) {
                                    <span class="show-page-tag">{{
                                      spaceTitle(show.spaceID)
                                    }}</span>
                                  }
                                  @if (publicShowLink(show); as pubLink) {<a
                                      class="inline-link"
                                      [routerLink]="pubLink"
                                      >{{ publicShowDisplayText(show) }}</a
                                    >}@else {<span class="inline-text">{{
                                      show.code
                                    }}</span>}@if (show.channel; as ch) {<span
                                      class="link-sep"
                                      >, </span
                                    >@if (showChannelUrl(ch); as href) {<a
                                        class="inline-link"
                                        [href]="href"
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        >{{ channelLabel(ch) }}</a
                                      >} @else {<span class="inline-text">{{
                                        channelLabel(ch)
                                      }}</span>}}
                                </p>
                                @if (startOf(show); as when) {
                                  <p data-test="row-start">{{ when }}</p>
                                }
                                <div class="row-actions">
                                  <ion-button
                                    fill="clear"
                                    size="small"
                                    data-test="row-change-date"
                                    [disabled]="$cancelling() === show.id"
                                    (click)="openDate(show)"
                                    >Change date</ion-button
                                  >
                                  <ion-button
                                    fill="clear"
                                    color="danger"
                                    size="small"
                                    data-test="row-cancel"
                                    [disabled]="$cancelling() === show.id"
                                    (click)="cancelShow(show)"
                                    >Cancel show</ion-button
                                  >
                                </div>
                              </ion-label>
                              @for (s of [show.state]; track s) {
                                <ion-badge
                                  slot="end"
                                  class="badge-swap"
                                  data-test="row-state"
                                  [color]="stateText[s].color"
                                  >{{ stateText[s].label }}</ion-badge
                                >
                              }
                            </ion-item>
                          } @else {
                            <ion-item data-test="plan" animate.enter="enter">
                              <ion-label class="ion-text-wrap">
                                <h3 class="row-title">
                                  <a
                                    class="row-link"
                                    [routerLink]="studioShowLink(show)"
                                    >{{ show.title }}</a
                                  >
                                </h3>
                                <p class="page-links-line">
                                  @if (isDashboard) {
                                    <span class="show-page-tag">{{
                                      spaceTitle(show.spaceID)
                                    }}</span>
                                  }
                                  @if (publicShowLink(show); as pubLink) {<a
                                      class="inline-link"
                                      [routerLink]="pubLink"
                                      >{{ publicShowDisplayText(show) }}</a
                                    >}@else {<span class="inline-text">{{
                                      show.code
                                    }}</span>}@if (show.channel; as ch) {<span
                                      class="link-sep"
                                      >, </span
                                    >@if (showChannelUrl(ch); as href) {<a
                                        class="inline-link"
                                        [href]="href"
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        >{{ channelLabel(ch) }}</a
                                      >} @else {<span class="inline-text">{{
                                        channelLabel(ch)
                                      }}</span>}}
                                </p>
                              </ion-label>
                              @for (s of [show.state]; track s) {
                                <ion-badge
                                  slot="end"
                                  class="badge-swap"
                                  data-test="row-state"
                                  [color]="stateText[s].color"
                                  >{{ stateText[s].label }}</ion-badge
                                >
                              }
                            </ion-item>
                          }
                          @if ($dating() === show.id) {
                            <qnastage-change-date-form
                              [show]="show"
                              (saved)="dateMoved($event)"
                              (closed)="$dating.set(undefined)"
                            />
                          }
                          @if ($rowError()?.id === show.id) {
                            <ion-item
                              lines="none"
                              data-test="row-error"
                              animate.enter="enter"
                              animate.leave="leave"
                            >
                              <ion-label class="ion-text-wrap problem">{{
                                $rowError()?.text
                              }}</ion-label>
                            </ion-item>
                          }
                        } @empty {
                          <ion-item
                            lines="none"
                            data-test="empty"
                            animate.enter="enter"
                          >
                            <ion-label class="ion-text-wrap">{{
                              emptyText[tab]
                            }}</ion-label>
                          </ion-item>
                        }
                      }
                    }
                  }

                  @if ($nearLimit(); as n) {
                    <ion-item lines="none" animate.enter="enter">
                      <ion-note
                        class="ion-text-wrap hint"
                        data-test="limit-note"
                        >You have {{ n }} upcoming and live shows. You can have
                        up to {{ limit }} at a time; one frees up when a show
                        ends or is cancelled.</ion-note
                      >
                    </ion-item>
                  }
                </ion-list>

                <div class="actions">
                  <ion-button
                    data-test="plan-a-show"
                    (click)="planShow($spaceID())"
                    >Plan a show</ion-button
                  >
                  <ion-button
                    fill="outline"
                    data-test="toggle-open-by-code"
                    (click)="toggleOpenByCode()"
                    >Open a show by code</ion-button
                  >
                  @if (activePage) {
                    <ion-button
                      fill="clear"
                      routerLink="/purchases"
                      [queryParams]="{ space: activePage.id }"
                      >Manage show purchases</ion-button
                    >
                  }
                </div>
                @if ($showCodeOpen()) {
                  <form
                    class="code-inline enter"
                    data-test="open-by-code-form"
                    (submit)="$event.preventDefault(); openByCode()"
                  >
                    <ion-input
                      data-test="show-code"
                      label="Show code"
                      labelPlacement="stacked"
                      placeholder="k7f2xm"
                      autocapitalize="off"
                      [value]="$codeInput()"
                      (ionInput)="onCodeInput($event.detail.value ?? '')"
                    />
                    <div class="code-inline-actions">
                      <ion-button
                        type="submit"
                        size="small"
                        data-test="open-show"
                        [disabled]="!$parsedCode()"
                        >Open in Studio</ion-button
                      >
                      <ion-button
                        type="button"
                        fill="clear"
                        size="small"
                        (click)="toggleOpenByCode()"
                        >Cancel</ion-button
                      >
                    </div>
                    <ion-note class="hint">
                      @if ($codeTouched() && !$parsedCode()) {
                        <span class="problem"
                          >A show code is 6 letters and digits, like
                          k7f2xm.</span
                        >
                      } @else {
                        For a show you host or moderate
                      }
                    </ion-note>
                  </form>
                }
              </ion-card>

              <qnastage-studio-discounts />
            </main>
          </div>
        }
      </div>
    </ion-content>
  `,
})
export class MyShowsPageComponent {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly router = inject(Router);
  private readonly planner = inject(QNASTAGE_PLANNER);
  private readonly device = inject(QNASTAGE_DEVICE_STORE);
  private readonly dialogs = inject(QNASTAGE_PLANNING_DIALOGS);
  private readonly discountLinks = inject(QnastageDiscountLinks);

  protected readonly allScope = STUDIO_ALL_SCOPE;
  protected readonly meta = platformMeta;
  protected readonly channelUrl = channelExternalUrl;

  protected channelLabel(ch: {
    readonly platform: string;
    readonly handle: string;
  }): string {
    const label = platformMeta(ch.platform).label.split(' (')[0];
    if (ch.handle.startsWith('@')) return `${label}${ch.handle}`;
    if (ch.platform === 'twitch' || ch.platform === 'kick') {
      return `${label}/${ch.handle}`;
    }
    return `${label}: ${ch.handle}`;
  }

  protected showChannelUrl(ch: {
    readonly platform: string;
    readonly handle: string;
  }): string | undefined {
    return channelExternalUrl({
      platform: platformMeta(ch.platform).id,
      handle: ch.handle,
    });
  }

  /** Route param from /studio/p/{handle}. */
  readonly handle = input<string | undefined>(undefined);
  /** `?voucher=` / `?code=`: a shared discount link, kept on this device. */
  readonly voucher = input<string | undefined>(undefined);
  readonly code = input<string | undefined>(undefined);

  protected readonly $heldDiscount = signal<string | undefined>(undefined);
  protected readonly limit = NOT_STARTED_LIMIT;
  protected readonly $spaces = toSignal(this.planner.spaces, {
    initialValue: undefined,
  });
  protected readonly $account = toSignal(this.planner.account, {
    initialValue: 'loading' as const,
  });
  protected readonly $memberSpaces = toSignal(this.planner.memberSpaces, {
    initialValue: undefined,
  });

  protected retryAccount(): void {
    this.planner.retry();
  }

  /** Local scope override synced from route param /studio/p/{handle}. */
  private readonly $chosenScope = signal<string | undefined>(undefined);

  private readonly $handleToSpaceID = computed<Readonly<Record<string, string>>>(() => {
    const out: Record<string, string> = {};
    const meta = this.$pageMetaMap();
    for (const [sid, m] of Object.entries(meta)) {
      const h = m.askPage?.handle?.toLowerCase();
      if (h) out[h] = sid;
    }
    return out;
  });

  /**
   * Active Studio scope:
   * - Route `/studio/p/{handle}` matching a claimed Ask page -> that page's Space ID
   * - Explicit local selection -> that scope
   * - Single page -> that page
   * - Multiple pages -> `'all'` (Aggregated Dashboard on `/studio`)
   */
  protected readonly $scope = computed<string | undefined>(() => {
    const spaces = this.$spaces();
    if (!spaces?.length) return undefined;
    const chosen = this.$chosenScope();
    if (chosen === STUDIO_ALL_SCOPE) return STUDIO_ALL_SCOPE;
    if (chosen && spaces.some((s) => s.id === chosen)) return chosen;
    const routeHandle = this.handle()?.toLowerCase();
    if (routeHandle) {
      const byHandle = this.$handleToSpaceID()[routeHandle];
      if (byHandle && spaces.some((s) => s.id === byHandle)) return byHandle;
      // Wait for page metadata to resolve before falling back, so /studio/p/{handle}
      // does not flash or fetch shows for unrelated spaces.
      const meta = this.$pageMetaMap();
      const anyMetaPending = spaces.some(
        (s) => !meta[s.id] || meta[s.id].loading,
      );
      if (anyMetaPending) return undefined;
    }
    if (spaces.length === 1) return spaces[0].id;
    return STUDIO_ALL_SCOPE;
  });

  protected readonly $activePage = computed<PlanningSpace | undefined>(() => {
    const scope = this.$scope();
    if (!scope || scope === STUDIO_ALL_SCOPE) return undefined;
    return this.$spaces()?.find((s) => s.id === scope);
  });

  protected readonly $spaceID = computed(() => this.$activePage()?.id);

  protected pageHandleOf(spaceID: string): string | undefined {
    return this.pageMetaOf(spaceID).askPage?.handle;
  }

  protected studioShowLink(show: PlannedShow): readonly string[] {
    const h = this.pageHandleOf(show.spaceID) || show.askHandle;
    return h ? [studioShowPath(h, show.code)] : ['/studio'];
  }

  protected publicShowLink(show: PlannedShow): readonly string[] | undefined {
    const h = this.pageHandleOf(show.spaceID) || show.askHandle;
    return h && show.slug ? [publicShowPath(h, show.slug)] : undefined;
  }

  protected publicShowDisplayText(show: PlannedShow): string {
    const h = this.pageHandleOf(show.spaceID) || show.askHandle;
    return h && show.slug ? publicShowDisplay(h, show.slug) : '';
  }

  protected readonly $purchasesQueryParams = computed(() => {
    const sid = this.$spaceID() ?? this.$spaces()?.[0]?.id;
    return sid ? { space: sid } : {};
  });

  protected readonly $creatingPage = signal(false);
  protected readonly $editingChannels = signal(false);
  protected readonly $showCodeOpen = signal(false);
  protected readonly $codeInput = signal('');
  protected readonly $codeTouched = signal(false);
  protected readonly $parsedCode = computed(() =>
    showCodeFrom(this.$codeInput()),
  );

  /** Per-space Ask page handle + channels state. */
  private readonly $pageMetaMap = signal<Readonly<Record<string, PageMetaState>>>(
    {},
  );
  /** Per-space active shows state. */
  private readonly $showsBySpace = signal<Readonly<Record<string, ListState>>>(
    {},
  );
  /** Per-space completed shows state. */
  private readonly $endedBySpace = signal<Readonly<Record<string, ListState>>>(
    {},
  );

  private readonly showsGeneration = new Map<string, number>();
  private readonly endedGeneration = new Map<string, number>();
  private readonly metaGeneration = new Map<string, number>();

  protected pageMetaOf(spaceID: string): PageMetaState {
    return this.$pageMetaMap()[spaceID] ?? EMPTY_PAGE_META;
  }

  protected spaceTitle(spaceID: string): string {
    return this.$spaces()?.find((s) => s.id === spaceID)?.title ?? spaceID;
  }

  protected liveCountFor(spaceID: string): number {
    const st = this.$showsBySpace()[spaceID];
    return st?.kind === 'ready'
      ? st.shows.filter((s) => s.state === 'live').length
      : 0;
  }

  protected upcomingCountFor(spaceID: string): number {
    const st = this.$showsBySpace()[spaceID];
    return st?.kind === 'ready'
      ? st.shows.filter(
          (s) => s.state === 'planning' || s.state === 'scheduled',
        ).length
      : 0;
  }

  protected readonly $totalLiveCount = computed(() => {
    const spaces = this.$spaces() ?? [];
    let total = 0;
    for (const s of spaces) total += this.liveCountFor(s.id);
    return total;
  });

  protected readonly $totalUpcomingCount = computed(() => {
    const spaces = this.$spaces() ?? [];
    let total = 0;
    for (const s of spaces) total += this.upcomingCountFor(s.id);
    return total;
  });

  protected readonly $totalChannelsCount = computed(() => {
    const spaces = this.$spaces() ?? [];
    const meta = this.$pageMetaMap();
    let total = 0;
    for (const s of spaces) total += meta[s.id]?.channels.length ?? 0;
    return total;
  });

  /** Shows state for the currently selected scope (one page or aggregated all). */
  protected readonly $activeShowsState = computed<ListState>(() => {
    const scope = this.$scope();
    if (!scope) return { kind: 'loading' };
    const map = this.$showsBySpace();
    if (scope !== STUDIO_ALL_SCOPE) {
      return map[scope] ?? { kind: 'loading' };
    }
    const spaces = this.$spaces() ?? [];
    const merged: PlannedShow[] = [];
    let anyLoading = false;
    let firstError: string | undefined;
    let anyReady = false;
    for (const s of spaces) {
      const st = map[s.id];
      if (!st || st.kind === 'loading') {
        anyLoading = true;
      } else if (st.kind === 'failed') {
        firstError ??= st.text;
      } else {
        anyReady = true;
        merged.push(...st.shows);
      }
    }
    if (anyReady) {
      merged.sort(compareActiveShows);
      return { kind: 'ready', shows: merged };
    }
    if (anyLoading) return { kind: 'loading' };
    if (firstError) return { kind: 'failed', text: firstError };
    return { kind: 'ready', shows: [] };
  });

  /** Completed shows state for the currently selected scope. */
  protected readonly $activeEndedState = computed<ListState>(() => {
    const scope = this.$scope();
    if (!scope) return { kind: 'loading' };
    const map = this.$endedBySpace();
    if (scope !== STUDIO_ALL_SCOPE) {
      return map[scope] ?? { kind: 'loading' };
    }
    const spaces = this.$spaces() ?? [];
    const merged: PlannedShow[] = [];
    let anyLoading = false;
    let firstError: string | undefined;
    let anyReady = false;
    for (const s of spaces) {
      const st = map[s.id];
      if (!st || st.kind === 'loading') {
        anyLoading = true;
      } else if (st.kind === 'failed') {
        firstError ??= st.text;
      } else {
        anyReady = true;
        merged.push(...st.shows);
      }
    }
    if (anyReady) {
      merged.sort((a, b) => (b.endedAt ?? '').localeCompare(a.endedAt ?? ''));
      return { kind: 'ready', shows: merged };
    }
    if (anyLoading) return { kind: 'loading' };
    if (firstError) return { kind: 'failed', text: firstError };
    return { kind: 'ready', shows: [] };
  });

  protected readonly $planningShows = computed(() => {
    const st = this.$activeShowsState();
    return st.kind === 'ready'
      ? st.shows.filter((s) => s.state !== 'live')
      : [];
  });

  protected readonly $liveShows = computed(() => {
    const st = this.$activeShowsState();
    return st.kind === 'ready'
      ? st.shows.filter((s) => s.state === 'live')
      : [];
  });

  private readonly $chosenTab = signal<ShowsTab | undefined>(undefined);
  protected readonly $tab = computed<ShowsTab>(
    () => this.$chosenTab() ?? (this.$liveShows().length ? 'live' : 'planning'),
  );
  protected readonly $tabShows = computed(() =>
    this.$tab() === 'live' ? this.$liveShows() : this.$planningShows(),
  );

  protected readonly emptyText: Record<ShowsTab, string> = {
    planning:
      'No upcoming shows. Plan one: it stays private until you publish it.',
    live: 'No show is live right now.',
    completed: 'No completed shows yet.',
  };

  /** Near-limit warning applies per page (only in single-page mode). */
  protected readonly $nearLimit = computed(() => {
    if (this.$scope() === STUDIO_ALL_SCOPE) return undefined;
    const st = this.$activeShowsState();
    if (st.kind !== 'ready') return undefined;
    const n = st.shows.filter((s) =>
      ['planning', 'scheduled', 'live'].includes(s.state),
    ).length;
    return n >= NEAR_LIMIT_FROM ? n : undefined;
  });

  protected readonly stateText = STATE_TEXT;
  protected readonly startOf = startText;
  protected readonly $dating = signal<string | undefined>(undefined);
  protected readonly $cancelling = signal<string | undefined>(undefined);
  protected readonly $rowError = signal<
    { readonly id: string; readonly text: string } | undefined
  >(undefined);

  protected readonly $askEditing = signal(false);
  protected readonly $askDraft = signal('');
  protected readonly $askBusy = signal(false);
  protected readonly $askError = signal<string | undefined>(undefined);
  protected readonly $askPreview = computed(() =>
    validateAskHandle(this.$askDraft()),
  );
  protected readonly $askPlaceholder = computed(() => {
    const page = this.$activePage();
    if (!page) return 'alex';
    const meta = this.pageMetaOf(page.id);
    const fromChannel = meta.channels[0]
      ? normalizeAskHandle(meta.channels[0].handle)
      : '';
    return fromChannel || normalizeAskHandle(page.title) || 'alex';
  });

  constructor() {
    let prevHandle: string | undefined = undefined;
    let sawHandle = false;
    effect(() => {
      const h = this.handle()?.toLowerCase();
      if (sawHandle && h && h !== prevHandle) {
        untracked(() => this.$chosenScope.set(undefined));
      }
      prevHandle = h;
      sawHandle = true;
    });

    effect(() => {
      const voucher = this.voucher();
      const code = this.code();
      untracked(() => {
        if (this.discountLinks.capture(voucher, code)) {
          this.$heldDiscount.set(
            this.discountLinks.effective() === 'voucher' ? '€15' : '€10',
          );
        }
      });
    });

    // Load Ask page metadata (handle + channels) for all owned pages so the
    // rail and dashboard always show handles and channel badges.
    effect(() => {
      const spaces = this.$spaces();
      if (!spaces?.length) return;
      untracked(() => {
        for (const s of spaces) {
          if (!this.$pageMetaMap()[s.id]) {
            void this.loadPageMeta(s.id, false);
          }
        }
      });
    });

    // Load active shows (and completed shows if that tab is active) for the
    // selected scope whenever scope or space list changes.
    effect(() => {
      const scope = this.$scope();
      const spaces = this.$spaces();
      if (!scope || !spaces?.length) return;
      untracked(() => {
        this.$askEditing.set(false);
        this.$askError.set(undefined);
        this.$editingChannels.set(false);
        this.$dating.set(undefined);

        const targets =
          scope === STUDIO_ALL_SCOPE ? spaces.map((s) => s.id) : [scope];
        for (const sid of targets) {
          const current = this.$showsBySpace()[sid];
          if (!current || current.kind === 'failed') {
            void this.loadSpaceShows(sid);
          }
        }
        if (this.$chosenTab() === 'completed') {
          for (const sid of targets) {
            const ended = this.$endedBySpace()[sid];
            if (!ended || ended.kind === 'failed') {
              void this.loadSpaceEnded(sid);
            }
          }
        }
      });
    });
  }

  protected openNewPage(): void {
    this.$creatingPage.set(true);
  }

  protected toggleOpenByCode(): void {
    const next = !this.$showCodeOpen();
    this.$showCodeOpen.set(next);
    if (!next) {
      this.$codeInput.set('');
      this.$codeTouched.set(false);
    }
  }

  protected onCodeInput(value: string): void {
    this.$codeInput.set(value);
    this.$codeTouched.set(value.trim().length >= 6);
  }

  protected async openByCode(): Promise<void> {
    this.$codeTouched.set(true);
    const code = this.$parsedCode();
    if (!code) return;
    try {
      const show = await this.api.showByCode(code);
      const h =
        this.pageHandleOf(show.spaceID) ||
        show.askHandle ||
        (await this.api.getAskPage?.(show.spaceID))?.handle;
      if (h) {
        await this.router.navigateByUrl(studioShowPath(h, code));
        return;
      }
      this.chooseScope(show.spaceID);
    } catch {
      const fallbackHandle =
        this.handle()?.toLowerCase() ||
        (this.$spaceID() ? this.pageHandleOf(this.$spaceID()!) : undefined);
      if (fallbackHandle) {
        await this.router.navigateByUrl(studioShowPath(fallbackHandle, code));
      }
    }
  }

  protected planShow(spaceID?: string): void {
    const targetSpace = spaceID ?? this.$spaceID() ?? this.$spaces()?.[0]?.id;
    if (!targetSpace) {
      this.openNewPage();
      return;
    }
    const handle = this.pageHandleOf(targetSpace);
    if (handle) {
      this.router
        .navigateByUrl(studioNewShowPath(handle))
        .catch(console.error);
      return;
    }
    // Require claiming an Ask handle first (autosuggested from page title).
    const title = this.spaceTitle(targetSpace);
    this.$chosenScope.set(targetSpace);
    if (this.handle()) {
      this.router
        .navigate(['/studio'], {
          queryParamsHandling: 'merge',
          replaceUrl: true,
        })
        .catch(console.error);
    }
    this.$askDraft.set(suggestAskHandle(title));
    this.$askEditing.set(true);
    this.$askError.set('Claim an Ask URL first to plan a show.');
  }

  protected closeNewPage(): void {
    this.$creatingPage.set(false);
  }

  protected onPageCreated(created: CreatedAskPage): void {
    this.$creatingPage.set(false);
    this.$pageMetaMap.update((m) => ({
      ...m,
      [created.space.id]: {
        loading: false,
        askPage: created.askPage,
        channels: created.channels,
      },
    }));
    this.chooseScope(created.space.id);
  }

  protected openChannelEditor(): void {
    this.$editingChannels.set(true);
  }

  protected onChannelsSaved(
    spaceID: string,
    channels: readonly PageChannel[],
  ): void {
    this.$editingChannels.set(false);
    this.$pageMetaMap.update((m) => ({
      ...m,
      [spaceID]: {
        ...(m[spaceID] ?? EMPTY_PAGE_META),
        loading: false,
        channels,
      },
    }));
  }

  protected chooseScope(scope: string): void {
    this.$chosenScope.set(scope);
    this.device.set(LAST_PLANNING_SPACE_KEY, scope);
    if (scope === STUDIO_ALL_SCOPE) {
      this.router
        .navigate(['/studio'], {
          queryParamsHandling: 'merge',
          replaceUrl: true,
        })
        .catch(console.error);
      return;
    }
    const handle = this.pageHandleOf(scope);
    if (handle) {
      this.router
        .navigate([studioPagePath(handle)], {
          queryParamsHandling: 'merge',
          replaceUrl: true,
        })
        .catch(console.error);
      return;
    }
    // Unclaimed legacy page: focus inline without exposing spaceID in URL, and autosuggest a handle.
    if (this.handle()) {
      this.router
        .navigate(['/studio'], {
          queryParamsHandling: 'merge',
          replaceUrl: true,
        })
        .catch(console.error);
    }
    const title = this.spaceTitle(scope);
    if (!this.$askDraft().trim()) {
      this.$askDraft.set(suggestAskHandle(title));
    }
  }

  protected chooseTab(tab: unknown): void {
    if (tab !== 'planning' && tab !== 'live' && tab !== 'completed') return;
    this.$chosenTab.set(tab);
    this.$dating.set(undefined);
    if (tab === 'completed') {
      const targets = this.scopeSpaceIDs();
      for (const sid of targets) {
        const cur = this.$endedBySpace()[sid];
        if (!cur || cur.kind === 'failed') {
          void this.loadSpaceEnded(sid);
        }
      }
    }
  }

  protected reload(): void {
    for (const sid of this.scopeSpaceIDs()) {
      void this.loadSpaceShows(sid);
    }
  }

  protected loadEnded(): void {
    for (const sid of this.scopeSpaceIDs()) {
      void this.loadSpaceEnded(sid);
    }
  }

  /** "Ended Fri, 21 Nov, 19:00" in the organiser's own time. */
  protected endedText(show: PlannedShow): string | undefined {
    if (!show.endedAt) return undefined;
    const at = new Date(show.endedAt);
    if (Number.isNaN(at.getTime())) return undefined;
    return `Ended ${at.toLocaleString(undefined, {
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    })}`;
  }

  protected openDate(show: PlannedShow): void {
    this.$rowError.set(undefined);
    this.$dating.set(show.id);
  }

  protected dateMoved(moved: PlannedShow): void {
    this.$dating.set(undefined);
    this.replaceShow(moved);
  }

  protected async cancelShow(show: PlannedShow): Promise<void> {
    if (this.$cancelling()) return;
    this.$rowError.set(undefined);
    if (!(await this.dialogs.confirm(CANCEL_CONFIRM))) return;
    this.$cancelling.set(show.id);
    this.$dating.set(undefined);
    try {
      const cancelled = await this.api.cancelShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.replaceShow(cancelled);
    } catch (err) {
      this.$rowError.set({
        id: show.id,
        text: cancelErrorText(err, show).text,
      });
    } finally {
      this.$cancelling.set(undefined);
    }
  }

  protected editAskHandle(): void {
    const sid = this.$spaceID();
    this.$askDraft.set(sid ? (this.pageMetaOf(sid).askPage?.handle ?? '') : '');
    this.$askError.set(undefined);
    this.$askEditing.set(true);
  }

  protected cancelAskEdit(): void {
    this.$askError.set(undefined);
    this.$askEditing.set(false);
  }

  protected onAskDraftInput(value: string): void {
    this.$askDraft.set(value);
    this.$askError.set(undefined);
  }

  protected async saveAskHandle(): Promise<void> {
    const spaceID = this.$spaceID();
    if (!spaceID || this.$askBusy() || !this.api.claimAskPage) return;
    const { handle, problem } = this.$askPreview();
    if (problem) {
      this.$askError.set(problem);
      return;
    }
    this.$askBusy.set(true);
    this.$askError.set(undefined);
    try {
      const saved = await this.api.claimAskPage(spaceID, handle);
      this.$pageMetaMap.update((m) => ({
        ...m,
        [spaceID]: {
          ...(m[spaceID] ?? EMPTY_PAGE_META),
          loading: false,
          askPage: saved,
          error: undefined,
        },
      }));
      if (this.$spaceID() === spaceID) {
        this.$askEditing.set(false);
        this.router
          .navigate([studioPagePath(saved.handle)], {
            queryParamsHandling: 'merge',
            replaceUrl: true,
          })
          .catch(console.error);
      }
    } catch (err) {
      if (this.$spaceID() === spaceID) {
        this.$askError.set(
          errorCode(err) === 'ask_handle_unavailable'
            ? 'That Ask page handle is already taken. Try another.'
            : planningErrorText(
                err,
                'We could not save your Ask page handle. Please try again.',
              ),
        );
      }
    } finally {
      this.$askBusy.set(false);
    }
  }

  protected async loadPageMeta(
    spaceID: string,
    force = false,
  ): Promise<void> {
    if (!force && this.$pageMetaMap()[spaceID]?.loading) return;
    const gen = (this.metaGeneration.get(spaceID) ?? 0) + 1;
    this.metaGeneration.set(spaceID, gen);
    if (!this.api.getSpaceAskPageState && !this.api.getAskPage) {
      this.$pageMetaMap.update((m) => ({
        ...m,
        [spaceID]: { loading: false, askPage: null, channels: [] },
      }));
      return;
    }
    this.$pageMetaMap.update((m) => ({
      ...m,
      [spaceID]: {
        loading: true,
        askPage: force ? undefined : m[spaceID]?.askPage,
        channels: m[spaceID]?.channels ?? [],
      },
    }));
    try {
      const readState = this.api.getSpaceAskPageState;
      const readAsk = this.api.getAskPage;
      const state = readState
        ? await readState.call(this.api, spaceID)
        : {
            askPage: readAsk ? await readAsk.call(this.api, spaceID) : null,
            channels: [] as readonly PageChannel[],
          };
      if (this.metaGeneration.get(spaceID) !== gen) return;
      this.$pageMetaMap.update((m) => ({
        ...m,
        [spaceID]: {
          loading: false,
          askPage: state.askPage,
          channels: state.channels,
        },
      }));
    } catch (err) {
      if (this.metaGeneration.get(spaceID) !== gen) return;
      this.$pageMetaMap.update((m) => ({
        ...m,
        [spaceID]: {
          loading: false,
          askPage: m[spaceID]?.askPage,
          channels: m[spaceID]?.channels ?? [],
          error: planningErrorText(
            err,
            'We could not load your Ask page right now. Retry.',
          ),
        },
      }));
    }
  }

  private scopeSpaceIDs(): string[] {
    const scope = this.$scope();
    if (!scope) return [];
    if (scope === STUDIO_ALL_SCOPE) {
      return (this.$spaces() ?? []).map((s) => s.id);
    }
    return [scope];
  }

  private replaceShow(updated: PlannedShow): void {
    this.$showsBySpace.update((map) => {
      const cur = map[updated.spaceID];
      if (!cur || cur.kind !== 'ready') return map;
      return {
        ...map,
        [updated.spaceID]: {
          kind: 'ready',
          shows: cur.shows.map((s) => (s.id === updated.id ? updated : s)),
        },
      };
    });
  }

  private async loadSpaceShows(spaceID: string): Promise<void> {
    const gen = (this.showsGeneration.get(spaceID) ?? 0) + 1;
    this.showsGeneration.set(spaceID, gen);
    this.$showsBySpace.update((m) => ({
      ...m,
      [spaceID]: { kind: 'loading' },
    }));
    try {
      const shows = await this.api.planningShows(spaceID);
      if (this.showsGeneration.get(spaceID) !== gen) return;
      this.$showsBySpace.update((m) => ({
        ...m,
        [spaceID]: { kind: 'ready', shows },
      }));
    } catch (err) {
      if (this.showsGeneration.get(spaceID) !== gen) return;
      this.$showsBySpace.update((m) => ({
        ...m,
        [spaceID]: {
          kind: 'failed',
          text: planningErrorText(
            err,
            'We could not load your shows. Check the connection and retry.',
          ),
        },
      }));
    }
  }

  private async loadSpaceEnded(spaceID: string): Promise<void> {
    const gen = (this.endedGeneration.get(spaceID) ?? 0) + 1;
    this.endedGeneration.set(spaceID, gen);
    this.$endedBySpace.update((m) => ({
      ...m,
      [spaceID]: { kind: 'loading' },
    }));
    try {
      const shows = await this.api.endedShows(spaceID);
      if (this.endedGeneration.get(spaceID) !== gen) return;
      this.$endedBySpace.update((m) => ({
        ...m,
        [spaceID]: { kind: 'ready', shows },
      }));
    } catch (err) {
      if (this.endedGeneration.get(spaceID) !== gen) return;
      this.$endedBySpace.update((m) => ({
        ...m,
        [spaceID]: {
          kind: 'failed',
          text: planningErrorText(
            err,
            'We could not load your completed shows. Check the connection and retry.',
          ),
        },
      }));
    }
  }
}
