import { rememberReferralCode, clearReferralCodes } from '@sneat/auth-core';
import { describe, expect, it } from 'vitest';
import {
  claimReferralHints,
  acknowledgeReferralHints,
  referralOwner,
} from './referral-account-handoff';

describe('referral handoff shared by browser tabs', () => {
  it('serializes competing claims and a delayed acknowledgement without losing a new genuine visit', async () => {
    localStorage.clear();
    const [a, b] = await Promise.all([
      referralOwner('buyer-a'),
      referralOwner('buyer-b'),
    ]);
    const code = 'mi_' + 'c'.repeat(32),
      at = new Date(Date.now() - 60000);
    rememberReferralCode(code, 'first', at);
    const first = claimReferralHints(localStorage, a);
    // Another tab resumed after the owner was saved but before raw hints were
    // removed, equivalent to a crash between the two storage writes.
    rememberReferralCode(code, 'first', at);
    expect(claimReferralHints(localStorage, b)).toEqual([]);
    rememberReferralCode(code, 'repeat', new Date());
    const repeat = claimReferralHints(localStorage, a);
    acknowledgeReferralHints(localStorage, a, first);
    expect(claimReferralHints(localStorage, a)).toEqual(repeat);
    expect(repeat[0].source).toBe('repeat');
    acknowledgeReferralHints(localStorage, a, repeat);
    expect(localStorage.getItem('amastage.referrals.pending')).toBeNull();
    clearReferralCodes();
  });
});
