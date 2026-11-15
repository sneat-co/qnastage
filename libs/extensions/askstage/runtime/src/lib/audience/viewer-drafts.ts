// What a viewer typed or tapped in this tab belongs to that viewer only
// (#12 review 1): on a sign-out, or a switch to another account, the kept
// question, the drafts and the Subscribe taps of every show are forgotten.

import {
  type EnvironmentProviders,
  inject,
  provideEnvironmentInitializer,
} from '@angular/core';
import type { TabDraftStore } from '../preshow/preshow';
import { ASKSTAGE_TAB_DRAFTS } from '../preshow/preshow-source';
import { ASKSTAGE_AUDIENCE_VIEWER } from './audience-source';
import { clearPendingSubmit, clearSignInFor } from './pending-submit';

export function forgetViewerDrafts(drafts: TabDraftStore): void {
  clearPendingSubmit();
  clearSignInFor();
  drafts.clearAll();
}

/**
 * Watches the viewer app-wide, so a sign-out on any page (the side menu on
 * /my, another show) also forgets: signed in as A, then signed out or signed
 * in as B. Signed out → signed in keeps the draft (sign-in at Submit).
 */
export function provideViewerDraftsGuard(): EnvironmentProviders {
  return provideEnvironmentInitializer(() => {
    const drafts = inject(ASKSTAGE_TAB_DRAFTS);
    let last: string | undefined;
    inject(ASKSTAGE_AUDIENCE_VIEWER).userID.subscribe((user) => {
      if (last && last !== user) forgetViewerDrafts(drafts);
      last = user;
    });
  });
}
