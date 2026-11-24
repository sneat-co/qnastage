// What a viewer typed or tapped in this tab belongs to that viewer only
// (#12 review): on a sign-out, or a switch to another account, the drafts
// and the Subscribe taps of every show are forgotten. Nothing kept ever runs
// by itself after a sign-in (round 5): the draft comes back for one tap.

import {
  type EnvironmentProviders,
  inject,
  provideEnvironmentInitializer,
} from '@angular/core';
import type { TabDraftStore } from '../preshow/preshow';
import { AMASTAGE_TAB_DRAFTS } from '../preshow/preshow-source';
import { AMASTAGE_AUDIENCE_VIEWER } from './audience-source';

export function forgetViewerDrafts(drafts: TabDraftStore): void {
  drafts.clearAll();
}

/**
 * Watches the viewer app-wide, so a sign-out on any page (the side menu on
 * /my, another show) also forgets: signed in as A, then signed out or signed
 * in as B. Signed out → signed in keeps the draft (sign-in at Submit).
 */
export function provideViewerDraftsGuard(): EnvironmentProviders {
  return provideEnvironmentInitializer(() => {
    const drafts = inject(AMASTAGE_TAB_DRAFTS);
    let last: string | undefined;
    inject(AMASTAGE_AUDIENCE_VIEWER).userID.subscribe((user) => {
      if (last && last !== user) forgetViewerDrafts(drafts);
      last = user;
    });
  });
}
