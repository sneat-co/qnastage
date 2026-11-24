import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { AlertController } from '@ionic/angular/alert-controller';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { CopyLinkComponent } from '@sneat/extension-amastage';

import { checkoutTiers } from '../checkout/checkout-selection';
import {
  AdminApi,
  AMASTAGE_ADMIN_API,
  CreateFreeShowsRequest,
  FreeShowsCode,
} from './admin-api';

// Section 2 of /admin: free-show codes. Flow:
//   /admin ──Create──▶ the new code tops the list, with "Copy link"
//   the link /free/{code} ──▶ the claimant's page (free/free-shows-page)
//   a pending code ──Revoke, confirmed──▶ the list reloads; it shows "revoked"
// A refusal of the whole admin area (401/403/404) goes to the page, which
// replaces every card with one notice.

type TargetKind = 'email' | 'youtube' | 'twitch';

const TARGET_NAMES: Record<string, string> = {
  email: 'Email',
  youtube: 'YouTube',
  twitch: 'Twitch',
};

/** The claimant's link of a code. */
export function freeShowsLink(origin: string, id: string): string {
  return `${origin}/free/${encodeURIComponent(id)}`;
}

@Component({
  selector: 'amastage-admin-free-shows',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    FormsModule,
    CopyLinkComponent,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
    IonNote,
    IonBadge,
    IonButton,
    IonSpinner,
    IonInput,
    IonSegment,
    IonSegmentButton,
    IonSelect,
    IonSelectOption,
  ],
  styles: `
    ion-label p.meta {
      white-space: normal;
    }
    ion-badge {
      margin-inline-start: 4px;
      vertical-align: middle;
    }
    .create-form {
      display: flex;
      gap: 8px;
      align-items: flex-end;
      padding: 0 16px 8px;
      flex-wrap: wrap;
    }
    .create-form ion-input,
    .create-form ion-select {
      flex: 1 1 140px;
    }
  `,
  template: `
    <ion-card data-test="free-shows">
      <ion-item-divider color="light">
        <ion-label><h2>Free-show codes</h2></ion-label>
      </ion-item-divider>
      <ion-segment
        [value]="kind()"
        (ionChange)="kind.set($any($event.detail.value))"
      >
        <ion-segment-button value="email">Email</ion-segment-button>
        <ion-segment-button value="youtube">YouTube</ion-segment-button>
        <ion-segment-button value="twitch">Twitch</ion-segment-button>
      </ion-segment>
      <form class="create-form" (ngSubmit)="create()">
        @if (kind() === 'email') {
          <ion-input
            name="email"
            type="email"
            label="Email"
            labelPlacement="stacked"
            data-test="free-email"
            [(ngModel)]="email"
          />
        } @else {
          <ion-input
            name="channelID"
            labelPlacement="stacked"
            data-test="free-channel"
            [label]="kind() === 'youtube' ? 'Channel ID' : 'Twitch user ID'"
            [placeholder]="kind() === 'youtube' ? 'UC…' : '123456'"
            [(ngModel)]="channelID"
          />
        }
        <ion-select
          name="units"
          label="Shows"
          labelPlacement="stacked"
          data-test="free-units"
          [(ngModel)]="units"
        >
          @for (n of [1, 2, 3, 4, 5]; track n) {
            <ion-select-option [value]="n">{{ n }}</ion-select-option>
          }
        </ion-select>
        <ion-select
          name="band"
          label="Audience"
          labelPlacement="stacked"
          data-test="free-band"
          [(ngModel)]="band"
        >
          @for (t of tiers; track t.id) {
            <ion-select-option [value]="t.id">{{ t.label }}</ion-select-option>
          }
        </ion-select>
        <ion-button
          type="submit"
          data-test="free-create"
          [disabled]="busy() || !canCreate()"
          >Create code</ion-button
        >
      </form>
      @if (error()) {
        <ion-item lines="none" color="danger" data-test="free-error">
          <ion-label class="ion-text-wrap">{{ error() }}</ion-label>
        </ion-item>
      }
      @if (created(); as c) {
        <ion-item lines="none" color="light" data-test="free-created">
          <ion-label class="ion-text-wrap">
            <h3>{{ c.id }} created</h3>
            <p>
              Send the link to
              {{
                c.targetKind === 'email'
                  ? c.target
                  : 'the verified owner of ' + targetText(c)
              }}. It works once.
            </p>
          </ion-label>
          <amastage-copy-link slot="end" [compact]="true" [url]="link(c.id)" />
        </ion-item>
      }
      @switch (state()) {
        @case ('loading') {
          <ion-item lines="none"><ion-spinner /></ion-item>
        }
        @case ('failed') {
          <ion-item lines="none" color="danger" data-test="failed">
            <ion-label>Could not load the free-show codes.</ion-label>
            <ion-button
              slot="end"
              fill="clear"
              color="light"
              data-test="free-retry"
              (click)="reload()"
              >Retry</ion-button
            >
          </ion-item>
        }
        @default {
          <ion-list lines="full">
            @for (c of codes(); track c.id) {
              <ion-item data-test="free-code">
                <ion-label class="ion-text-wrap">
                  <h3>
                    {{ c.id }}
                    <ion-badge [color]="statusColor(c)">{{
                      statusText(c)
                    }}</ion-badge>
                  </h3>
                  <p class="meta">
                    {{ targetText(c) }} · {{ c.units }}
                    {{ c.units === 1 ? 'show' : 'shows' }} · audience
                    {{ bandText(c.band) }}
                  </p>
                  <p class="meta">
                    @if (c.claimedAt) {
                      claimed by {{ c.claimEmail || c.claimedBy }}
                      {{ c.claimedAt | date: 'MMM d, HH:mm' }}
                    } @else {
                      created {{ c.createdAt | date: 'MMM d' }} · expires
                      {{ c.expires | date: 'MMM d' }}
                    }
                  </p>
                </ion-label>
                @if (c.status === 'pending') {
                  <amastage-copy-link
                    slot="end"
                    [compact]="true"
                    [url]="link(c.id)"
                  />
                  <ion-button
                    slot="end"
                    fill="clear"
                    color="danger"
                    size="small"
                    data-test="free-revoke"
                    [disabled]="busy()"
                    (click)="revoke(c.id)"
                    >Revoke</ion-button
                  >
                }
              </ion-item>
            } @empty {
              <ion-item lines="none" data-test="empty">
                <ion-label>No free-show codes yet.</ion-label>
              </ion-item>
            }
          </ion-list>
        }
      }
    </ion-card>
  `,
})
export class AdminFreeShowsCardComponent {
  private readonly api: AdminApi = inject(AMASTAGE_ADMIN_API);
  private readonly alerts = inject(AlertController);

