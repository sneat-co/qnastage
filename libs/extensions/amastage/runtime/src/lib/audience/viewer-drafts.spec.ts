import { EnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { BehaviorSubject, of } from 'rxjs';
import { afterEach, describe, expect, it } from 'vitest';
import { TabDraftStore } from '../preshow/preshow';
import { AMASTAGE_TAB_DRAFTS } from '../preshow/preshow-source';
import { AMASTAGE_AUDIENCE_VIEWER } from './audience-source';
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
  it('clearAll forgets drafts of every show, also ones written by an earlier page', () => {
    const tab = new MemoryStorage();
    tab.setItem('amastage.draft.bcdfgh', '{"text":"x","name":"y"}');
    tab.setItem('other.app.key', 'keep');
    const d = new TabDraftStore(tab);
    d.saveDraft('k7f2xm', { text: 'a', name: 'b' });
    d.clearAll();
    expect(d.draft('k7f2xm')).toBeUndefined();
    expect(d.draft('bcdfgh')).toBeUndefined();
    expect(tab.getItem('other.app.key')).toBe('keep');
  });

  it('the app-wide guard forgets on a sign-out or a switch, never on a sign-in', () => {
    const user = new BehaviorSubject<string | undefined>(undefined);
    const drafts = new TabDraftStore(new MemoryStorage());
    TestBed.configureTestingModule({
      providers: [
        provideViewerDraftsGuard(),
        { provide: AMASTAGE_TAB_DRAFTS, useValue: drafts },
        {
          provide: AMASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(false), userID: user, displayName: of('') },
        },
      ],
    });
    TestBed.inject(EnvironmentInjector);
    drafts.saveDraft('k7f2xm', { text: 'typed signed out', name: '' });
    user.next('u1'); // sign-in keeps it (sign-in at Submit)
    expect(drafts.draft('k7f2xm')?.text).toBe('typed signed out');
    user.next('u2'); // switch
    expect(drafts.draft('k7f2xm')).toBeUndefined();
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
});
