import { TestBed } from '@angular/core/testing';
import { CaptionSource, OwnCaption } from '../captions/caption-source';
import { ActivatedRoute, convertToParamMap, Router } from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { GuestBackstageComponent } from './guest-backstage.component';
import { GuestInviteSource, type GuestInviteView } from './guest-invite-source';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';
import { ASKSTAGE_BROADCAST_CONSENT_SOURCE } from '../call-in/broadcast-consent-source';
import { RoomCallHub } from '../captions/room-call';
import { HttpErrorResponse } from '@angular/common/http';
import { GUEST_STAGE_POLL_MS } from './guest-backstage.component';

function mount(opts: {
  signedIn?: boolean;
  query?: Record<string, string>;
  guest?: boolean;
  view?: GuestInviteView | Error;
  consent?: string;
  /** my_guest_stage answers, in order (the last repeats). */
  stage?: (boolean | Error | HttpErrorResponse)[];
  withdraw?: () => Promise<unknown>;
}) {
  const stages = [...(opts.stage ?? [false])];
  const query = new BehaviorSubject(convertToParamMap(opts.query ?? {}));
  let guest = opts.guest ?? false;
  const source = {
    isGuest: vi.fn(async () => guest),
    myConsent: vi.fn(async () => opts.consent ?? 'absent'),
    view: vi.fn(async () => {
      if (opts.view instanceof Error) throw opts.view;
      return opts.view ?? { status: 'pending' };
    }),
    answer: vi.fn(async (_r: unknown, accept: boolean) => {
      if (accept) guest = true;
      return { status: accept ? 'accepted' : 'declined', mine: true };
    }),
    consent: vi.fn(async () => ({ consent: 'yes' })),
    myStage: vi.fn(async () => {
      const next = stages.length > 1 ? stages.shift() : stages[0];
      if (typeof next !== 'boolean') throw next;
      return next;
    }),
  };
  const consentSource = {
    read: vi.fn(),
    withdraw: vi.fn(
      opts.withdraw ?? (async () => ({ consent: 'withdrawn', cleanup: {} })),
    ),
  };
  const router = {
    url: '/show/rc8zf4?invite=mi_1&pin=p1',
    navigate: vi.fn(async () => true),
    navigateByUrl: vi.fn(async () => true),
  };
  TestBed.configureTestingModule({
    imports: [GuestBackstageComponent],
    providers: [
      { provide: GuestInviteSource, useValue: source },
      { provide: SneatRoomAdmissionSource, useValue: { enter: vi.fn() } },
      { provide: Router, useValue: router },
      { provide: ActivatedRoute, useValue: { queryParamMap: query } },
      // "Your caption" and the in-call rejoin never reach the network.
      {
        provide: OwnCaption,
        useValue: {
          get: () => Promise.reject(new Error('no caption in this spec')),
          forget: () => undefined,
        },
      },
      { provide: CaptionSource, useValue: {} },
      { provide: ASKSTAGE_BROADCAST_CONSENT_SOURCE, useValue: consentSource },
    ],
  });
  const hub = TestBed.inject(RoomCallHub);
  const hold = vi.spyOn(hub, 'holdMediaOff');
  const release = vi.spyOn(hub, 'releaseMedia');
  const fixture = TestBed.createComponent(GuestBackstageComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('signedIn', opts.signedIn ?? true);
  fixture.detectChanges();
  const settle = async () => {
    await vi.advanceTimersByTimeAsync(0);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(0);
    fixture.detectChanges();
  };
  const click = async (name: string) => {
    fixture.nativeElement.querySelector(`[data-test=${name}]`).click();
    await settle();
  };
  const has = (name: string) =>
    !!fixture.nativeElement.querySelector(`[data-test=${name}]`);
  const poll = async () => {
    await vi.advanceTimersByTimeAsync(GUEST_STAGE_POLL_MS);
    fixture.detectChanges();
  };
  return {
    fixture,
    source,
    consentSource,
    router,
    settle,
    click,
    has,
    hub,
    hold,
    release,
    poll,
  };
}
const invite = { invite: 'mi_1', pin: 'p1' };
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent;

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  TestBed.resetTestingModule();
});

