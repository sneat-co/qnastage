// Studio's discounts section, on /studio (My shows) and /studio/show/{code}:
// the creator's €15 gift voucher of this month and their €10 give-away codes,
// each with a copy link. A link opened by another creator is kept on their
// device (discount-links.ts) and applies to their first purchase; the
// creator becomes their referrer and can never use their own.
// Entry: the two Studio pages. Every action stays here: Create voucher shows
// its link, Create code adds a row with its link, Revoke marks the row.
// Without the server's discount routes (404/503) the section is not shown.
import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  Injectable,
  InjectionToken,
  signal,
} from '@angular/core';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { distinctUntilChanged, firstValueFrom, map } from 'rxjs';
import { CopyLinkComponent } from './copy-link.component';
import { DISCOUNT_SOURCE_PATTERN } from './discount-links';

export type VoucherState = 'none' | 'left' | 'used' | 'revoked';

export interface VoucherSummary {
  readonly month: string;
  readonly state: VoucherState;
  readonly id?: string;
  readonly expires?: string;
}

export interface DiscountCodeSummary {
  readonly id: string;
  readonly source: string;
  readonly status: string;
  readonly reservedCount: number;
  readonly acceptedCount: number;
  readonly createdAt: string;
}

export interface StudioDiscounts {
  readonly voucher: VoucherSummary;
  readonly codes: readonly DiscountCodeSummary[];
}

export interface StudioDiscountsApi {
  list(): Promise<StudioDiscounts>;
  createVoucher(): Promise<VoucherSummary>;
  createCode(source: string): Promise<DiscountCodeSummary>;
  revoke(id: string): Promise<void>;
}

@Injectable({ providedIn: 'root' })
export class SneatStudioDiscountsApi implements StudioDiscountsApi {
  private readonly api = inject(SneatApiService);
  list() {
    return firstValueFrom(
      this.api.get<StudioDiscounts>('qnastage/list_discounts'),
    );
  }
  createVoucher() {
    return firstValueFrom(
      this.api.post<VoucherSummary>('qnastage/create_voucher', {}),
    );
  }
  createCode(source: string) {
    return firstValueFrom(
      this.api.post<DiscountCodeSummary>('qnastage/create_discount_code', {
        source,
      }),
    );
  }
  async revoke(id: string) {
    await firstValueFrom(
      this.api.post<object>('qnastage/revoke_discount', { id }),
    );
  }
}

export const QNASTAGE_STUDIO_DISCOUNTS_API =
  new InjectionToken<StudioDiscountsApi>('QNASTAGE_STUDIO_DISCOUNTS_API', {
    providedIn: 'root',
    factory: () => inject(SneatStudioDiscountsApi),
  });

type State =
  | { readonly kind: 'loading' }
  | { readonly kind: 'off' }
  | { readonly kind: 'failed' }
  | { readonly kind: 'ready'; readonly discounts: StudioDiscounts };

const VOUCHER_TEXT: Readonly<Record<VoucherState, string>> = {
  none: '1 left this month',
  left: '1 left this month',
  used: 'Used',
  revoked: 'Revoked',
};

