import { DOCUMENT, isPlatformBrowser } from '@angular/common';
import {
  inject,
  makeEnvironmentProviders,
  PLATFORM_ID,
  provideEnvironmentInitializer,
  DestroyRef,
} from '@angular/core';
import { SneatApiService } from '@sneat/api';
import {
  catchError,
  distinctUntilChanged,
  EMPTY,
  exhaustMap,
  fromEvent,
  map,
  merge,
  startWith,
  switchMap,
  tap,
} from 'rxjs';
import {
  clearReferralCodes,
  SneatAuthStateService,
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
      if (
        config.serverAcceptsReferralCodes !== true ||
        config.accountRecordingEnabled !== true ||
        !doc.defaultView
      )
        return;
      const api = inject(SneatApiService);
      const auth = inject(SneatAuthStateService);
      const view = doc.defaultView;
      let account: string | undefined;
      const subscription = auth.authUser
        .pipe(
          map((user) => (user?.isAnonymous === false ? user.uid : undefined)),
          distinctUntilChanged(),
          switchMap((uid) => {
            if (account && account !== uid) clearReferralCodes();
            account = uid;
            if (!uid) return EMPTY;
            return merge(
              fromEvent(view, 'online'),
              fromEvent(view, 'focus'),
            ).pipe(
              startWith(null),
              exhaustMap(() => {
                const codes = readReferralCodes();
                if (!codes.length) return EMPTY;
                return api
                  .post<void>('invites/record_referral_codes', {
                    productID: 'askstage',
                    expectedUserID: uid,
                    codes,
                  })
                  .pipe(
                    tap(() => {
                      if (
                        account === uid &&
                        JSON.stringify(readReferralCodes()) ===
                          JSON.stringify(codes)
                      )
                        clearReferralCodes();
                    }),
                    // Device hints survive a lost response. Focus, reconnect or the next
                    // app visit will retry; the server preserves the first recording.
                    catchError(() => EMPTY),
                  );
              }),
            );
          }),
        )
        .subscribe();
      inject(DestroyRef).onDestroy(() => subscription.unsubscribe());
    }),
  ]);
}
