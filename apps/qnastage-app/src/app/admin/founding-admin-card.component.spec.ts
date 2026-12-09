import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  QNASTAGE_ADMIN_API,
  type AdminApi,
  type AdminFoundingSummary,
} from './admin-api';
import { FoundingAdminCardComponent } from './founding-admin-card.component';

const sampleSummary: AdminFoundingSummary = {
  campaignId: 'founding-v1',
  offerVersion: 'v1',
  status: 'active',
  milestoneEurCents: 10000000,
  netProgressEurCents: 3500000,
  milestoneReached: false,
  tiers: [
    {
      id: 'backer',
      name: 'AskStage Backer',
      contributionCentsEur: 25000,
      contributionCentsUsd: 27500,
      discountBp: 2000,
      allocated: 200,
      sold: 20,
      reserved: 2,
      remaining: 178,
      soldOut: false,
    },
  ],
};

function stubAdminApi(): Partial<AdminApi> {
  return {
    foundingStatus: vi.fn(async () => sampleSummary),
    releaseFoundingAllocation: vi.fn(async (req) => ({
      campaignId: req.campaignId,
      tier: req.tier,
      allocated: 200 + req.additionalPlaces,
      sold: 20,
      reserved: 2,
    })),
    setFoundingStatus: vi.fn(async (req) => ({
      campaignId: req.campaignId,
      status: req.status,
    })),
    proposeFoundingOOBRefund: vi.fn(async () => ({ status: 'proposed' })),
    approveFoundingOOBRefund: vi.fn(async () => ({
      actionId: 'act_oob',
      outcome: 'applied',
    })),
  };
}

describe('FoundingAdminCardComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('displays milestone progress and calls manual release and four-eyes OOB approve endpoints', async () => {
    const api = stubAdminApi();
    TestBed.configureTestingModule({
      imports: [FoundingAdminCardComponent],
      providers: [{ provide: QNASTAGE_ADMIN_API, useValue: api }],
    });
    const fixture = TestBed.createComponent(FoundingAdminCardComponent);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(
      host.querySelector('[data-test="admin-founding-progress"]')?.textContent,
    ).toContain('€35000.00');
    expect(
      host.querySelector('[data-test="admin-founding-progress"]')?.textContent,
    ).toContain('€100000.00');

    const releaseBtn = host.querySelector(
      '[data-test="admin-release-submit"]',
    ) as HTMLButtonElement;
    releaseBtn.click();
    await fixture.whenStable();
    expect(api.releaseFoundingAllocation).toHaveBeenCalledWith({
      campaignId: 'founding-v1',
      tier: 'champion',
      additionalPlaces: 25,
    });

    (
      host.querySelector('[data-test="admin-oob-approve-space"]') as HTMLInputElement
    ).value = 'sp-1';
    host
      .querySelector('[data-test="admin-oob-approve-space"]')
      ?.dispatchEvent(new Event('input'));
    (
      host.querySelector('[data-test="admin-oob-approve-pi"]') as HTMLInputElement
    ).value = 'pi_1';
    host
      .querySelector('[data-test="admin-oob-approve-pi"]')
      ?.dispatchEvent(new Event('input'));
    (
      host.querySelector('[data-test="admin-oob-approve-proposal-id"]') as HTMLInputElement
    ).value = 'prop_1';
    host
      .querySelector('[data-test="admin-oob-approve-proposal-id"]')
      ?.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    (
      host.querySelector('[data-test="admin-oob-approve"]') as HTMLButtonElement
    ).click();
    await fixture.whenStable();
    expect(api.approveFoundingOOBRefund).toHaveBeenCalledWith(
      expect.objectContaining({
        entitleSpaceId: 'sp-1',
        paymentIntentId: 'pi_1',
        proposalId: 'prop_1',
      }),
    );
  });
});