describe('guest backstage on the show page', () => {
  it('renders nothing for a plain viewer of the show', async () => {
    const { fixture, settle } = mount({});
    await settle();
    expect(
      fixture.nativeElement.querySelector('[data-test=guest-backstage]'),
    ).toBeNull();
  });

  it('asks a signed-out invitee to sign in and returns to the same link', async () => {
    const { router, settle, click, source } = mount({
      signedIn: false,
      query: invite,
    });
    await settle();
    expect(source.view).not.toHaveBeenCalled();
    await click('guest-sign-in');
    expect(router.navigateByUrl).toHaveBeenCalledWith(
      expect.stringContaining('invite=mi_1'),
    );
  });

  it('accepts, drops the invite query, takes consent, then joins backstage', async () => {
    const { fixture, source, router, settle, click, has } = mount({
      query: invite,
    });
    await settle();
    expect(text(fixture)).toContain('invited you as a guest');
    await click('accept-guest-invite');
    expect(source.answer).toHaveBeenCalledWith(
      { code: 'rc8zf4', inviteID: 'mi_1', pin: 'p1' },
      true,
      expect.anything(),
    );
    expect(router.navigate).toHaveBeenCalledWith(
      [],
      expect.objectContaining({
        queryParams: { invite: null, pin: null },
        replaceUrl: true,
      }),
    );
    expect(has('join-backstage')).toBe(false);
    await click('guest-consent');
    expect(source.consent).toHaveBeenCalledWith(
      'rc8zf4',
      CALLER_BROADCAST_NOTICE.wording,
      expect.anything(),
    );
    expect(has('join-backstage')).toBe(true);
  });

  it('declines without becoming a guest', async () => {
    const { fixture, source, settle, click } = mount({ query: invite });
    await settle();
    await click('decline-guest-invite');
    expect(source.answer).toHaveBeenCalledWith(
      expect.anything(),
      false,
      expect.anything(),
    );
    expect(text(fixture)).toContain('You declined this invite.');
  });

  it('explains a revoked or someone else’s invite', async () => {
    for (const status of ['revoked', 'claimed', 'expired'] as const) {
      const { fixture, settle } = mount({ query: invite, view: { status } });
      await settle();
      expect(text(fixture)).toContain('Ask the host');
      TestBed.resetTestingModule();
    }
  });

  it('shows the server problem for an invalid link', async () => {
    const { fixture, settle } = mount({
      query: invite,
      view: new Error('404'),
    });
    await settle();
    expect(text(fixture)).toContain('not valid');
  });

  it('a returning guest with consent goes straight to Join backstage', async () => {
    const { settle, has, router } = mount({
      guest: true,
      consent: 'yes',
      query: invite,
    });
    await settle();
    expect(has('join-backstage')).toBe(true);
    expect(router.navigate).toHaveBeenCalled(); // the stale invite query is dropped
  });

  it('tells a pending guest that viewers cannot see or hear them backstage', async () => {
    const { fixture, settle } = mount({ query: invite });
    await settle();
    expect(text(fixture)).toContain(
      'viewers cannot see or hear you until the host puts you on stage',
    );
  });
  it('N7: off stage after being on holds camera and mic off until back on', async () => {
    const t = mount({
      guest: true,
      consent: 'yes',
      stage: [false, true, false, false, true],
    });
    await t.settle();
    expect(t.source.myStage).not.toHaveBeenCalled(); // only in the room
    await t.click('join-backstage');
    expect(t.source.myStage).toHaveBeenCalledTimes(1); // backstage: off
    expect(t.hold).not.toHaveBeenCalled(); // never on stage: nothing held
    await t.poll(); // on stage
    expect(t.hub.mediaHeld()).toBe(false);
    await t.poll(); // taken off
    expect(t.hold).toHaveBeenCalledWith('rc8zf4', 'offstage');
    expect(t.hub.mediaHeld()).toBe(true);
    expect(t.has('media-held')).toBe(true);
    expect(text(t.fixture)).toContain('The host took you off stage');
    await t.poll(); // still off: one hold
    expect(t.hold).toHaveBeenCalledTimes(1);
    await t.poll(); // back on stage
    expect(t.hub.mediaHeld()).toBe(false);
    expect(t.has('media-held')).toBe(false);
  });

  it('N7: a failed check waits; a hidden tab skips; leaving stops checks', async () => {
    const t = mount({
      guest: true,
      consent: 'yes',
      stage: [true, new Error('offline'), false],
    });
    await t.settle();
    await t.click('join-backstage');
    await t.poll(); // fails: nothing changes
    expect(t.hub.mediaHeld()).toBe(false);
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    await t.poll();
    expect(t.source.myStage).toHaveBeenCalledTimes(2);
    hidden.mockRestore();
    await t.poll(); // off after on
    expect(t.hub.mediaHeld()).toBe(true);
    t.fixture.nativeElement
      .querySelector('askstage-show-room-panel ion-button')
      .click(); // Back to the show
    t.fixture.detectChanges();
    const calls = t.source.myStage.mock.calls.length;
    await t.poll();
    expect(t.source.myStage).toHaveBeenCalledTimes(calls);
    // closed: the take-off narrowed only that call, so the hold ends with it
    // and never reaches a later room on the same show
    expect(t.hub.mediaHeld()).toBe(false);
    await t.click('join-backstage'); // a fresh call starts unheld
    expect(t.hub.mediaHeld()).toBe(false);
  });

  it('N7: a slow check is never overtaken by the next one', async () => {
    const t = mount({ guest: true, consent: 'yes', stage: [true, false] });
    await t.settle();
    await t.click('join-backstage'); // on stage
    let answer: (v: boolean) => void = () => undefined;
    t.source.myStage.mockImplementationOnce(
      () => new Promise<boolean>((r) => (answer = r)),
    );
    await t.poll(); // asks; no answer yet
    await t.poll(); // still waiting: no second request
    expect(t.source.myStage).toHaveBeenCalledTimes(2);
    answer(false); // taken off
    await t.settle();
    expect(t.hub.mediaHeld()).toBe(true);
    await t.poll(); // the next check runs again
    expect(t.source.myStage).toHaveBeenCalledTimes(3);
  });

  it('N7: a guest the host removed sees why and the room closes', async () => {
    const t = mount({
      guest: true,
      consent: 'yes',
      stage: [new HttpErrorResponse({ status: 403 })],
    });
    await t.settle();
    await t.click('join-backstage');
    await t.settle();
    expect(t.release).toHaveBeenCalledWith('rc8zf4', 'offstage');
    expect(t.has('guest-removed')).toBe(true);
    expect(t.has('join-backstage')).toBe(false);
    expect(
      t.fixture.nativeElement.querySelector('askstage-show-room-panel'),
    ).toBeNull();
  });

  it('N8: withdraw holds media off first, then closes the room once saved', async () => {
    const t = mount({ guest: true, consent: 'yes', stage: [true] });
    await t.settle();
    await t.click('join-backstage');
    let resolve!: (v: unknown) => void;
    t.consentSource.withdraw.mockImplementation(
      () => new Promise((r) => (resolve = r)),
    );
    await t.click('guest-withdraw');
    expect(t.hold).toHaveBeenCalledWith('rc8zf4', 'withdrawal');
    expect(t.hub.mediaHeld()).toBe(true);
    expect(t.consentSource.withdraw).toHaveBeenCalledWith(
      'rc8zf4',
      expect.anything(),
    );
    await t.click('guest-withdraw'); // busy: no second request
    expect(t.consentSource.withdraw).toHaveBeenCalledTimes(1);
    resolve({ consent: 'withdrawn', cleanup: {} });
    await t.settle();
    expect(t.hub.mediaHeld()).toBe(false);
    expect(
      t.fixture.nativeElement.querySelector('askstage-show-room-panel'),
    ).toBeNull();
    expect(t.has('guest-withdrawn')).toBe(true);
    expect(t.has('guest-consent')).toBe(true);
    expect(t.has('join-backstage')).toBe(false);
    // agreeing again is the guest's own choice
    await t.click('guest-consent');
    expect(t.has('guest-withdrawn')).toBe(false);
    expect(t.has('join-backstage')).toBe(true);
  });

  it('N8: a failed withdrawal keeps media off and offers a retry', async () => {
    const t = mount({
      guest: true,
      consent: 'yes',
      withdraw: async () => {
        throw new Error('offline');
      },
    });
    await t.settle();
    await t.click('guest-withdraw'); // from the card, before joining
    expect(t.hub.mediaHeld()).toBe(true);
    expect(t.has('guest-withdraw-problem')).toBe(true);
    expect(text(t.fixture)).toContain('Retry broadcast withdrawal');
    // a malformed answer is not a confirmation either
    t.consentSource.withdraw.mockResolvedValue({ consent: 'yes' });
    await t.click('guest-withdraw');
    expect(t.hub.mediaHeld()).toBe(true);
    expect(t.has('guest-withdraw-problem')).toBe(true);
    t.consentSource.withdraw.mockResolvedValue({ consent: 'absent' });
    await t.click('guest-withdraw');
    expect(t.hub.mediaHeld()).toBe(false);
    expect(t.has('guest-withdraw-problem')).toBe(false);
    expect(t.has('guest-withdrawn')).toBe(true);
  });

  it('N8: a guest without consent is not offered withdrawal', async () => {
    const t = mount({ guest: true, consent: 'absent' });
    await t.settle();
    expect(t.has('guest-withdraw')).toBe(false);
  });

  it('N7: a 404 from my_guest_stage (backend not deployed yet) changes nothing', async () => {
    const t = mount({
      guest: true,
      consent: 'yes',
      stage: [true, new HttpErrorResponse({ status: 404 }), false],
    });
    await t.settle();
    await t.click('join-backstage'); // on stage
    await t.poll(); // 404: not the removal path, the room stays
    expect(t.has('guest-removed')).toBe(false);
    expect(
      t.fixture.nativeElement.querySelector('askstage-show-room-panel'),
    ).not.toBeNull();
    expect(t.hub.mediaHeld()).toBe(false);
    await t.poll(); // checks go on: off after on still holds
    expect(t.hold).toHaveBeenCalledWith('rc8zf4', 'offstage');
  });

  it('N8: withdrawing while held off stage ends with nothing held', async () => {
    const t = mount({ guest: true, consent: 'yes', stage: [true, false] });
    await t.settle();
    await t.click('join-backstage');
    await t.poll(); // taken off stage
    expect(t.hub.mediaHeld()).toBe(true);
    t.release.mockClear(); // the on-stage check already released 'offstage'
    await t.click('guest-withdraw');
    await t.settle();
    expect(t.consentSource.withdraw).toHaveBeenCalledTimes(1);
    expect(t.release).toHaveBeenCalledWith('rc8zf4', 'withdrawal');
    expect(t.release).toHaveBeenCalledWith('rc8zf4', 'offstage');
    expect(t.hub.mediaHeld()).toBe(false);
    expect(
      t.fixture.nativeElement.querySelector('askstage-show-room-panel'),
    ).toBeNull();
  });

  it('N8: a saved withdrawal ends its hold even after leaving the show', async () => {
    const t = mount({ guest: true, consent: 'yes' });
    await t.settle();
    let resolve!: (v: unknown) => void;
    t.consentSource.withdraw.mockImplementation(
      () => new Promise((r) => (resolve = r)),
    );
    await t.click('guest-withdraw');
    expect(t.hub.mediaHeld()).toBe(true);
    t.fixture.componentRef.setInput('code', 'bcdf23'); // another show's page
    t.fixture.detectChanges();
    resolve({ consent: 'withdrawn', cleanup: {} });
    await t.settle();
    expect(t.release).toHaveBeenCalledWith('rc8zf4', 'withdrawal');
    expect(t.hub.mediaHeld()).toBe(false);
    expect(t.has('guest-withdrawn')).toBe(false); // that page's state is not shown here
  });
});
