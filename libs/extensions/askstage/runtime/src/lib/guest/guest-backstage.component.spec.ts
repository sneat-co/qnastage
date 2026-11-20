import { TestBed } from '@angular/core/testing';
import { CaptionSource, OwnCaption } from '../captions/caption-source';
import { ActivatedRoute, convertToParamMap, Router } from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { GuestBackstageComponent } from './guest-backstage.component';
import { GuestInviteSource, type GuestInviteView } from './guest-invite-source';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { CALLER_BROADCAST_NOTICE } from '../call-in/caller-broadcast-notice';

function mount(opts: {
  signedIn?: boolean;
  query?: Record<string, string>;
  guest?: boolean;
  view?: GuestInviteView | Error;
  consent?: string;
}) {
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
    ],
  });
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
  return { fixture, source, router, settle, click, has };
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
});
