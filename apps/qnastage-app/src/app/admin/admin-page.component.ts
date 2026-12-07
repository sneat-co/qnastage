import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  signal,
  WritableSignal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { AlertController } from '@ionic/angular/alert-controller';
import { IonBadge } from '@ionic/angular/ion-badge';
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
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';

import {
  AdminApi,
  QNASTAGE_ADMIN_API,
  ChannelFacts,
  ClaimRow,
  Creator,
  DiscountsView,
  euros,
  Lookup,
  LookupUser,
  Problem,
  PurchaseRow,
  Switches,
} from './admin-api';
import { AdminFreeShowsCardComponent } from './free-shows-card.component';
import { AdminPrivatePackOfferComponent } from './private-pack-offer.component';

// /admin: the platform admin's page (founder, 2026-11-20, "Do all 7").
// Entry: the side menu's "Admin" item (shown to the admin's email only) or
// the URL. Every card loads on its own; the server answers 403 to anyone but
// the admin, and the page then shows one "Admin only" card. Exits: a show
// opens its public page (/show/{code}); a channel opens on its platform.
// Disabling a code asks first, then reloads the codes card.

type Section<T> =
  { kind: 'loading' } | { kind: 'failed' } | { kind: 'ready'; data: T };

/** The channel's page, or null when it has no addressable URL (a Twitch
 * channel is addressed by its login, not its numeric ID). */
function channelUrl(c: {
  platform: string;
  channelID: string;
  handle?: string;
}): string | undefined {
  if (c.platform === 'youtube')
    return `https://www.youtube.com/channel/${encodeURIComponent(c.channelID)}`;
  if (c.platform === 'twitch' && c.handle)
    return `https://www.twitch.tv/${encodeURIComponent(c.handle.replace(/^@/, ''))}`;
  return undefined; // ion-item renders a link for any defined href
}

const PLATFORM_NAMES: Record<string, string> = {
  youtube: 'YouTube',
  twitch: 'Twitch',
};

/** Statuses of a purchase row that collected money. */
const PAID_STATUSES = new Set([
  'active',
  'closed',
  'restricted',
  'refunded',
  'refund_pending',
  'paid',
]);

const PROBLEM_TITLES: Record<string, string> = {
  stuck_checkout: 'Stuck checkout',
  stream_failed: 'Live video failed',
  vertical_failed: 'Portrait stream failed',
  discount_hold_expired: 'Discount hold not released',
};

