import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

// The platform admin's reads (backend/api4askstage/admin.go). The server
// checks the admin on every call; the page's own check only hides the menu
// item.

export interface UserFacts {
  userID: string;
  email?: string;
  emailVerified: boolean;
  name?: string;
  spaceIDs?: string[];
}

export interface ChannelRef {
  platform: string;
  channelID: string;
}

export interface ChannelFacts extends ChannelRef {
  title?: string;
  handle?: string;
  verified: boolean;
  ownerUserIDs?: string[];
  spaceIDs?: string[];
  discountCode?: string;
  discountStatus?: string;
}

export interface ShowRow {
  spaceID: string;
  showID: string;
  code?: string;
  title: string;
  state: string;
  level: string;
  demo?: boolean;
  createdBy: string;
  createdAt: string;
}

export interface PurchaseRow {
  kind: 'pack' | 'plan' | 'single';
  spaceID: string;
  id: string;
  showID?: string;
  payerUserID: string;
  payerEmail?: string;
  plan?: string;
  units?: number;
  listCents: number;
  discountCents?: number;
  discountCode?: string;
  paidCents: number;
  refundCents?: number;
  status: string;
  mode?: string;
  at: string;
}

export interface SpaceView {
  spaceID: string;
  shows: ShowRow[];
  channels: ChannelFacts[];
  purchases: PurchaseRow[];
}

export interface Creator extends SpaceView {
  user: UserFacts;
  showsCreated: number;
  lastShowAt: string;
}

export interface ClaimRow {
  payerUserID: string;
  payerEmail?: string;
  channel: ChannelRef;
  spaceID: string;
  status: string;
  expired?: boolean;
  amountOffCents: number;
  paidCents: number;
  reservedAt: string;
  expiresAt: string;
  consumedAt?: string;
}

export interface CodeRow {
  id: string;
  kind: 'voucher' | 'code';
  creatorUserID: string;
  creatorEmail?: string;
  source?: string;
  status: string;
  reserved: number;
  used: number;
  createdAt: string;
  expires?: string;
  claims: ClaimRow[];
}

export interface DiscountsView {
  codes: CodeRow[];
  channels: ClaimRow[];
}

export interface Problem {
  kind: string;
  spaceID?: string;
  showID?: string;
  code?: string;
  detail: string;
  at: string;
}

export interface LookupUser {
  user: UserFacts;
  spaces: SpaceView[];
  discountClaim?: ClaimRow;
  discountCode?: string;
  firstPurchaseAt?: string;
}

export interface Lookup {
  channel?: ChannelFacts;
  users: LookupUser[];
}

export interface Switches {
  liveVideo: boolean;
  liveVideoAllSpaces: boolean;
  liveVideoSpaceIDs: string[];
  unpaidVideoSpaceIDs: string[];
  livePayments: boolean;
  packMode: string;
  singleShowMode: string;
  checkoutAdmissionStopped: boolean;
  discounts: boolean;
}

export type LookupQuery = { email: string } | ChannelRef;

export interface AdminApi {
  creators(): Promise<Creator[]>;
  purchases(): Promise<PurchaseRow[]>;
  discounts(): Promise<DiscountsView>;
  problems(): Promise<Problem[]>;
  switches(): Promise<Switches>;
  lookup(q: LookupQuery): Promise<Lookup>;
  disableDiscount(id: string): Promise<void>;
}

@Injectable({ providedIn: 'root' })
export class SneatAdminApi implements AdminApi {
  private readonly api = inject(SneatApiService);

  private get<T>(path: string, params?: Record<string, string>): Promise<T> {
    const query = params ? '?' + new URLSearchParams(params).toString() : '';
    return firstValueFrom(this.api.get<T>(`askstage/admin/${path}${query}`));
  }

  creators = () => this.get<Creator[]>('creators');
  purchases = () => this.get<PurchaseRow[]>('purchases');
  discounts = () => this.get<DiscountsView>('discounts');
  problems = () => this.get<Problem[]>('problems');
  switches = () => this.get<Switches>('switches');
  lookup = (q: LookupQuery) =>
    this.get<Lookup>(
      'lookup',
      'email' in q
        ? { email: q.email }
        : { platform: q.platform, channelID: q.channelID },
    );
  disableDiscount = async (id: string) => {
    await firstValueFrom(
      this.api.post<unknown>('askstage/admin/disable_discount', { id }),
    );
  };
}

export const ASKSTAGE_ADMIN_API = new InjectionToken<AdminApi>(
  'ASKSTAGE_ADMIN_API',
  { providedIn: 'root', factory: () => inject(SneatAdminApi) },
);

/** The platform admin's email (founder, 2026-11-20); the server decides. */
export const PLATFORM_ADMIN_EMAIL = 'alex@sneat.co';

/** € from cents: "€14.00". */
export function euros(cents: number | undefined): string {
  return '€' + ((cents ?? 0) / 100).toFixed(2);
}