@Component({
  selector: 'qnastage-studio-discounts',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    CopyLinkComponent,
    IonBadge,
    IonButton,
    IonCard,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSkeletonText,
  ],
  styles: `
    .problem {
      color: var(--ion-color-danger, #c5000f);
    }
    .hint {
      color: var(--ion-color-medium, #636469);
      font-size: 14px;
    }
    .link {
      padding: 0 16px 8px;
    }
    :host-context(.studio-main) ion-card {
      margin-inline: 0;
    }
  `,
  template: `
    @let st = state();
    @if (st.kind !== 'off') {
      <ion-card data-test="studio-discounts">
        <ion-item-divider color="light">
          <ion-label><h2>Discounts for creators you invite</h2></ion-label>
        </ion-item-divider>
        @switch (st.kind) {
          @case ('loading') {
            <ion-list lines="none">
              <ion-item
                ><ion-skeleton-text animated style="width: 60%"
              /></ion-item>
            </ion-list>
          }
          @case ('failed') {
            <ion-list lines="none">
              <ion-item data-test="discounts-failed">
                <ion-label class="ion-text-wrap problem"
                  >We could not load your discounts.</ion-label
                >
                <ion-button slot="end" fill="outline" (click)="load()"
                  >Retry</ion-button
                >
              </ion-item>
            </ion-list>
          }
          @case ('ready') {
            @let v = st.discounts.voucher;
            <ion-list>
              <ion-item lines="none" data-test="voucher">
                <ion-label class="ion-text-wrap">
                  <h3>€15 gift voucher</h3>
                  <p>
                    One a month, for another creator's first show. You become
                    their referrer.
                  </p>
                </ion-label>
                <ion-badge
                  slot="end"
                  data-test="voucher-state"
                  [color]="
                    v.state === 'used' || v.state === 'revoked'
                      ? 'medium'
                      : 'success'
                  "
                  >{{ voucherText[v.state] }}</ion-badge
                >
              </ion-item>
              @if (v.state === 'none') {
                <div class="link">
                  <ion-button
                    data-test="create-voucher"
                    [disabled]="busy()"
                    (click)="createVoucher()"
                    >Create €15 voucher</ion-button
                  >
                </div>
              } @else if (v.state === 'left' && v.id) {
                <div class="link">
                  <qnastage-copy-link
                    label="Voucher link"
                    [url]="linkOf('voucher', v.id)"
                  />
                  <ion-button
                    fill="clear"
                    size="small"
                    color="danger"
                    data-test="revoke-voucher"
                    [disabled]="busy()"
                    (click)="revokeVoucher(v)"
                    >Revoke voucher</ion-button
                  >
                </div>
              }
              <ion-item lines="none">
                <ion-label class="ion-text-wrap">
                  <h3>€10 give-away codes</h3>
                  <p>
                    Public and reusable: share one where you post. Each creator
                    can use one discount, once.
                  </p>
                </ion-label>
              </ion-item>
              @for (c of st.discounts.codes; track c.id) {
                <ion-item data-test="code">
                  <ion-label class="ion-text-wrap">
                    <h3>{{ c.source }} · {{ c.id }}</h3>
                    <p>
                      {{ c.acceptedCount }} used · {{ c.reservedCount }} pending
                    </p>
                  </ion-label>
                  @if (c.status === 'revoked') {
                    <ion-badge slot="end" color="medium">Revoked</ion-badge>
                  } @else {
                    <qnastage-copy-link
                      slot="end"
                      [compact]="true"
                      [url]="linkOf('code', c.id)"
                    />
                    <ion-button
                      slot="end"
                      fill="clear"
                      size="small"
                      color="danger"
                      data-test="revoke-code"
                      [disabled]="busy()"
                      (click)="revoke(c.id)"
                      >Revoke</ion-button
                    >
                  }
                </ion-item>
              }
              <ion-item lines="none">
                <ion-input
                  data-test="code-source"
                  label="Where you share it"
                  labelPlacement="stacked"
                  placeholder="youtube"
                  maxlength="32"
                  autocapitalize="off"
                  [value]="source()"
                  (ionInput)="
                    source.set(
                      ($any($event).detail.value ?? '').trim().toLowerCase()
                    )
                  "
                />
                <ion-button
                  slot="end"
                  data-test="create-code"
                  [disabled]="busy() || !validSource()"
                  (click)="createCode()"
                  >Create code</ion-button
                >
              </ion-item>
              @if (source() && !validSource()) {
                <ion-item lines="none">
                  <ion-note class="hint ion-text-wrap" data-test="source-hint"
                    >Use up to 32 lowercase letters, digits, - or _.</ion-note
                  >
                </ion-item>
              }
              @if (error(); as text) {
                <ion-item lines="none" data-test="discounts-error">
                  <ion-label class="ion-text-wrap problem">{{
                    text
                  }}</ion-label>
                </ion-item>
              }
            </ion-list>
          }
        }
      </ion-card>
    }
  `,
})
export class StudioDiscountsComponent {
  private readonly api = inject(QNASTAGE_STUDIO_DISCOUNTS_API);
  private readonly origin = inject(DOCUMENT).location?.origin ?? '';
  protected readonly voucherText = VOUCHER_TEXT;
  protected readonly state = signal<State>({ kind: 'loading' });
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly source = signal('');
  protected readonly validSource = computed(() =>
    DISCOUNT_SOURCE_PATTERN.test(this.source()),
  );