@Component({
  selector: 'qnastage-admin-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    FormsModule,
    RouterLink,
    AdminFreeShowsCardComponent,
    AdminPrivatePackOfferComponent,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonMenuButton,
    IonTitle,
    IonContent,
    IonCard,
    IonItemDivider,
    IonList,
    IonItem,
    IonLabel,
    IonNote,
    IonBadge,
    IonButton,
    IonIcon,
    IonSpinner,
    IonInput,
    IonSegment,
    IonSegmentButton,
    IonSelect,
    IonSelectOption,
  ],
  styles: `
    ion-item.sub {
      --padding-start: 32px;
      font-size: 0.9em;
    }
    ion-label p.meta {
      white-space: normal;
    }
    ion-badge {
      margin-inline-start: 4px;
      vertical-align: middle;
    }
    .lookup-form {
      display: flex;
      gap: 8px;
      align-items: center;
      padding: 0 16px 8px;
      flex-wrap: wrap;
    }
    .lookup-form ion-input,
    .lookup-form ion-select {
      flex: 1 1 160px;
    }
  `,
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title>Admin</ion-title>
        <ion-buttons slot="end">
          <ion-button
            color="medium"
            data-test="reload"
            aria-label="Reload"
            (click)="loadAll()"
          >
            <ion-icon name="refresh-outline" />
          </ion-button>
        </ion-buttons>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      @if (denied()) {
        <ion-card data-test="denied">
          <ion-item-divider color="warning">
            <ion-label
              ><h2>
                {{ blocked() === 'off' ? 'Admin is off' : 'Admin only' }}
              </h2></ion-label
            >
          </ion-item-divider>
          <ion-item lines="none">
            <ion-label class="ion-text-wrap">
              @if (blocked() === 'off') {
                This server does not serve the admin area.
              } @else {
                This page is for the AskStage platform admin. Sign in with that
                account (Google) to open it.
              }
            </ion-label>
          </ion-item>
        </ion-card>
      } @else {
        <!-- 7. Switches -->
        <ion-card data-test="switches">
          <ion-item-divider color="light">
            <ion-label><h2>Switches</h2></ion-label>
            <ion-note slot="end">read-only</ion-note>
          </ion-item-divider>
          @switch (switches().kind) {
            @case ('loading') {
              <ion-item lines="none"><ion-spinner /></ion-item>
            }
            @case ('failed') {
              <ion-item lines="none" color="danger" data-test="failed">
                <ion-label>Could not load the switches.</ion-label>
              </ion-item>
            }
            @case ('ready') {
              @let s = switchesData()!;
              <ion-list lines="full">
                <ion-item>
                  <ion-label>Live video</ion-label>
                  <ion-note slot="end" data-test="live-video">
                    {{ liveVideoText(s) }}
                  </ion-note>
                </ion-item>
                <ion-item>
                  <ion-label>Unpaid video Spaces</ion-label>
                  <ion-note slot="end">
                    {{ (s.unpaidVideoSpaceIDs ?? []).join(', ') || 'none' }}
                  </ion-note>
                </ion-item>
                <ion-item>
                  <ion-label>
                    Live payments
                    <p>QNASTAGE_LIVE_PACK_CONFIG</p>
                  </ion-label>
                  <ion-badge
                    slot="end"
                    data-test="live-payments"
                    [color]="s.livePayments ? 'success' : 'medium'"
                    >{{ s.livePayments ? 'on' : 'off' }}</ion-badge
                  >
                </ion-item>
                <ion-item>
                  <ion-label>Payment modes</ion-label>
                  <ion-note slot="end">
                    packs {{ s.packMode || 'off' }} · single shows
                    {{ s.singleShowMode || 'off' }}
                  </ion-note>
                </ion-item>
                <ion-item>
                  <ion-label>Checkout admission</ion-label>
                  <ion-note slot="end">{{
                    s.checkoutAdmissionStopped ? 'stopped' : 'open'
                  }}</ion-note>
                </ion-item>
                <ion-item lines="none">
                  <ion-label>First-purchase discounts</ion-label>
                  <ion-note slot="end">{{
                    s.discounts ? 'on' : 'off'
                  }}</ion-note>
                </ion-item>
              </ion-list>
            }
          }
        </ion-card>

        <!-- 5. Problems -->
        <ion-card data-test="problems">
          <ion-item-divider [color]="problemsCount() ? 'warning' : 'light'">
            <ion-label><h2>Needs attention</h2></ion-label>
            @if (problemsCount()) {
              <ion-badge slot="end" color="danger">{{
                problemsCount()
              }}</ion-badge>
            }
          </ion-item-divider>
          @switch (problems().kind) {
            @case ('loading') {
              <ion-item lines="none"><ion-spinner /></ion-item>
            }
            @case ('failed') {
              <ion-item lines="none" color="danger" data-test="failed">
                <ion-label>Could not load the problems.</ion-label>
              </ion-item>
            }
            @case ('ready') {
              <ion-list lines="full">
                @for (p of problemsData(); track $index) {
                  <ion-item data-test="problem">
                    <ion-icon
                      slot="start"
                      name="alert-circle-outline"
                      color="warning"
                    />
                    <ion-label class="ion-text-wrap">
                      <h3>{{ problemTitle(p) }}</h3>
                      <p class="meta">
                        {{ p.detail }}
                        @if (p.spaceID) {
                          · Space {{ p.spaceID }}
                        }
                      </p>
                    </ion-label>
                    @if (p.showID && p.code) {
                      <ion-button
                        slot="end"
                        fill="clear"
                        size="small"
                        [routerLink]="['/show', p.code]"
                        >{{ p.code }}</ion-button
                      >
                    }
                    <ion-note slot="end">{{
                      p.at | date: 'MMM d, HH:mm'
                    }}</ion-note>
                  </ion-item>
                } @empty {
                  <ion-item lines="none" data-test="empty">
                    <ion-label>Nothing needs attention.</ion-label>
                  </ion-item>
                }
              </ion-list>
            }
          }
        </ion-card>

        <!-- 1. Recent creators -->
        <ion-card data-test="creators">
          <ion-item-divider color="light">
            <ion-label><h2>Recent creators</h2></ion-label>
          </ion-item-divider>
          @switch (creators().kind) {
            @case ('loading') {
              <ion-item lines="none"><ion-spinner /></ion-item>
            }
            @case ('failed') {
              <ion-item lines="none" color="danger" data-test="failed">
                <ion-label>Could not load the creators.</ion-label>
              </ion-item>
            }
            @case ('ready') {
              <ion-list lines="full">
                @for (c of creatorsData(); track c.user.userID + c.spaceID) {
                  <ion-item data-test="creator">
                    <ion-label class="ion-text-wrap">
                      <h3>
                        {{ c.user.email || c.user.userID }}
                        @if (c.user.email && !c.user.emailVerified) {
                          <ion-badge color="warning">unverified</ion-badge>
                        }
                      </h3>
                      <p class="meta">
                        Space {{ c.spaceID }} · {{ c.showsCreated }}
                        {{ c.showsCreated === 1 ? 'show' : 'shows' }} · last
                        {{ c.lastShowAt | date: 'MMM d, HH:mm' }}
                      </p>
                      <p class="meta">
                        {{ purchasesSummary(c.purchases) }}
                      </p>
                    </ion-label>
                  </ion-item>
                  @for (
                    ch of c.channels ?? [];
                    track ch.platform + ch.channelID
                  ) {
                    <ion-item
                      class="sub"
                      [href]="channelUrl(ch)"
                      target="_blank"
                      detail="false"
                    >
                      <ion-icon
                        slot="start"
                        [name]="
                          ch.platform === 'twitch'
                            ? 'logo-twitch'
                            : 'logo-youtube'
                        "
                      />
                      <ion-label>{{ channelName(ch) }}</ion-label>
                      <ion-badge
                        slot="end"
                        data-test="channel-verified"
                        [color]="ch.verified ? 'success' : 'medium'"
                        >{{
                          ch.verified ? 'verified' : 'not verified'
                        }}</ion-badge
                      >
                    </ion-item>
                  }
                } @empty {
                  <ion-item lines="none" data-test="empty">
                    <ion-label>No shows yet.</ion-label>
                  </ion-item>
                }
              </ion-list>
            }
          }
        </ion-card>

        <!-- 3. Recent purchases -->
        <ion-card data-test="purchases">
          <ion-item-divider color="light">
            <ion-label><h2>Recent purchases</h2></ion-label>
          </ion-item-divider>
          @switch (purchases().kind) {
            @case ('loading') {
              <ion-item lines="none"><ion-spinner /></ion-item>
            }
            @case ('failed') {
              <ion-item lines="none" color="danger" data-test="failed">
                <ion-label>Could not load the purchases.</ion-label>
              </ion-item>
            }
            @case ('ready') {
              <ion-list lines="full">
                @for (p of purchasesData(); track p.kind + p.spaceID + p.id) {
                  <ion-item data-test="purchase">
                    <ion-label class="ion-text-wrap">
                      <h3>
                        {{ euros(p.paidCents) }} · {{ purchaseWhat(p) }}
                        @if (p.mode) {
                          <ion-badge
                            [color]="p.mode === 'live' ? 'success' : 'medium'"
                            >{{ p.mode }}</ion-badge
                          >
                        }
                      </h3>
                      <p class="meta">
                        {{ p.payerEmail || p.payerUserID }} · Space
                        {{ p.spaceID }}
                      </p>
                      @if (p.discountCents) {
                        <p class="meta" data-test="discount">
                          list {{ euros(p.listCents) }} −
                          {{ euros(p.discountCents) }} ({{
                            p.discountCode || 'no code'
                          }})
                        </p>
                      }
                      @if (p.refundCents) {
                        <p class="meta">refund {{ euros(p.refundCents) }}</p>
                      }
                    </ion-label>
                    <ion-note slot="end" class="ion-text-end">
                      {{ p.status }}<br />{{ p.at | date: 'MMM d, HH:mm' }}
                    </ion-note>
                  </ion-item>
                } @empty {
                  <ion-item lines="none" data-test="empty">
                    <ion-label>No purchases yet.</ion-label>
                  </ion-item>
                }
              </ion-list>
            }
          }
        </ion-card>

        <!-- 4. Vouchers and codes -->
        <ion-card data-test="discounts">
          <ion-item-divider color="light">
            <ion-label><h2>Vouchers and codes</h2></ion-label>
          </ion-item-divider>
          @if (discountError()) {
            <ion-item lines="none" color="danger" data-test="discount-error">
              <ion-label class="ion-text-wrap">{{ discountError() }}</ion-label>
            </ion-item>
          }
          @switch (discounts().kind) {
            @case ('loading') {
              <ion-item lines="none"><ion-spinner /></ion-item>
            }
            @case ('failed') {
              <ion-item lines="none" color="danger" data-test="failed">
                <ion-label>Could not load the vouchers and codes.</ion-label>
              </ion-item>
            }
            @case ('ready') {
              @let d = discountsData()!;
              <ion-list lines="full">
                @for (code of d.codes; track code.id) {
                  <ion-item data-test="code">
                    <ion-label class="ion-text-wrap">
                      <h3>
                        {{ code.id }}
                        <ion-badge color="medium">{{
                          code.kind === 'voucher' ? '€15 voucher' : '€10 code'
                        }}</ion-badge>
                        @if (code.status === 'revoked') {
                          <ion-badge color="danger">disabled</ion-badge>
                        } @else if (code.status === 'accepted') {
                          <ion-badge color="success">used</ion-badge>
                        } @else if (code.status === 'expired') {
                          <ion-badge color="medium">expired</ion-badge>
                        }
                      </h3>
                      <p class="meta">
                        by {{ code.creatorEmail || code.creatorUserID }}
                        @if (code.source) {
                          · {{ code.source }}
                        }
                        · {{ code.reserved }} reserved · {{ code.used }} used
                      </p>
                    </ion-label>
                    @if (canDisable(code)) {
                      <ion-button
                        slot="end"
                        fill="clear"
                        color="danger"
                        size="small"
                        data-test="disable"
                        [disabled]="busy()"
                        (click)="disable(code.id)"
                        >Disable</ion-button
                      >
                    }
                  </ion-item>
                  @for (c of code.claims; track $index) {
                    <ion-item class="sub" data-test="claim">
                      <ion-label class="ion-text-wrap">
                        {{ c.payerEmail || c.payerUserID }} ·
                        {{ claimChannel(c) }}
                      </ion-label>
                      <ion-note slot="end">{{ claimStatus(c) }}</ion-note>
                    </ion-item>
                  }
                } @empty {
                  <ion-item lines="none" data-test="empty">
                    <ion-label>No vouchers or codes yet.</ion-label>
                  </ion-item>
                }
                <ion-item-divider>
                  <ion-label>Channels that used a discount</ion-label>
                </ion-item-divider>
                @for (c of d.channels; track $index) {
                  <ion-item data-test="discount-channel">
                    <ion-label>{{ claimChannel(c) }}</ion-label>
                    <ion-note slot="end"
                      >{{ c.payerEmail || c.payerUserID }} ·
                      {{ claimStatus(c) }}</ion-note
                    >
                  </ion-item>
                } @empty {
                  <ion-item lines="none">
                    <ion-label>None yet.</ion-label>
                  </ion-item>
                }
              </ion-list>
            }
          }
        </ion-card>

        <!-- 2. Free-show codes -->
        <qnastage-admin-free-shows (refused)="block($event)" />
        @if (switchesData()?.privatePackOffers) {
          <qnastage-admin-private-pack-offer (refused)="block($event)" />
        }

        <!-- 6. Lookup -->
        <ion-card data-test="lookup">
          <ion-item-divider color="light">
            <ion-label><h2>Lookup</h2></ion-label>
          </ion-item-divider>
          <ion-segment
            [value]="lookupBy()"
            (ionChange)="lookupBy.set($any($event.detail.value))"
          >
            <ion-segment-button value="email">Email</ion-segment-button>
            <ion-segment-button value="channel">Channel</ion-segment-button>
          </ion-segment>
          <form class="lookup-form" (ngSubmit)="search()">
            @if (lookupBy() === 'email') {
              <ion-input
                name="email"
                type="email"
                label="Email"
                labelPlacement="stacked"
                data-test="lookup-email"
                [(ngModel)]="email"
              />
            } @else {
              <ion-select
                name="platform"
                label="Platform"
                labelPlacement="stacked"
                [(ngModel)]="platform"
              >
                <ion-select-option value="youtube">YouTube</ion-select-option>
                <ion-select-option value="twitch">Twitch</ion-select-option>
              </ion-select>
              <ion-input
                name="channelID"
                label="Channel ID"
                labelPlacement="stacked"
                placeholder="UC…"
                data-test="lookup-channel"
                [(ngModel)]="channelID"
              />
            }
            <ion-button
              type="submit"
              data-test="search"
              [disabled]="lookupBusy() || !canSearch()"
              >Look up</ion-button
            >
          </form>
          @if (lookupBusy()) {
            <ion-item lines="none"><ion-spinner /></ion-item>
          }
          @if (lookupError()) {
            <ion-item lines="none" color="danger" data-test="lookup-error">
              <ion-label>{{ lookupError() }}</ion-label>
            </ion-item>
          }
          @if (lookup(); as l) {
            <ion-list lines="full" data-test="lookup-result">
              @if (l.channel; as ch) {
                <ion-item
                  [href]="channelUrl(ch)"
                  target="_blank"
                  detail="false"
                >
                  <ion-label>
                    <h3>{{ channelName(ch) }}</h3>
                    <p>{{ ch.ownerUserIDs?.length ?? 0 }} owner(s)</p>
                  </ion-label>
                  <ion-badge
                    slot="end"
                    [color]="ch.verified ? 'success' : 'medium'"
                    >{{ ch.verified ? 'verified' : 'not verified' }}</ion-badge
                  >
                </ion-item>
              }
              @for (u of l.users; track u.user.userID) {
                <ion-item-divider>
                  <ion-label>{{ u.user.email || u.user.userID }}</ion-label>
                </ion-item-divider>
                <ion-item data-test="lookup-user">
                  <ion-label class="ion-text-wrap">
                    <p class="meta">
                      First purchase:
                      {{
                        u.firstPurchaseAt
                          ? (u.firstPurchaseAt | date: 'MMM d, y')
                          : 'none'
                      }}
                      · Discount:
                      {{ discountText(u) }}
                    </p>
                  </ion-label>
                </ion-item>
                @for (s of u.spaces; track s.spaceID) {
                  <ion-item class="sub" data-test="lookup-space">
                    <ion-label class="ion-text-wrap">
                      <h3>Space {{ s.spaceID }}</h3>
                      <p class="meta">
                        {{ (s.shows ?? []).length }} shows ·
                        {{ purchasesSummary(s.purchases) }} ·
                        {{ (s.channels ?? []).length }} channels
                      </p>
                    </ion-label>
                  </ion-item>
                  @for (sh of s.shows ?? []; track sh.showID) {
                    <ion-item
                      class="sub"
                      [routerLink]="sh.code ? ['/show', sh.code] : null"
                    >
                      <ion-label>{{ sh.title }}</ion-label>
                      <ion-note slot="end"
                        >{{ sh.level }} · {{ sh.state }}</ion-note
                      >
                    </ion-item>
                  }
                }
              } @empty {
                <ion-item lines="none" data-test="lookup-none">
                  <ion-label>Nobody found.</ion-label>
                </ion-item>
              }
            </ion-list>
          }
        </ion-card>
      }
    </ion-content>
  `,
})
export class AdminPageComponent {
  private readonly api: AdminApi = inject(QNASTAGE_ADMIN_API);
  private readonly alerts = inject(AlertController);

  protected readonly euros = euros;
  protected readonly channelUrl = channelUrl;

  /** "denied": not the admin (401/403); "off": this server serves no admin
   * routes (404). Either replaces every card with one notice. */
  protected readonly blocked = signal<'' | 'denied' | 'off'>('');
  protected readonly denied = () => this.blocked() !== '';
  protected readonly switches = signal<Section<Switches>>({ kind: 'loading' });
  protected readonly problems = signal<Section<Problem[]>>({ kind: 'loading' });
  protected readonly creators = signal<Section<Creator[]>>({ kind: 'loading' });
  protected readonly purchases = signal<Section<PurchaseRow[]>>({
    kind: 'loading',
  });
  protected readonly discounts = signal<Section<DiscountsView>>({
    kind: 'loading',
  });
  protected readonly busy = signal(false);
  protected readonly discountError = signal('');

  protected readonly lookupBy = signal<'email' | 'channel'>('email');
  protected email = '';
  protected platform = 'youtube';
  protected channelID = '';
  protected readonly lookup = signal<Lookup | undefined>(undefined);
  protected readonly lookupBusy = signal(false);
  protected readonly lookupError = signal('');

  constructor() {
    this.loadAll();
  }

  loadAll(): void {
    this.blocked.set('');
    void this.load(this.switches, () => this.api.switches());
    void this.load(this.problems, () => this.api.problems());
    void this.load(this.creators, () => this.api.creators());
    void this.load(this.purchases, () => this.api.purchases());
    void this.load(this.discounts, () => this.api.discounts());
  }

  private async load<T>(
    section: WritableSignal<Section<T>>,
    read: () => Promise<T>,
  ): Promise<void> {
    section.set({ kind: 'loading' });
    try {
      section.set({ kind: 'ready', data: await read() });
    } catch (err) {
      this.block(err);
      section.set({ kind: 'failed' });
    }
  }

  /** Turns a refusal of the whole admin area into the one notice. */
  protected block(err: unknown): boolean {
    if (!(err instanceof HttpErrorResponse)) return false;
    if (err.status === 401 || err.status === 403) this.blocked.set('denied');
    else if (err.status === 404 && err.error?.error?.code === 'not_found')
      this.blocked.set('off');
    else return false;
    return true;
  }

  private data<T>(s: Section<T>): T | undefined {
    return s.kind === 'ready' ? s.data : undefined;
  }

  protected switchesData = () => this.data(this.switches());
  protected problemsData = () => this.data(this.problems()) ?? [];
  protected creatorsData = () => this.data(this.creators()) ?? [];
  protected purchasesData = () => this.data(this.purchases()) ?? [];
  protected discountsData = () => this.data(this.discounts());
  protected problemsCount = () => this.problemsData().length;

  protected liveVideoText(s: Switches): string {
    if (!s.liveVideo) return 'off';
    if (s.liveVideoAllSpaces) return 'on, every Space';
    return 'on: ' + ((s.liveVideoSpaceIDs ?? []).join(', ') || 'no Space');
  }

  protected problemTitle(p: Problem): string {
    return PROBLEM_TITLES[p.kind] ?? p.kind;
  }

  protected channelName(ch: ChannelFacts): string {
    const name = ch.title || ch.handle || ch.channelID;
    return `${PLATFORM_NAMES[ch.platform] ?? ch.platform} · ${name}`;
  }

  protected claimChannel(c: ClaimRow): string {
    return c.channel.channelID
      ? `${c.channel.platform} ${c.channel.channelID}`
      : 'no channel';
  }

  protected claimStatus(c: ClaimRow): string {
    if (c.expired && c.status === 'reserved') return 'reserved, expired';
    return c.status === 'consumed' ? 'used' : c.status;
  }

  protected purchaseWhat(p: PurchaseRow): string {
    if (p.kind === 'single') return 'single show';
    return `${p.plan || p.kind}${p.units ? ' · ' + p.units + ' shows' : ''}`;
  }

  /** Paid purchases and what they collected net of refunds; open,
   * expired or cancelled checkouts are not purchases. */
  protected purchasesSummary(rows: PurchaseRow[] | null | undefined): string {
    const paid = (rows ?? []).filter((p) => {
      const status = p.status ?? '';
      return PAID_STATUSES.has(status) || status.startsWith('refund_');
    });
    if (!paid.length) return 'no purchases';
    // Test and live money are never added together.
    const net = new Map<string, number>();
    for (const p of paid) {
      const mode = p.mode || 'unknown';
      net.set(
        mode,
        (net.get(mode) ?? 0) + (p.paidCents ?? 0) - (p.refundCents ?? 0),
      );
    }
    const totals = [...net]
      .map(([mode, cents]) => `${euros(cents)} ${mode}`)
      .join(' · ');
    return `${paid.length} ${paid.length === 1 ? 'purchase' : 'purchases'} · ${totals}`;
  }

  protected discountText(u: LookupUser): string {
    const c = u.discountClaim;
    if (!c && !u.discountCode) return 'none';
    const status = c ? this.claimStatus(c) : 'unknown';
    return `${u.discountCode || 'unknown code'} (${status})`;
  }

  /** A voucher that is used can not be disabled; nor can a disabled one. */
  protected canDisable(code: { kind: string; status: string }): boolean {
    return (
      code.status !== 'revoked' &&
      code.status !== 'expired' &&
      !(code.kind === 'voucher' && code.status === 'accepted')
    );
  }

  async disable(id: string): Promise<void> {
    if (!(await this.confirm(id))) return;
    this.busy.set(true);
    this.discountError.set('');
    try {
      await this.api.disableDiscount(id);
      await this.load(this.discounts, () => this.api.discounts());
    } catch (err) {
      if (this.block(err)) return;
      this.discountError.set(
        err instanceof HttpErrorResponse && err.status === 409
          ? `${id} is a voucher in use; it can not be disabled.`
          : `Could not disable ${id}. Try again.`,
      );
    } finally {
      this.busy.set(false);
    }
  }

  private async confirm(id: string): Promise<boolean> {
    const alert = await this.alerts.create({
      header: `Disable ${id}?`,
      message: 'Nobody can claim it after this. Live checkouts finish.',
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Disable', role: 'destructive' },
      ],
    });
    await alert.present();
    const { role } = await alert.onDidDismiss();
    return role === 'destructive';
  }

  protected canSearch(): boolean {
    return this.lookupBy() === 'email'
      ? this.email.includes('@')
      : this.channelID.trim().length > 0;
  }

  async search(): Promise<void> {
    if (this.lookupBusy() || !this.canSearch()) return;
    this.lookupBusy.set(true);
    this.lookupError.set('');
    this.lookup.set(undefined);
    try {
      this.lookup.set(
        await this.api.lookup(
          this.lookupBy() === 'email'
            ? { email: this.email.trim() }
            : { platform: this.platform, channelID: this.channelID.trim() },
        ),
      );
    } catch (err) {
      if (this.block(err)) return;
      this.lookupError.set(
        err instanceof HttpErrorResponse && err.status === 400
          ? 'That is not a valid email or channel ID.'
          : 'The lookup failed. Try again.',
      );
    } finally {
      this.lookupBusy.set(false);
    }
  }
}
