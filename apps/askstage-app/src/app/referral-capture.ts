import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import {
  inject,
  makeEnvironmentProviders,
  PLATFORM_ID,
  provideEnvironmentInitializer,
} from '@angular/core';
import {
  captureReferralFromUrl,
  isReferralCode,
  readReferralCodes,
} from '@sneat/auth-core';
import {
  ASKSTAGE_REFERRAL_CONFIG,
  type AskstageReferralConfig,
  captureAskstageReferral,
} from '@sneat/extension-askstage';

/** An explicitly configured landing captures the original URL before auth redirects. */
export function provideReferralCapture(
  policy: Omit<AskstageReferralConfig, 'store'>,
) {
  const config: AskstageReferralConfig = {
    ...policy,
    store: { captureReferralFromUrl, isReferralCode, readReferralCodes },
  };
  return makeEnvironmentProviders([
    { provide: ASKSTAGE_REFERRAL_CONFIG, useValue: config },
    provideEnvironmentInitializer(() => {
      if (!isPlatformBrowser(inject(PLATFORM_ID))) return;
      const doc = inject(DOCUMENT);
      const navigation = doc.defaultView?.performance?.getEntriesByType?.(
        'navigation',
      )[0] as PerformanceNavigationTiming | undefined;
      // Refresh and history traversal preserve the order of previously opened links.
      if (navigation?.type === 'navigate') {
        captureAskstageReferral(doc.location.href, config);
      }
    }),
  ]);
}
