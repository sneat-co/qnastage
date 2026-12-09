import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

// The platform admin's reads (backend/api4qnastage/admin.go). The server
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
  privatePackOffers?: boolean;
}

/** A free-show code (section 2). */
export interface FreeShowsCode {
  id: string;
  targetKind: 'email' | 'youtube' | 'twitch' | '';
  target: string;
  units: number;
  band: string;
  status: 'pending' | 'accepted' | 'revoked' | 'expired';
  createdAt: string;
  expires: string;
  claimedBy?: string;
  claimEmail?: string;
  claimedAt?: string;
}

/** Section 2's form: an email, or a YouTube or Twitch channel ID. */
export type CreateFreeShowsRequest = { units: number; band: string } & (
  { email: string } | { platform: 'youtube' | 'twitch'; channelID: string }
);

export const privatePackPlans = [
  { id: 'pack1', label: 'Single show' },
  { id: 'pack5', label: '5-show pack' },
  { id: 'pack10', label: '10-show pack' },
] as const;

export type PrivatePackPlan = (typeof privatePackPlans)[number]['id'];

export interface AssignPrivatePackOffer {
  email: string;
  userID: string;
  plan: PrivatePackPlan;
  paidMinor: number;
  requestID: string;
}

export interface PrivatePackOffer {
  id: string;
  plan: PrivatePackPlan;
  paidMinor: number;
}

export type LookupQuery = { email: string } | ChannelRef;

export interface AdminFoundingTier {
  id: string;
  name: string;
  contributionCentsEur: number;
  contributionCentsUsd: number;
  discountBp: number;
  allocated: number;
  sold: number;
  reserved: number;
  remaining: number;
  soldOut: boolean;
}

export interface AdminFoundingSummary {
  campaignId: string;
  offerVersion: string;
  status: 'draft' | 'active' | 'paused' | 'closed' | string;
  milestoneEurCents: number;
  netProgressEurCents: number;
  milestoneReached: boolean;
  milestoneAchievedAt?: string;
  tiers: AdminFoundingTier[];
}

export interface ReleaseFoundingAllocationRequest {
  campaignId: string;
  tier: 'backer' | 'believer' | 'champion';
  additionalPlaces: number;
}

export interface ReleaseFoundingAllocationResponse {
  campaignId: string;
  tier: string;
  allocated: number;
  sold: number;
  reserved: number;
}

export interface SetFoundingStatusRequest {
  campaignId: string;
  status: 'draft' | 'active' | 'paused' | 'closed';
}

export interface FoundingOOBProposeRequest {
  entitleSpaceId: string;
  proposalId: string;
  paymentIntentId: string;
  amountMinor: number;
  currency: 'EUR' | 'USD';
  reason: string;
  reference: string;
  refusedRequestId?: string;
}

export interface FoundingOOBApproveRequest {
  entitleSpaceId: string;
  paymentIntentId: string;
  proposalId: string;
  requestId: string;
}

export interface AdminApi {
  creators(): Promise<Creator[]>;
  purchases(): Promise<PurchaseRow[]>;
  discounts(): Promise<DiscountsView>;
  problems(): Promise<Problem[]>;
  switches(): Promise<Switches>;
  lookup(q: LookupQuery): Promise<Lookup>;
  disableDiscount(id: string): Promise<void>;
  freeShows(): Promise<FreeShowsCode[]>;
  createFreeShows(req: CreateFreeShowsRequest): Promise<FreeShowsCode>;
  revokeFreeShows(id: string): Promise<void>;
  assignPrivatePackOffer(
    req: AssignPrivatePackOffer,
  ): Promise<PrivatePackOffer>;
  foundingStatus?(campaignId?: string): Promise<AdminFoundingSummary>;
  releaseFoundingAllocation?(
    req: ReleaseFoundingAllocationRequest,
  ): Promise<ReleaseFoundingAllocationResponse>;
  setFoundingStatus?(
    req: SetFoundingStatusRequest,
  ): Promise<{ campaignId: string; status: string }>;
  proposeFoundingOOBRefund?(req: FoundingOOBProposeRequest): Promise<unknown>;
  approveFoundingOOBRefund?(
    req: FoundingOOBApproveRequest,
  ): Promise<{ actionId: string; outcome: string }>;
}

@Injectable({ providedIn: 'root' })
export class SneatAdminApi implements AdminApi {
  private readonly api = inject(SneatApiService);

  private get<T>(path: string, params?: Record<string, string>): Promise<T> {
    const query = params ? '?' + new URLSearchParams(params).toString() : '';
    return firstValueFrom(this.api.get<T>(`qnastage/admin/${path}${query}`));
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
      this.api.post<unknown>('qnastage/admin/disable_discount', { id }),
    );
  };
  freeShows = () => this.get<FreeShowsCode[]>('free_shows');
  createFreeShows = (req: CreateFreeShowsRequest) =>
    firstValueFrom(
      this.api.post<FreeShowsCode>('qnastage/admin/create_free_shows', req),
    );
  assignPrivatePackOffer = (req: AssignPrivatePackOffer) =>
    firstValueFrom(
      this.api.post<PrivatePackOffer>('qnastage/admin/assign_pack_offer', req),
    );
  revokeFreeShows = async (id: string) => {
    await firstValueFrom(
      this.api.post<unknown>('qnastage/admin/revoke_free_shows', { id }),
    );
  };
  foundingStatus = (campaignId = 'founding-v1') =>
    this.get<AdminFoundingSummary>('founding', { campaignId });
  releaseFoundingAllocation = (req: ReleaseFoundingAllocationRequest) =>
    firstValueFrom(
      this.api.post<ReleaseFoundingAllocationResponse>(
        'qnastage/admin/founding/release_allocation',
        req,
      ),
    );
  setFoundingStatus = (req: SetFoundingStatusRequest) =>
    firstValueFrom(
      this.api.post<{ campaignId: string; status: string }>(
        'qnastage/admin/founding/set_status',
        req,
      ),
    );
  proposeFoundingOOBRefund = (req: FoundingOOBProposeRequest) =>
    firstValueFrom(
      this.api.post<unknown>('qnastage/admin/founding/oob_propose', req),
    );
  approveFoundingOOBRefund = (req: FoundingOOBApproveRequest) =>
    firstValueFrom(
      this.api.post<{ actionId: string; outcome: string }>(
        'qnastage/admin/founding/oob_approve',
        req,
      ),
    );
}

export const QNASTAGE_ADMIN_API = new InjectionToken<AdminApi>(
  'QNASTAGE_ADMIN_API',
  { providedIn: 'root', factory: () => inject(SneatAdminApi) },
);

/** The platform admin's email (founder, 2026-11-20); the server decides. */
export const PLATFORM_ADMIN_EMAIL = 'alex@sneat.co';

/** € from cents: "€14.00". */
export function euros(cents: number | undefined): string {
  return '€' + ((cents ?? 0) / 100).toFixed(2);
}
