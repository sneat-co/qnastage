import { describe, expect, it, vi } from 'vitest';
import type { CreateShowBody } from './planning-api';
import {
  type AmastageReferralConfig,
  captureAmastageReferral,
  createShowReferralBody,
  type ReferralObservation,
  withDiscountReferrals,
} from './referral-client';

const landing = 'https://amastage.example/approved-referral';
const firstRequest = 'first-show-request-001';
const at = '2026-11-16T20:00:00.000Z';
const code = (index: number) => `mi_${String(index).padStart(32, '0')}`;
const knownCodes = Array.from({ length: 12 }, (_, index) => code(index));
const createBody: CreateShowBody = {
  spaceID: 'space1',
  requestID: firstRequest,
  title: 'Studio tour',
  settings: { callerSeconds: 120, counters: 10 },
};

function fixture(answers: readonly ReferralObservation[] = []) {
  const store = {
    isReferralCode: (value: unknown): value is string =>
      typeof value === 'string' && knownCodes.includes(value),
    captureReferralFromUrl: vi.fn(() => true),
    readReferralCodes: vi.fn(() => answers),
  };
  const config = {
    serverAcceptsReferralCodes: true,
    landing: new URL(landing),
    isFirstNewShowRequest: vi.fn((id: string) => id === firstRequest),
    store,
  } satisfies AmastageReferralConfig;
  return { config, store };
}

describe('AMAStage referral landing adapter', () => {
  it('requires explicit compatible-server configuration for capture', () => {
    const url = `${landing}?ref=${code(0)}&src=email`;
    const { config, store } = fixture();
    expect(captureAmastageReferral(url)).toBe(false);
    expect(
      captureAmastageReferral(url, {
        ...config,
        serverAcceptsReferralCodes: false,
      }),
    ).toBe(false);
    expect(store.captureReferralFromUrl).not.toHaveBeenCalled();
    expect(captureAmastageReferral(url, config)).toBe(true);
    expect(store.captureReferralFromUrl).toHaveBeenCalledExactlyOnceWith(
      new URL(url),
    );
  });

  it.each([
    `${landing}?ref=${code(0)}&invite=join-code`,
    `${landing}?ref=${code(0)}&%70in=1234`,
    `${landing}?ref=${code(0)}&PIN=1234`,
    `${landing}?ref=${code(0)}&pin`,
    `${landing}?ref=${code(0)}&%72ef=${code(1)}`,
    `${landing}?ref=${code(0)}&src=email&src=other`,
    `${landing}?ref=${code(0)}&src=pin%3D1234`,
    `${landing}?ref=${code(0)}#?pin=1234`,
    `${landing}?ref=${code(0)}&src=%XX`,
    `${landing}?ref=${code(0)}%0A`,
    `${landing}?ref=${code(0)}%26pin%3D1234`,
    `${landing}?ref=1234`,
    `${landing}?src=email`,
    `https://other.example/approved-referral?ref=${code(0)}`,
    `https://amastage.example/join?ref=${code(0)}`,
    `https://member:1234@amastage.example/approved-referral?ref=${code(0)}`,
    `http://amastage.example/approved-referral?ref=${code(0)}`,
    'not an absolute URL',
  ])('rejects an unsafe or ambiguous landing URL: %s', (url) => {
    const { config, store } = fixture();
    expect(captureAmastageReferral(url, config)).toBe(false);
    expect(store.captureReferralFromUrl).not.toHaveBeenCalled();
  });

  it('ignores unavailable capture storage', () => {
    const { config, store } = fixture();
    store.captureReferralFromUrl.mockImplementationOnce(() => {
      throw new Error('unavailable');
    });
    expect(captureAmastageReferral(`${landing}?ref=${code(0)}`, config)).toBe(
      false,
    );
  });
});

