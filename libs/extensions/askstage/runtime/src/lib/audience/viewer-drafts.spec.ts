import { EnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { BehaviorSubject, of } from 'rxjs';
import { afterEach, describe, expect, it } from 'vitest';
import { TabDraftStore } from '../preshow/preshow';
import { ASKSTAGE_TAB_DRAFTS } from '../preshow/preshow-source';
import { ASKSTAGE_AUDIENCE_VIEWER } from './audience-source';
import { PENDING_SUBMIT_KEY } from './pending-submit';
import { provideViewerDraftsGuard } from './viewer-drafts';

class MemoryStorage {
  readonly m = new Map<string, string>();
  get length() {
    return this.m.size;
  }
  key(i: number) {
    return [...this.m.keys()][i] ?? null;
  }
  getItem(k: string) {
    return this.m.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

afterEach(() => {
  TestBed.resetTestingModule();
  sessionStorage.clear();
});

describe('#12 review 1: a viewer’s kept state is theirs only', () => {
  it('clearAll forgets drafts and taps of every show, also ones written by an earlier page', () => {
    const tab = new MemoryStorage();
    tab.setItem('askstage.draft.bcdfgh', '{"text":"x","name":"y"}');
    tab.setItem('other.app.key', 'keep');
    const d = new TabDraftStore(tab);
    d.saveDraft('k7f2xm', { text: 'a', name: 'b' });
    expect(d.saveSubscribeIntent('k7f2xm', { requestID: 'r' })).toBe(true);
    d.clearAll();
    expect(d.draft('k7f2xm')).toBeUndefined();
    expect(d.draft('bcdfgh')).toBeUndefined();
    expect(d.subscribeIntent('k7f2xm')).toBeUndefined();
    expect(tab.getItem('other.app.key')).toBe('keep');
  });

  it('#12 review 3: saveSubscribeIntent reports a tap it could not keep', () => {
    const blocked = new TabDraftStore({
      getItem: () => null,
      setItem: () => {
        throw new Error('blocked');
      },
      removeItem: () => undefined,
    });
    expect(blocked.saveSubscribeIntent('k7f2xm', { requestID: 'r' })).toBe(
      false,
    );
  });

  it('the app-wide guard forgets on a sign-out or a switch, never on a sign-in', () => {
    const user = new BehaviorSubject<string | undefined>(undefined);
    const drafts = new TabDraftStore(new MemoryStorage());
    TestBed.configureTestingModule({
      providers: [
        provideViewerDraftsGuard(),
        { provide: ASKSTAGE_TAB_DRAFTS, useValue: drafts },
        {
          provide: ASKSTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(false), userID: user, displayName: of('') },
        },
      ],
    });
    TestBed.inject(EnvironmentInjector);
    drafts.saveDraft('k7f2xm', { text: 'typed signed out', name: '' });
    user.next('u1'); // sign-in keeps it (sign-in at Submit)
    expect(drafts.draft('k7f2xm')?.text).toBe('typed signed out');
    sessionStorage.setItem(PENDING_SUBMIT_KEY, '{}');
    user.next('u2'); // switch
    expect(drafts.draft('k7f2xm')).toBeUndefined();
    expect(sessionStorage.getItem(PENDING_SUBMIT_KEY)).toBeNull();
    drafts.saveDraft('k7f2xm', { text: 'u2', name: '' });
    user.next(undefined); // sign-out
    expect(drafts.draft('k7f2xm')).toBeUndefined();
  });

  it('round 3 item 5: another viewer’s draft is deleted once the viewer is known, kept while unknown', () => {
    const d = new TabDraftStore(new MemoryStorage());
    d.saveDraft('k7f2xm', { text: 'u1 text', name: 'n', uid: 'u1' });
    expect(d.draft('k7f2xm', undefined)).toBeUndefined(); // unknown: hidden, kept
    expect(d.draft('k7f2xm', 'u1')?.text).toBe('u1 text');
    expect(d.draft('k7f2xm', 'u2')).toBeUndefined(); // known other: deleted
    expect(d.draft('k7f2xm', 'u1')).toBeUndefined();
  });

  it('round 4 item 2: the note is used up at the sign-in, on any route; a detour drops it', async () => {
    const { Component } = await import('@angular/core');
    const { provideRouter, Router } = await import('@angular/router');
    const { noteSignInFor, SIGN_IN_FOR_KEY } = await import('./pending-submit');
    const { AskstageSignInWatch } = await import('./viewer-drafts');
    @Component({ template: '' })
    class Blank {}
    const run = async (route: string[]) => {
      TestBed.resetTestingModule();
      const user = new BehaviorSubject<string | undefined>(undefined);
      TestBed.configureTestingModule({
        providers: [
          provideRouter([{ path: '**', component: Blank }]),
          provideViewerDraftsGuard(),
          {
            provide: ASKSTAGE_TAB_DRAFTS,
            useValue: new TabDraftStore(new MemoryStorage()),
          },
          {
            provide: ASKSTAGE_AUDIENCE_VIEWER,
            useValue: {
              signedIn: of(false),
              userID: user,
              displayName: of(''),
            },
          },
        ],
      });
      TestBed.inject(EnvironmentInjector);
      noteSignInFor('k7f2xm', 'submit');
      user.next('u1'); // the sign-in completes, wherever the app is
      expect(sessionStorage.getItem(SIGN_IN_FOR_KEY)).toBeNull();
      const router = TestBed.inject(Router);
      for (const r of route) await router.navigateByUrl(r);
      return TestBed.inject(AskstageSignInWatch).claim('k7f2xm');
    };
    // Straight back to the show (through the sign-in page): it runs, once.
    expect(await run(['/login', '/k7f2xm'])).toBe('submit');
    // Signed in on /my, the show visited later: it never runs by itself.
    expect(await run(['/my', '/k7f2xm'])).toBeUndefined();
    expect(await run(['/host/k7f2xm'])).toBeUndefined();
  });
});