  /** A refusal of the whole admin area: the page shows its notice. */
  readonly refused = output<HttpErrorResponse>();

  protected readonly tiers = checkoutTiers;
  protected readonly state = signal<'loading' | 'failed' | 'ready'>('loading');
  protected readonly codes = signal<FreeShowsCode[]>([]);
  protected readonly created = signal<FreeShowsCode | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected readonly kind = signal<TargetKind>('email');
  protected email = '';
  protected channelID = '';
  protected units = 1;
  protected band = '0';

  constructor() {
    void this.reload();
  }

  async reload(): Promise<void> {
    this.state.set('loading');
    try {
      this.codes.set(await this.api.freeShows());
      this.state.set('ready');
    } catch (err) {
      this.refuse(err);
      this.state.set('failed');
    }
  }

  /** Passes a whole-area refusal up; true when it was one. */
  private refuse(err: unknown): boolean {
    if (
      err instanceof HttpErrorResponse &&
      (err.status === 401 ||
        err.status === 403 ||
        (err.status === 404 && err.error?.error?.code === 'not_found'))
    ) {
      this.refused.emit(err);
      return true;
    }
    return false;
  }

  protected link(id: string): string {
    return freeShowsLink(globalThis.location?.origin ?? '', id);
  }

  protected canCreate(): boolean {
    return this.kind() === 'email'
      ? this.email.includes('@')
      : this.channelID.trim().length > 0;
  }

  private request(): CreateFreeShowsRequest {
    const kind = this.kind();
    const common = { units: Number(this.units), band: this.band };
    return kind === 'email'
      ? { ...common, email: this.email.trim() }
      : { ...common, platform: kind, channelID: this.channelID.trim() };
  }

  async create(): Promise<void> {
    if (this.busy() || !this.canCreate()) return;
    this.busy.set(true);
    this.error.set('');
    this.created.set(undefined);
    try {
      const code = await this.api.createFreeShows(this.request());
      this.created.set(code);
      this.codes.update((list) => [
        code,
        ...list.filter((c) => c.id !== code.id),
      ]);
      if (this.state() === 'failed') void this.reload(); // show the list with the new code
      this.email = '';
      this.channelID = '';
    } catch (err) {
      if (this.refuse(err)) return;
      this.error.set(
        err instanceof HttpErrorResponse && err.status === 400
          ? 'Give a valid email or channel ID, 1 to 5 shows and a band.'
          : 'Could not create the code. Try again.',
      );
    } finally {
      this.busy.set(false);
    }
  }

  async revoke(id: string): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true); // one revoke, one dialog at a time
    try {
      if (!(await this.confirm(id))) return;
      this.error.set('');
      await this.api.revokeFreeShows(id);
      if (this.created()?.id === id) this.created.set(undefined);
      await this.reload();
    } catch (err) {
      if (this.refuse(err)) return;
      this.error.set(
        err instanceof HttpErrorResponse && err.status === 409
          ? `${id} was already claimed; it can not be revoked.`
          : `Could not revoke ${id}. Try again.`,
      );
    } finally {
      this.busy.set(false);
    }
  }

  private async confirm(id: string): Promise<boolean> {
    const alert = await this.alerts.create({
      header: `Revoke ${id}?`,
      message: 'The link stops working. Nobody can claim these shows.',
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Revoke', role: 'destructive' },
      ],
    });
    await alert.present();
    const { role } = await alert.onDidDismiss();
    return role === 'destructive';
  }

  protected targetText(c: FreeShowsCode): string {
    if (!c.targetKind) return 'unknown target';
    return `${TARGET_NAMES[c.targetKind]} ${c.target}`;
  }

  protected bandText(band: string): string {
    return checkoutTiers.find((t) => t.id === band)?.label ?? band;
  }

  protected statusText(c: FreeShowsCode): string {
    return c.status === 'accepted' ? 'claimed' : c.status;
  }

  protected statusColor(c: FreeShowsCode): string {
    if (c.status === 'accepted') return 'success';
    if (c.status === 'revoked') return 'danger';
    return 'medium';
  }
}
