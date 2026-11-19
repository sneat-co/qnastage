import { DOCUMENT } from '@angular/common';
import { PLATFORM_ID } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  readReferralCodes,
  REFERRAL_CODES_STORAGE_KEY,
} from '@sneat/auth-core';
import { ASKSTAGE_REFERRAL_CONFIG } from '@sneat/extension-askstage';
import { afterEach, describe, expect, it } from 'vitest';
import { provideReferralCapture } from './referral-capture';

const landing = new URL('https://askstage.test/app');
const first = 'mi_' + 'a'.repeat(32);
const second = 'mi_' + 'b'.repeat(32);

function visit(
  href: string,
  serverAcceptsReferralCodes = true,
  platform = 'browser',
  navigation: NavigationTimingType = 'navigate',
) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      {
        provide: DOCUMENT,
        useValue: {
          location: { href },
          defaultView: {
            performance: { getEntriesByType: () => [{ type: navigation }] },
          },
        },
      },
      { provide: PLATFORM_ID, useValue: platform },
      provideReferralCapture({
        landing,
        serverAcceptsReferralCodes,
        isFirstNewShowRequest: () => false,
      }),
    ],
  });
  return TestBed.inject(ASKSTAGE_REFERRAL_CONFIG);
}

afterEach(() => {
  TestBed.resetTestingModule();
  localStorage.removeItem(REFERRAL_CODES_STORAGE_KEY);
});

describe('AskStage referral capture on application startup', () => {
  it('preserves ordered public observations across another app visit and an auth return', () => {
    visit(landing.href + '?ref=' + first + '&src=podcast');
    visit(landing.href + '?ref=' + second + '&src=video');
    const original = readReferralCodes();
    visit(
      landing.href + '?ref=' + first + '&src=podcast',
      true,
      'browser',
      'reload',
    );
    visit(
      landing.href + '?ref=' + first + '&src=podcast',
      true,
      'browser',
      'back_forward',
    );
    expect(readReferralCodes()).toEqual(original);
    const config = visit('https://askstage.test/login');
    expect(
      readReferralCodes().map(({ code, source }) => ({ code, source })),
    ).toEqual([
      { code: first, source: 'podcast' },
      { code: second, source: 'video' },
    ]);
    expect(config.isFirstNewShowRequest('request')).toBe(false);
    visit(landing.href + '?ref=' + first + '&src=event');
    expect(readReferralCodes().map(({ code }) => code)).toEqual([
      second,
      first,
    ]);
  });

  it('ignores foreign landings, private query fields, disabled capture and server rendering', () => {
    const ref = '?ref=' + first;
    visit('https://foreign.test/app' + ref);
    visit(landing.href + ref + '&PIN=private');
    visit(landing.href + ref, false);
    visit(landing.href + ref, true, 'server');
    expect(readReferralCodes()).toEqual([]);
  });
});
