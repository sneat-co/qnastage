import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

export type FoundingTierID = 'backer' | 'believer' | 'champion';
export type FoundingCurrency = 'EUR' | 'USD';
export type FoundingCampaignStatus = 'draft' | 'active' | 'paused' | 'closed';

export interface PublicTierSummary {
  id: FoundingTierID | string;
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

export interface PublicCampaignSummary {
  campaignId: string;
  offerVersion: string;
  status: FoundingCampaignStatus | string;
  milestoneEurCents: number;
  netProgressEurCents: number;
  milestoneReached: boolean;
  milestoneAchievedAt?: string;
  tiers: PublicTierSummary[];
  raisedEurCents?: number;
  subscribedPlaces?: number;
  totalCapacity?: number;
  tierSubscribed?: Record<string, number>;
}

export interface DirectoryMember {
  membershipId: string;
  campaignId: string;
  tier: FoundingTierID | string;
  displayName: string;
  handle?: string;
  activatedAt: string;
}

export interface DirectoryResponse {
  members: DirectoryMember[];
}

export interface FoundingMembership {
  membershipId: string;
  campaignId: string;
  offerVersion: string;
  tier: FoundingTierID | string;
  discountBp: number;
  status: string;
  currency: FoundingCurrency | string;
  payingSpaceId?: string;
  qualifyingContributionMinor: number;
  eurEquivalentCents: number;
  directoryOptIn?: boolean;
  displayName?: string;
  channelHandle?: string;
  activatedAt: string;
  terminatedAt?: string;
  terminatedReason?: string;
}

export interface FoundingTerminatedRef {
  terminatedAt: string;
  reason: string;
  blockRejoin?: boolean;
}

export interface FoundingMeResponse {
  foundingSpaceId?: string;
  membership?: FoundingMembership;
  balanceMinor: number;
  currency?: FoundingCurrency | string;
  terminated?: Record<string, FoundingTerminatedRef>;
}

export interface FoundingCombinedPlan {
  offerVersion: 'solo-v1' | 'studio-v1';
  plan: string;
}

export interface FoundingCheckoutRequest {
  spaceId: string;
  payingSpaceId?: string;
  campaignId: string;
  tier: FoundingTierID;
  billingCountry: string;
  currency?: FoundingCurrency;
  upgrade?: boolean;
  successUrl: string;
  cancelUrl: string;
  combinedPlan?: FoundingCombinedPlan;
}

export interface FoundingCheckoutResponse {
  order: {
    orderId: string;
    tier: string;
    status: string;
    amountMinor: number;
    currency: string;
  };
  checkoutSessionId?: string;
  checkoutUrl?: string;
}

export interface FoundingTransferRequest {
  fromSpaceId: string;
  toSpaceId: string;
}

export interface FoundingDirectoryOptInRequest {
  spaceId: string;
  optIn: boolean;
  displayName: string;
  channelHandle: string;
}

export interface FoundingRefundRequest {
  payingSpaceId: string;
  entitleSpaceId: string;
  currency: FoundingCurrency | string;
  amountMinor: number;
  foundingConsent: boolean;
  foundingReason: string;
  requestId: string;
}

export interface FoundingRefundResponse {
  actionId: string;
  outcome: string;
}

export interface FoundingApi {
  status(campaignId?: string): Promise<PublicCampaignSummary>;
  directory(): Promise<DirectoryResponse>;
  me(spaceId?: string): Promise<FoundingMeResponse>;
  checkout(req: FoundingCheckoutRequest): Promise<FoundingCheckoutResponse>;
  transfer(req: FoundingTransferRequest): Promise<{ transferred: boolean }>;
  directoryOptIn(req: FoundingDirectoryOptInRequest): Promise<{ optIn: boolean }>;
  refund(req: FoundingRefundRequest): Promise<FoundingRefundResponse>;
}

@Injectable({ providedIn: 'root' })
export class SneatFoundingApi implements FoundingApi {
  private readonly api = inject(SneatApiService);

  status = (campaignId = 'founding-v1') =>
    firstValueFrom(
      this.api.getAsAnonymous<PublicCampaignSummary>(
        `qnastage/founding/status?campaignId=${encodeURIComponent(campaignId)}`,
      ),
    );

  directory = () =>
    firstValueFrom(
      this.api.getAsAnonymous<DirectoryResponse>('qnastage/founding/directory'),
    );

  me = (spaceId?: string) => {
    const query = spaceId ? `?space=${encodeURIComponent(spaceId)}` : '';
    return firstValueFrom(
      this.api.get<FoundingMeResponse>(`qnastage/founding/me${query}`),
    );
  };

  checkout = (req: FoundingCheckoutRequest) =>
    firstValueFrom(
      this.api.post<FoundingCheckoutResponse>('qnastage/founding/checkout', req),
    );

  transfer = (req: FoundingTransferRequest) =>
    firstValueFrom(
      this.api.post<{ transferred: boolean }>('qnastage/founding/transfer', req),
    );

  directoryOptIn = (req: FoundingDirectoryOptInRequest) =>
    firstValueFrom(
      this.api.post<{ optIn: boolean }>(
        'qnastage/founding/directory_opt_in',
        req,
      ),
    );

  refund = (req: FoundingRefundRequest) =>
    firstValueFrom(
      this.api.post<FoundingRefundResponse>('qnastage/founding/refund', req),
    );
}

export const QNASTAGE_FOUNDING_API = new InjectionToken<FoundingApi>(
  'QNASTAGE_FOUNDING_API',
  { providedIn: 'root', factory: () => inject(SneatFoundingApi) },
);

export const QNASTAGE_FOUNDING_REDIRECT = new InjectionToken<
  (url: string) => void
>('QNASTAGE_FOUNDING_REDIRECT', {
  providedIn: 'root',
  factory: () => (url: string) => {
    window.location.assign(url);
  },
});

/** Formats an integer minor-unit amount (cents) for EUR or USD display. */
export function formatMinor(
  minor: number,
  currency: FoundingCurrency | string = 'EUR',
): string {
  const symbol = currency === 'USD' ? '$' : '€';
  const major = (minor / 100).toFixed(2);
  return `${symbol}${major.endsWith('.00') ? major.slice(0, -3) : major}`;
}