describe('AMAStage first New show referral body', () => {
  it('preserves the original request without affirmative compatible server and first-show eligibility', () => {
    const { config, store } = fixture([{ code: code(0), at }]);
    const laterShow = { ...createBody, requestID: 'later-show-request-001' };
    expect(createShowReferralBody(createBody, null)).toBe(createBody);
    expect(
      createShowReferralBody(createBody, {
        ...config,
        serverAcceptsReferralCodes: false,
      }),
    ).toBe(createBody);
    expect(config.isFirstNewShowRequest).not.toHaveBeenCalled();
    expect(createShowReferralBody(laterShow, config)).toBe(laterShow);
    expect(config.isFirstNewShowRequest).toHaveBeenCalledExactlyOnceWith(
      laterShow.requestID,
    );
    expect(store.readReferralCodes).not.toHaveBeenCalled();
  });

  it('attaches at most ten observations to the authorized request with their device order intact', () => {
    const stored = knownCodes.map((publicCode) => ({
      code: publicCode,
      at,
      source: 'email',
    }));
    const { config } = fixture(stored);
    expect(createShowReferralBody(createBody, config)).toEqual({
      ...createBody,
      referralCodes: stored.slice(2),
    });
  });

  it('drops injected request fields and excludes credential-bearing or malformed replay entries', () => {
    const spoofed = {
      ...createBody,
      referralCodes: [{ code: code(3), at, pin: '1234' }],
    };
    expect(createShowReferralBody(spoofed, null)).toEqual(createBody);

    const stored = [
      { code: code(0), at, pin: '1234' },
      { code: code(1), at, invite: 'join-code' },
      { code: '1234', at },
      { code: code(2), at: 'not a date' },
      { code: code(3), at, source: 'pin=1234' },
      { code: code(4), at, source: 'email' },
    ];
    const { config } = fixture(stored);
    expect(createShowReferralBody(spoofed, config)).toEqual({
      ...createBody,
      referralCodes: [
        { code: code(3), at },
        { code: code(4), at, source: 'email' },
      ],
    });
  });

  it('preserves the old body when the reader or eligibility check is unavailable', () => {
    const { config, store } = fixture();
    expect(createShowReferralBody(createBody, config)).toBe(createBody);
    store.readReferralCodes.mockImplementationOnce(() => {
      throw new Error('unavailable');
    });
    expect(createShowReferralBody(createBody, config)).toBe(createBody);
    config.isFirstNewShowRequest.mockImplementationOnce(() => {
      throw new Error('unavailable');
    });
    expect(createShowReferralBody(createBody, config)).toBe(createBody);
  });
});

describe('withDiscountReferrals', () => {
  const voucher = { code: 'V7K2QX9MPA', at };
  const discountCode = { code: 'ASK7QX2P', at };

  it('adds held discount IDs to an eligible first request, newest kept', () => {
    const { config } = fixture();
    const older = Array.from({ length: 10 }, (_, i) => ({ code: code(i), at }));
    const body = { ...createBody, referralCodes: [...older, { ...voucher }] };
    const out = withDiscountReferrals(body, [voucher, discountCode], config);
    expect(out.referralCodes).toHaveLength(10);
    expect(out.referralCodes?.slice(-2)).toEqual([voucher, discountCode]);
    expect(
      out.referralCodes?.filter((c) => c.code === voucher.code),
    ).toHaveLength(1);
    expect(withDiscountReferrals(createBody, [voucher], config)).toEqual({
      ...createBody,
      referralCodes: [voucher],
    });
  });

  it('forwards nothing without the referral contract or eligibility', () => {
    const { config } = fixture();
    expect(withDiscountReferrals(createBody, [], config)).toBe(createBody);
    expect(withDiscountReferrals(createBody, [voucher], null)).toBe(createBody);
    expect(
      withDiscountReferrals(createBody, [voucher], {
        ...config,
        serverAcceptsReferralCodes: false,
      }),
    ).toBe(createBody);
    expect(
      withDiscountReferrals(createBody, [voucher], {
        ...config,
        accountRecordingEnabled: true,
      }),
    ).toBe(createBody);
    const later = { ...createBody, requestID: 'a-later-request-0001' };
    expect(withDiscountReferrals(later, [voucher], config)).toBe(later);
    expect(
      withDiscountReferrals(createBody, [voucher], {
        ...config,
        isFirstNewShowRequest: () => {
          throw new Error('unavailable');
        },
      }),
    ).toBe(createBody);
  });
});
