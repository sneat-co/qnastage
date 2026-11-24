import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import {
  inject,
  makeEnvironmentProviders,
  PLATFORM_ID,
  provideEnvironmentInitializer,
  DestroyRef,
} from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { filter, firstValueFrom } from 'rxjs';
import {
  acknowledgeReferralHints,
  claimReferralHints,
  referralOwner,
} from './referral-account-handoff';
import {
  SneatAuthStateService,
  captureReferralFromUrl,
  isReferralCode,
  readReferralCodes,
} from '@sneat/auth-core';
import {
  QNASTAGE_REFERRAL_CONFIG,
  type QnastageReferralConfig,
  captureQnastageReferral,
} from '@sneat/extension-qnastage';

/** An explicitly configured landing captures the original URL before auth redirects. */
export function provideReferralCapture(
  policy: Omit<QnastageReferralConfig, 'store' | 'beforeNewShow'>,
) {
  let beforeNewShow: ((requestID: string) => Promise<void>) | undefined;
  const config: QnastageReferralConfig = {
    beforeNewShow: async (requestID) => {
      await beforeNewShow?.(requestID);
    },
    ...policy,
    store: { captureReferralFromUrl, isReferralCode, readReferralCodes },
  };
  return makeEnvironmentProviders([
    { provide: QNASTAGE_REFERRAL_CONFIG, useValue: config },
    provideEnvironmentInitializer(() => {
      if (!isPlatformBrowser(inject(PLATFORM_ID))) return;
      const doc = inject(DOCUMENT);
      const navigation = doc.defaultView?.performance?.getEntriesByType?.(
        'navigation',
      )[0] as PerformanceNavigationTiming | undefined;
      // Refresh and history traversal preserve the order of previously opened links.
      let landing =
        navigation?.type === 'navigate' ? doc.location.href : undefined;
      const capture = () => {
        if (landing) captureQnastageReferral(landing, config);
        landing = undefined;
      };
      if (config.accountRecordingEnabled !== true) {
        capture();
        return;
      }
      const view = doc.defaultView;
      if (config.serverAcceptsReferralCodes !== true || !view?.navigator?.locks)
        return;
      const locks = view.navigator.locks;
      const lock = 'qnastage.referral-account-handoff';
      const api = inject(SneatApiService);
      const auth = inject(SneatAuthStateService);
      let generation = 0;
      let account: string | undefined;
      let active: { visit: number; promise: Promise<void> } | undefined;
      const flush = async (visit: number) => {
        const uid = account;
        const { owner, codes } = await locks.request(lock, async () => {
          // Lock requests follow auth-event order. A switch while hashing
          // cannot move the first account's outstanding hints to the next one.
          const owner = uid ? await referralOwner(uid) : undefined;
          capture();
          return {
            owner,
            codes: owner ? claimReferralHints(view.localStorage, owner) : [],
          };
        });
        if (!uid || !owner || !codes.length || generation !== visit) return;
        await firstValueFrom(
          api.post<void>('invites/record_referral_codes', {
            productID: 'qnastage',
            expectedUserID: uid,
            codes,
          }),
        );
        await locks.request(lock, () =>
          acknowledgeReferralHints(view.localStorage, owner, codes),
        );
      };
      const sync = () => {
        const visit = generation;
        if (active?.visit === visit) return active.promise;
        const promise = flush(visit).finally(() => {
          if (active?.visit === visit) active = undefined;
        });
        active = { visit, promise };
        return promise;
      };
      const resume = () => {
        void sync().catch(() => undefined);
      };
      beforeNewShow = async (requestID) => {
        if (!account) return;
        const uid = account;
        let first = false;
        try {
          first = config.isFirstNewShowRequest(requestID) === true;
        } catch {
          /* Unavailable device eligibility does not restrict ordinary creation. */
        }
        try {
          await sync();
        } catch (err) {
          if (first) throw err;
        }

        if (account !== uid) throw new Error('Signed-in account changed');
      };
      const subscription = auth.authUser
        .pipe(filter((user) => user !== undefined))
        .subscribe((user) => {
          account = user?.isAnonymous === false ? user.uid : undefined;
          generation++;
          resume();
        });

      view.addEventListener('focus', resume);
      view.addEventListener('online', resume);
      inject(DestroyRef).onDestroy(() => {
        generation++;
        subscription.unsubscribe();
        view.removeEventListener('focus', resume);
        view.removeEventListener('online', resume);
      });
    }),
  ]);
}