  /** Each signed-in account's load; an older answer is dropped. */
  private generation = 0;

  constructor() {
    const auth = inject(SneatAuthStateService, { optional: true });
    if (!auth) {
      void this.load();
      return;
    }
    // Load for the signed-in account, again when it changes; none: off.
    auth.authUser
      .pipe(
        map((user) =>
          user && user.isAnonymous !== true ? user.uid : undefined,
        ),
        distinctUntilChanged(),
        takeUntilDestroyed(),
      )
      .subscribe((uid) => {
        if (uid) void this.load();
        else {
          this.generation++;
          this.state.set({ kind: 'off' });
        }
      });
  }

  protected linkOf(kind: 'voucher' | 'code', id: string): string {
    const url = new URL('/studio', this.origin || 'https://askstage.tv');
    url.searchParams.set(kind, id);
    return url.href;
  }

  async load(): Promise<void> {
    const generation = ++this.generation;
    this.state.set({ kind: 'loading' });
    this.error.set('');
    try {
      const discounts = await this.api.list();
      if (generation === this.generation)
        this.state.set({ kind: 'ready', discounts });
    } catch (err) {
      if (generation !== this.generation) return;
      const off =
        err instanceof HttpErrorResponse &&
        (err.status === 404 || err.status === 503 || err.status === 401);
      this.state.set({ kind: off ? 'off' : 'failed' });
    }
  }

  private update(f: (d: StudioDiscounts) => StudioDiscounts): void {
    const st = this.state();
    if (st.kind === 'ready')
      this.state.set({ kind: 'ready', discounts: f(st.discounts) });
  }

  /**
   * Runs one action. Only revoking the voucher has a conflict of its own (it
   * is used or held by a checkout): its state is then reloaded, so the card
   * shows what is true now.
   */
  private async act(
    action: () => Promise<void>,
    failure: string,
    voucherConflict = false,
  ): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    let conflict = false;
    try {
      await action();
    } catch (err) {
      conflict =
        voucherConflict &&
        err instanceof HttpErrorResponse &&
        err.status === 409;
      this.error.set(
        conflict ? 'This voucher is used or held by a checkout.' : failure,
      );
    } finally {
      this.busy.set(false);
    }
    if (conflict) {
      const message = this.error();
      await this.load();
      this.error.set(message);
    }
  }

  protected createVoucher(): Promise<void> {
    return this.act(async () => {
      const voucher = await this.api.createVoucher();
      this.update((d) => ({ ...d, voucher }));
    }, 'The voucher could not be created. Try again.');
  }

  protected createCode(): Promise<void> {
    const source = this.source();
    if (!DISCOUNT_SOURCE_PATTERN.test(source)) return Promise.resolve();
    return this.act(async () => {
      const code = await this.api.createCode(source);
      this.source.set('');
      this.update((d) => ({ ...d, codes: [code, ...d.codes] }));
    }, 'The code could not be created. Try again.');
  }

  protected revokeVoucher(v: VoucherSummary): Promise<void> {
    const id = v.id;
    if (!id) return Promise.resolve();
    return this.act(
      async () => {
        await this.api.revoke(id);
        this.update((d) => ({
          ...d,
          voucher: { ...d.voucher, state: 'revoked' },
        }));
      },
      'The voucher could not be revoked. Try again.',
      true,
    );
  }

  protected revoke(id: string): Promise<void> {
    return this.act(async () => {
      await this.api.revoke(id);
      this.update((d) => ({
        ...d,
        codes: d.codes.map((c) =>
          c.id === id ? { ...c, status: 'revoked' } : c,
        ),
      }));
    }, 'The code could not be revoked. Try again.');
  }
}
