// What a viewer typed or tapped in this tab belongs to that viewer only
// (#12 review 1): on a sign-out, or a switch to another account, the kept
// question, the drafts and the Subscribe taps of every show are forgotten.

import {
  type EnvironmentProviders,
  inject,
  Injectable,
  provideEnvironmentInitializer,
} from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';
import type { TabDraftStore } from '../preshow/preshow';
import { ASKSTAGE_TAB_DRAFTS } from '../preshow/preshow-source';
import { ASKSTAGE_AUDIENCE_VIEWER } from './audience-source';
import {
  clearPendingSubmit,
  clearSignInFor,
  type SignInAction,
  takeAnySignInFor,
} from './pending-submit';

export function forgetViewerDrafts(drafts: TabDraftStore): void {
  clearPendingSubmit();
  clearSignInFor();
  drafts.clearAll();
}

/**
 * Watches the viewer app-wide (#12 review rounds 1–4):
 * - a sign-out or a switch to another account forgets everything kept;
 * - the moment of a sign-in (signed out → signed in) takes the note left by
 *   the Submit or Subscribe that started it, on any route, so the note is
 *   used once, then and only then (round 4, item 2);
 * - the show page claims that action only if it is the show the note names
 *   and the app went straight back to it: any other page in between drops it,
 *   so a later visit to the show never runs it by itself.
 * Signed out → signed in keeps the draft text (sign-in at Submit).
 */
@Injectable({ providedIn: 'root' })
export class AskstageSignInWatch {
  private readonly drafts = inject(ASKSTAGE_TAB_DRAFTS);
  private held?: { readonly code: string; readonly action: SignInAction };
  private last?: string;

  constructor() {
    inject(ASKSTAGE_AUDIENCE_VIEWER).userID.subscribe((user) => {
      if (this.last && this.last !== user) {
        this.held = undefined;
        forgetViewerDrafts(this.drafts);
      } else if (!this.last && user) {
        this.held = takeAnySignInFor();
      }
      this.last = user;
    });
    inject(Router, { optional: true })
      ?.events.pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe((e) => {
        const path = (e as NavigationEnd).urlAfterRedirects
          .split(/[?#]/)[0]
          .replace(/\/+$/, '');
        // The sign-in pages are on the way back; anything else is a detour.
        if (
          this.held &&
          path !== `/${this.held.code}` &&
          !path.startsWith('/login')
        )
          this.held = undefined;
      });
  }

  /** The action that started the sign-in just completed, for show `code`; once. */
  claim(code: string): SignInAction | undefined {
    const h = this.held;
    this.held = undefined;
    return h?.code === code ? h.action : undefined;
  }
}

export function provideViewerDraftsGuard(): EnvironmentProviders {
  return provideEnvironmentInitializer(() => {
    inject(AskstageSignInWatch);
  });
}
