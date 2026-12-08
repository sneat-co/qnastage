import { HttpErrorResponse } from '@angular/common/http';
import { Component, EventEmitter, input, Output } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  provideRouter,
  Router,
  withComponentInputBinding,
} from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { SneatAuthStateService } from '@sneat/auth-core';
import { AuthPanelComponent } from '@sneat/auth-ui';
import {
  QnastageDiscountLinks,
  QNASTAGE_DEVICE_STORE,
  DISCOUNT_LINKS_KEY,
  QNASTAGE_TAB_STORE,
  QNASTAGE_PLANNER,
  QNASTAGE_PLANNING_API,
  OrganiserSpace,
  OrganiserSpaceError,
  type PlannedShow,
} from '@sneat/extension-qnastage';
import { BehaviorSubject } from 'rxjs';
import {
  QNASTAGE_START_CHANNEL_API,
  type ChannelClaim,
  type MyChannel,
} from './start-channel-api';
import { START_PENDING_KEY, StartPageComponent } from './start-page.component';

// Stands in for @sneat/auth-ui's panel: same selector, inputs and output.
// eslint-disable-next-line @angular-eslint/component-selector
@Component({ selector: 'sneat-auth-panel', template: '<i>auth panel</i>' })
class StubAuthPanel {
  static last?: StubAuthPanel;
  readonly returnTo = input<string>();
  readonly showIntro = input(true);
  @Output() readonly accountReadyChange = new EventEmitter<{
    uid?: string;
    ready: boolean;
  }>();
  constructor() {
    StubAuthPanel.last = this;
  }
}

@Component({ selector: 'qnastage-stub-page', template: 'studio' })
class StubPage {}

const SPACE = { id: 'spacezulu7q', title: 'Zulu studio' };
const SHOW = {
  id: 'sh_1',
  code: 'k7f2xm',
  spaceID: SPACE.id,
  title: 'AMA with @creator',
} as PlannedShow;
const CLAIM: ChannelClaim = {
  platform: 'youtube',
  channelID: 'UC' + 'a'.repeat(22),
  title: 'The Creator',
  handle: '@creator',
  code: 'ASK-7QX2',
  expiresAt: '2026-11-21T00:00:00Z',
};

function refusal(code: string, status = 409): HttpErrorResponse {
  return new HttpErrorResponse({ status, error: { error: code } });
}

function qnastageRefusal(code: string, status = 409): HttpErrorResponse {
  return new HttpErrorResponse({ status, error: { error: { code } } });
}

describe('StartPageComponent (/start)', () => {
  let signedIn: BehaviorSubject<boolean | undefined>;
  let channels: {
    myChannels: ReturnType<typeof vi.fn<() => Promise<readonly MyChannel[]>>>;
    claim: ReturnType<typeof vi.fn<(c: string) => Promise<ChannelClaim>>>;
    verify: ReturnType<typeof vi.fn<(id: string) => Promise<void>>>;
    linkSpace: ReturnType<
      typeof vi.fn<(id: string, space: string) => Promise<void>>
    >;
  };
  let ensure: ReturnType<typeof vi.fn>;
  let createShow: ReturnType<typeof vi.fn>;
  let getAskPage: ReturnType<typeof vi.fn>;
  let claimAskPage: ReturnType<typeof vi.fn>;
  let device: Record<string, string>;
  let tab: Record<string, string>;
  /** The account auth restores: set before the status, as Sneat's auth does. */
  let authUser: BehaviorSubject<
    { uid: string; isAnonymous: boolean } | null | undefined
  >;
  let uid: string;
  const held = () =>
    JSON.parse(localStorage.getItem(DISCOUNT_LINKS_KEY) ?? '{}');

  let userID: BehaviorSubject<string | undefined>;
  /** /studio's guard: a slow one overlaps /start's own URL update. */
  let studioGate: boolean | Promise<boolean>;
  let showGate: boolean;

  beforeEach(() => {
    localStorage.clear();
    userID = new BehaviorSubject<string | undefined>('uid-a');
    studioGate = true;
    showGate = true;
    uid = 'uid-a';
    authUser = new BehaviorSubject<
      { uid: string; isAnonymous: boolean } | null | undefined
    >(null);
    // Sneat's auth emits the user before the status: the real discount
    // links see the account by the time /start sees "signed in".
    class AuthStatus extends BehaviorSubject<boolean | undefined> {
      override next(v: boolean | undefined): void {
        authUser.next(
          v === undefined ? undefined : v ? { uid, isAnonymous: false } : null,
        );
        super.next(v);
      }
    }
    signedIn = new AuthStatus(false);
    channels = {
      myChannels: vi.fn(async () => []),
      claim: vi.fn(async () => CLAIM),
      verify: vi.fn(async () => undefined),
      linkSpace: vi.fn(async () => undefined),
    };
    ensure = vi.fn(async () => SPACE);
    createShow = vi.fn(async () => SHOW);
    getAskPage = vi.fn(async () => null);
    claimAskPage = vi.fn(async (_spaceID: string, handle: string) => ({
      handle,
      publishedAt: '2026-12-07T17:00:00Z',
    }));
    device = {};
    tab = {};
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [
            { path: 'start', component: StartPageComponent },
            {
              path: 'studio',
              component: StubPage,
              canActivate: [() => studioGate],
            },
            {
              path: 'studio/p/:handle/:code',
              component: StubPage,
              canActivate: [() => showGate],
            },
          ],
          withComponentInputBinding(),
        ),
        {
          provide: QNASTAGE_PLANNER,
          useValue: {
            signedIn,
            userID,
            account: new BehaviorSubject('ready'),
            spaces: new BehaviorSubject([SPACE]),
            memberSpaces: new BehaviorSubject(0),
            displayName: new BehaviorSubject('Ada'),
            retry: () => undefined,
          },
        },
        { provide: OrganiserSpace, useValue: { ensure } },
        {
          provide: QNASTAGE_PLANNING_API,
          useValue: { createShow, getAskPage, claimAskPage },
        },
        { provide: QNASTAGE_START_CHANNEL_API, useValue: channels },
        { provide: SneatAuthStateService, useValue: { authUser } },
        {
          provide: QNASTAGE_TAB_STORE,
          useValue: {
            get: (k: string) => tab[k],
            set: (k: string, v: string) => (tab[k] = v),
            remove: (k: string) => delete tab[k],
          },
        },
        {
          provide: QNASTAGE_DEVICE_STORE,
          useValue: {
            get: (k: string) => device[k],
            set: (k: string, v: string) => (device[k] = v),
            remove: (k: string) => delete device[k],
          },
        },
      ],
    });
    TestBed.overrideComponent(StartPageComponent, {
      remove: { imports: [AuthPanelComponent] },
      add: { imports: [StubAuthPanel] },
    });
  });

  /** Back from this tab's redirect sign-in: the page continues on its own. */
  async function back(url: string) {
    tab[START_PENDING_KEY] = url;
    return open(url);
  }

  async function open(url: string) {
    const harness = await RouterTestingHarness.create(url);
    await settle(harness);
    return harness;
  }
  async function settle(h: RouterTestingHarness) {
    for (let i = 0; i < 6; i++) {
      await new Promise((r) => setTimeout(r));
      h.detectChanges();
    }
  }
  // The page's protected handlers, called as its template would.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const page = (h: RouterTestingHarness): any =>
    h.routeDebugElement?.componentInstance as StartPageComponent;
  const has = (h: RouterTestingHarness, test: string) =>
    !!(h.routeNativeElement as HTMLElement | null)?.querySelector(
      `[data-test="${test}"]`,
    );
  const text = (h: RouterTestingHarness, test: string) =>
    (h.routeNativeElement as HTMLElement).querySelector(`[data-test="${test}"]`)
      ?.textContent ?? '';
  const url = () => TestBed.inject(Router).url;

  it('asks for the channel first, with a live preview and no sign-in yet', async () => {
    const h = await open('/start');
    expect(has(h, 'channel-card')).toBe(true);
    expect(has(h, 'signin')).toBe(false);
    expect(page(h).$channel()).toBeUndefined();
    page(h).setRaw('youtube.com/@creator');
    h.detectChanges();
    expect(text(h, 'preview')).toContain('@creator');
    expect(text(h, 'preview')).toContain('YouTube');
    page(h).setRaw('twitch.tv/thecreator');
    h.detectChanges();
    expect(page(h).$platform()).toBe('twitch');
    expect(text(h, 'preview')).toContain('Twitch');
  });

  it('signs in in place on Continue, then drafts the show and asks to prove the channel', async () => {
    const h = await open('/start?code=ASK7QX2P');
    page(h).setRaw('@creator');
    page(h).$topic.set('Home studios');
    await page(h).continue();
    await settle(h);
    expect(has(h, 'signin')).toBe(true);
    expect(StubAuthPanel.last?.returnTo()).toBe(
      '/start?channel=%40creator&platform=youtube&topic=Home+studios&code=ASK7QX2P',
    );
    // The tab remembers it sent the user to sign in, for a redirect return.
    expect(tab[START_PENDING_KEY]).toBe(StubAuthPanel.last?.returnTo());

    signedIn.next(true);
    StubAuthPanel.last?.accountReadyChange.emit({ uid: 'uid-a', ready: true });
    await settle(h);
    expect(ensure).toHaveBeenCalledTimes(1);
    expect(channels.claim).toHaveBeenCalledWith('@creator');
    expect(createShow).toHaveBeenCalledWith(
      expect.objectContaining({
        spaceID: SPACE.id,
        title: 'Home studios',
        channel: {
          platform: 'youtube',
          handle: '@creator',
          channelID: CLAIM.channelID,
        },
        level: { kind: 'video' },
      }),
    );
    expect(has(h, 'verify')).toBe(true);
    expect(text(h, 'claim-code')).toContain('ASK-7QX2');

    await page(h).check();
    await settle(h);
    expect(channels.verify).toHaveBeenCalledWith(CLAIM.channelID);
    expect(channels.linkSpace).toHaveBeenCalledWith(CLAIM.channelID, SPACE.id);
    expect(url()).toBe('/studio/p/creator/k7f2xm');
    expect(held().code).toBe('ASK7QX2P');
    expect(device['qnastage.lastPlanningSpace']).toBe(SPACE.id);
  });

  it('keeps the user on the code when the check fails, and "Later" opens the show', async () => {
    signedIn.next(true);
    channels.verify.mockRejectedValueOnce(refusal('code_not_in_description'));
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(has(h, 'verify')).toBe(true);
    await page(h).check();
    await settle(h);
    expect(text(h, 'error')).toContain('could not find the code');
    expect(url()).toContain('/start');
    await page(h).openShow();
    expect(url()).toBe('/studio/p/creator/k7f2xm');
  });

  it('drafts a Twitch show without a claim and goes straight to Studio', async () => {
    signedIn.next(true);
    const h = await back(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch&voucher=GIFT2345AB',
    );
    await settle(h);
    expect(channels.claim).not.toHaveBeenCalled();
    expect(createShow).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'AMA with thecreator',
        channel: { platform: 'twitch', handle: 'thecreator' },
      }),
    );
    // The voucher is a bearer ID: kept on the device, never in Studio's URL.
    expect(url()).toBe('/studio/p/thecreator/k7f2xm');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
  });

  it('sends a signed-in user with a verified channel to Studio', async () => {
    signedIn.next(true);
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    await open('/start?code=ASK7QX2P');
    expect(url()).toBe('/studio');
    expect(held()).toMatchObject({ code: 'ASK7QX2P', owner: 'uid-a' });
  });

  it('starts a signed-in user without a verified channel at the channel step', async () => {
    signedIn.next(true);
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'pending',
      },
    ]);
    const h = await open('/start');
    expect(has(h, 'channel-card')).toBe(true);
    await page(h).setRaw('@creator');
    await page(h).continue();
    await settle(h);
    expect(has(h, 'signin')).toBe(false);
    expect(has(h, 'verify')).toBe(true);
  });

  it('links an already-verified channel and skips the proof', async () => {
    signedIn.next(true);
    channels.claim.mockRejectedValueOnce(refusal('channel_already_verified'));
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: CLAIM.channelID,
        title: 'The Creator',
        handle: '@Creator',
        status: 'verified',
      },
    ]);
    await back('/start?channel=%40creator&platform=youtube');
    expect(channels.linkSpace).toHaveBeenCalledWith(CLAIM.channelID, SPACE.id);
    expect(url()).toBe('/studio/p/creator/k7f2xm');
  });

  it('still drafts the show when YouTube cannot be reached', async () => {
    signedIn.next(true);
    channels.claim.mockRejectedValueOnce(refusal('youtube_unavailable', 503));
    await back('/start?channel=%40creator&platform=youtube');
    expect(createShow).toHaveBeenCalledTimes(1);
    expect(url()).toBe('/studio/p/creator/k7f2xm');
  });

  it('retries a failed draft with the same request ID and without a second claim', async () => {
    signedIn.next(true);
    createShow.mockRejectedValueOnce(new HttpErrorResponse({ status: 0 }));
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(text(h, 'error')).toContain('will not be made twice');
    expect(text(h, 'task-space')).toContain('done');
    expect(text(h, 'task-show')).toContain('failed');
    await page(h).setUp();
    await settle(h);
    expect(createShow).toHaveBeenCalledTimes(2);
    expect(createShow.mock.calls[1][0].requestID).toBe(
      createShow.mock.calls[0][0].requestID,
    );
    expect(channels.claim).toHaveBeenCalledTimes(1);
    expect(ensure).toHaveBeenCalledTimes(1);
    expect(has(h, 'verify')).toBe(true);
  });

  it('tells an invited member to ask the owner', async () => {
    signedIn.next(true);
    ensure.mockRejectedValueOnce(new OrganiserSpaceError('member only'));
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(text(h, 'error')).toContain('owner or an admin');
    expect(createShow).not.toHaveBeenCalled();
  });

  it('ignores a discount param that is not an ID', async () => {
    signedIn.next(true);
    tab[START_PENDING_KEY] =
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch';
    await open(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch&code=%3Cscript%3E',
    );
    expect(url()).toBe('/studio/p/thecreator/k7f2xm');
  });

  it("keeps a link's voucher or code with #155's discount links, before any show is drafted", async () => {
    const h = await open('/start?code=ASK7QX2P');
    expect(held()).toMatchObject({ code: 'ASK7QX2P' });
    expect(text(h, 'discount-note')).toContain('discount code');
    expect(createShow).not.toHaveBeenCalled();
  });

  it('keeps ?code= from /start through sign-in to the Studio show page', async () => {
    const h = await open('/start?code=ASK7QX2P');
    // Kept on arrival, for create_show and checkout (#155's discount links).
    expect(held()).toMatchObject({ code: 'ASK7QX2P' });
    page(h).setRaw('twitch.tv/thecreator');
    await page(h).continue();
    await settle(h);
    // Through the sign-in redirect's return URL...
    expect(StubAuthPanel.last?.returnTo()).toContain('code=ASK7QX2P');
    signedIn.next(true);
    StubAuthPanel.last?.accountReadyChange.emit({ uid: 'uid-a', ready: true });
    await settle(h);
    // ...to the drafted show in Studio, held for this account's checkout
    // (not in the URL: Studio's checkout reads the discount links).
    expect(url()).toBe('/studio/p/thecreator/k7f2xm');
    expect(held()).toMatchObject({ code: 'ASK7QX2P', owner: 'uid-a' });
    expect(TestBed.inject(QnastageDiscountLinks).codes()).toEqual(['ASK7QX2P']);
  });

  it("waits for auth before keeping a link's code: a held voucher survives a cold boot", async () => {
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({
        voucher: 'GIFT2345AB',
        voucherAt: '2026-11-01T10:00:00.000Z',
        owner: 'uid-a',
      }),
    );
    signedIn.next(undefined); // auth still restoring uid-a
    const h = await open('/start?code=ASK7QX2P');
    expect(held().code).toBeUndefined();
    expect(has(h, 'discount-note')).toBe(false);
    signedIn.next(true);
    await settle(h);
    expect(held()).toMatchObject({
      voucher: 'GIFT2345AB',
      voucherAt: '2026-11-01T10:00:00.000Z',
      code: 'ASK7QX2P',
      owner: 'uid-a',
    });
    expect(text(h, 'discount-note')).toContain('gift voucher');
  });

  it('keeps the first time of an ID it already holds', async () => {
    signedIn.next(true);
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({
        code: 'ASK7QX2P',
        codeAt: '2026-11-01T10:00:00.000Z',
        owner: 'uid-a',
      }),
    );
    await open('/start?code=ASK7QX2P');
    expect(held().codeAt).toBe('2026-11-01T10:00:00.000Z');
  });

  it('drops the discount note when the user signs out', async () => {
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB');
    expect(text(h, 'discount-note')).toContain('gift voucher');
    signedIn.next(false);
    await settle(h);
    expect(has(h, 'discount-note')).toBe(false);
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
  });

  it("never carries a signed-out account's discount into the next sign-in", async () => {
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB');
    signedIn.next(false); // uid-a signs out: the voucher is forgotten
    await settle(h);
    uid = 'uid-b';
    page(h).setRaw('twitch.tv/thecreator');
    await page(h).continue();
    await settle(h);
    expect(StubAuthPanel.last?.returnTo()).toBe(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch',
    );
    signedIn.next(true);
    await settle(h);
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
  });

  it('keeps the discount before a cold boot sends a verified user to Studio', async () => {
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    signedIn.next(undefined);
    const h = await open('/start?voucher=GIFT2345AB');
    signedIn.next(true);
    await settle(h);
    expect(url()).toBe('/studio');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
  });

  it("takes a kept voucher out of a signed-in user's address bar", async () => {
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB&topic=Studio');
    await settle(h);
    expect(url()).toBe('/start?topic=Studio');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
    expect(text(h, 'discount-note')).toContain('gift voucher');
  });

  it('takes the code out of the address bar once the user signs in in place', async () => {
    const h = await open('/start?code=ASK7QX2P');
    expect(url()).toBe('/start?code=ASK7QX2P');
    signedIn.next(true);
    await settle(h);
    expect(url()).toBe('/start');
    expect(held()).toMatchObject({ code: 'ASK7QX2P', owner: 'uid-a' });
  });

  it('reaches Studio even when Studio is slow to open, with the voucher kept', async () => {
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    let openStudio: (open: boolean) => void = () => undefined;
    studioGate = new Promise<boolean>((r) => (openStudio = r));
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB');
    await settle(h);
    openStudio(true);
    await settle(h);
    expect(url()).toBe('/studio');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
  });

  it('a redirect return with a voucher continues, then reaches the show', async () => {
    signedIn.next(true);
    await back(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch&voucher=GIFT2345AB',
    );
    expect(createShow).toHaveBeenCalledTimes(1);
    expect(url()).toBe('/studio/p/thecreator/k7f2xm');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
  });

  it('stays usable on the channel step when the way to Studio is refused', async () => {
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    studioGate = false;
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB');
    await settle(h);
    expect(has(h, 'channel')).toBe(true);
    expect(url()).toBe('/start');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB', owner: 'uid-a' });
  });

  it('opens the show once when "Later" is clicked twice', async () => {
    signedIn.next(true);
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(has(h, 'verify')).toBe(true);
    const go = vi.spyOn(TestBed.inject(Router), 'navigate');
    await Promise.all([page(h).openShow(), page(h).openShow()]);
    await settle(h);
    expect(go.mock.calls.filter(([c]) => c[0] === '/studio/p')).toHaveLength(
      1,
    );
    expect(url()).toBe('/studio/p/creator/k7f2xm');
    expect(has(h, 'error')).toBe(false);
  });

  it('says so, with Retry, when the drafted show cannot be opened', async () => {
    showGate = false;
    signedIn.next(true);
    const h = await back(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch',
    );
    expect(url()).toContain('/start');
    expect(text(h, 'error')).toContain('could not open your show');
    expect(has(h, 'retry')).toBe(true);
    showGate = true;
    await page(h).setUp();
    await settle(h);
    expect(createShow).toHaveBeenCalledTimes(1);
    expect(url()).toBe('/studio/p/thecreator/k7f2xm');
  });

  it('drops the note when another account takes over without a sign-out', async () => {
    signedIn.next(true);
    const h = await open('/start?voucher=GIFT2345AB');
    expect(text(h, 'discount-note')).toContain('gift voucher');
    authUser.next({ uid: 'uid-b', isAnonymous: false });
    userID.next('uid-b');
    await settle(h);
    expect(has(h, 'discount-note')).toBe(false);
  });

  it('reads the first of a repeated key, and still moves on', async () => {
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    signedIn.next(true);
    await open(
      '/start?code=ASK7QX2P&code=BSK7QX2P&voucher=GIFT2345AB&voucher=x',
    );
    expect(url()).toBe('/studio');
    expect(held()).toMatchObject({
      voucher: 'GIFT2345AB',
      code: 'ASK7QX2P',
      owner: 'uid-a',
    });
  });

  it('cleans an empty first voucher key out of the address bar too', async () => {
    signedIn.next(true);
    const h = await open('/start?voucher=&voucher=GIFT2345AB&topic=Studio');
    await settle(h);
    expect(url()).toBe('/start?topic=Studio');
  });

  it('a verified channel whose show cannot open says so, and offers to open it', async () => {
    showGate = false;
    signedIn.next(true);
    const h = await back('/start?channel=%40creator&platform=youtube');
    await page(h).check();
    await settle(h);
    expect(text(h, 'verified')).not.toContain('Opening your show');
    expect(text(h, 'error')).toContain('could not open your show');
    expect(text(h, 'later')).toContain('Open my show');
    expect(text(h, 'later')).not.toContain('Later');
  });

  it('keeps only valid IDs in the sign-in return URL', async () => {
    const h = await open('/start?voucher=nope&code=ASK7QX2P');
    page(h).setRaw('twitch.tv/thecreator');
    await page(h).continue();
    await settle(h);
    expect(StubAuthPanel.last?.returnTo()).toBe(
      '/start?channel=twitch.tv%2Fthecreator&platform=twitch&code=ASK7QX2P',
    );
    expect(held()).toMatchObject({ code: 'ASK7QX2P' });
    expect(held().voucher).toBeUndefined();
  });

  it('keeps a gift voucher too, and says so', async () => {
    const h = await open('/start?voucher=GIFT2345AB');
    expect(held()).toMatchObject({ voucher: 'GIFT2345AB' });
    expect(text(h, 'discount-note')).toContain('gift voucher');
  });

  it('says nothing about a discount it could not keep', async () => {
    const h = await open('/start?code=nope');
    expect(has(h, 'discount-note')).toBe(false);
  });

  it('never drafts from a link alone: a /start?channel= link waits for Continue', async () => {
    signedIn.next(true);
    const h = await open('/start?channel=%40creator&platform=youtube');
    expect(has(h, 'channel-card')).toBe(true);
    expect(text(h, 'preview')).toContain('@creator');
    expect(ensure).not.toHaveBeenCalled();
    expect(createShow).not.toHaveBeenCalled();
    await page(h).continue();
    await settle(h);
    expect(createShow).toHaveBeenCalledTimes(1);
  });

  it('a return from sign-in waits for the account before setting up', async () => {
    signedIn.next(true);
    const account = TestBed.inject(QNASTAGE_PLANNER)
      .account as BehaviorSubject<string>;
    account.next('loading');
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(ensure).not.toHaveBeenCalled();
    account.next('ready');
    await settle(h);
    expect(ensure).toHaveBeenCalledTimes(1);
    expect(tab[START_PENDING_KEY]).toBeUndefined();
  });

  it.each(['channel_not_found', 'bad_request'])(
    'stops on %s before drafting, and offers to change the channel',
    async (code) => {
      signedIn.next(true);
      channels.claim.mockRejectedValueOnce(refusal(code, 404));
      const h = await back('/start?channel=%40crator&platform=youtube');
      expect(createShow).not.toHaveBeenCalled();
      expect(text(h, 'error')).toContain('YouTube does not know this channel');
      expect(text(h, 'task-channel')).toContain('failed');
      expect(has(h, 'back-to-channel')).toBe(true);
    },
  );

  it('Retry after a refusal asks again and still says why', async () => {
    signedIn.next(true);
    channels.claim.mockRejectedValue(refusal('channel_not_found', 404));
    const h = await back('/start?channel=%40crator&platform=youtube');
    await page(h).setUp();
    await settle(h);
    expect(channels.claim).toHaveBeenCalledTimes(2);
    expect(text(h, 'error')).toContain('YouTube does not know this channel');
    expect(has(h, 'back-to-channel')).toBe(true);
    expect(createShow).not.toHaveBeenCalled();
  });

  it('stops on a channel another account verified, and says so', async () => {
    signedIn.next(true);
    channels.claim.mockRejectedValueOnce(refusal('channel_already_verified'));
    channels.myChannels.mockResolvedValue([]);
    const h = await back('/start?channel=%40creator&platform=youtube');
    expect(createShow).not.toHaveBeenCalled();
    expect(text(h, 'error')).toContain(
      'Another AskStage account has already verified this channel',
    );
  });

  it('drafts an already-owned channel with its channel ID and handle', async () => {
    signedIn.next(true);
    channels.claim.mockRejectedValueOnce(refusal('channel_already_verified'));
    channels.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: CLAIM.channelID,
        title: 'The Creator',
        handle: '@Creator',
        status: 'verified',
      },
    ]);
    await back('/start?channel=%40creator&platform=youtube');
    expect(createShow).toHaveBeenCalledWith(
      expect.objectContaining({
        channel: {
          platform: 'youtube',
          handle: '@Creator',
          channelID: CLAIM.channelID,
        },
      }),
    );
  });

  it('after a proof whose link failed, Check again only links', async () => {
    signedIn.next(true);
    channels.linkSpace.mockRejectedValueOnce(refusal('unavailable', 503));
    const h = await back('/start?channel=%40creator&platform=youtube');
    await page(h).check();
    await settle(h);
    expect(url()).toContain('/start');
    await page(h).check();
    await settle(h);
    expect(channels.verify).toHaveBeenCalledTimes(1);
    expect(channels.linkSpace).toHaveBeenCalledTimes(2);
    expect(url()).toBe('/studio/p/creator/k7f2xm');
  });

  it('offers a new code when the claim expired', async () => {
    signedIn.next(true);
    channels.verify.mockRejectedValueOnce(refusal('claim_expired'));
    const h = await back('/start?channel=%40creator&platform=youtube');
    await page(h).check();
    await settle(h);
    expect(text(h, 'error')).toContain('The code expired');
    expect(has(h, 'new-code')).toBe(true);
    channels.claim.mockResolvedValueOnce({ ...CLAIM, code: 'ASK-NEW1' });
    await page(h).newCode();
    await settle(h);
    expect(text(h, 'claim-code')).toContain('ASK-NEW1');
    expect(has(h, 'new-code')).toBe(false);
  });

  it('Change channel draws a new request ID: a new channel is a new show', async () => {
    signedIn.next(true);
    createShow.mockRejectedValueOnce(new HttpErrorResponse({ status: 0 }));
    const h = await back('/start?channel=%40creator&platform=youtube');
    page(h).backToChannel();
    page(h).setRaw('@other');
    await page(h).continue();
    await settle(h);
    expect(createShow).toHaveBeenCalledTimes(2);
    expect(createShow.mock.calls[1][0].requestID).not.toBe(
      createShow.mock.calls[0][0].requestID,
    );
  });

  it('shows a problem only once the channel field was left', async () => {
    const h = await open('/start');
    page(h).setRaw('a');
    h.detectChanges();
    expect(has(h, 'channel-problem')).toBe(false);
    page(h).$touched.set(true);
    h.detectChanges();
    expect(text(h, 'channel-problem')).toContain('3 to 30');
  });

  it('never navigates after the page is gone', async () => {
    signedIn.next(true);
    let answer!: (v: readonly MyChannel[]) => void;
    channels.myChannels.mockReturnValueOnce(new Promise((r) => (answer = r)));
    await open('/start');
    await TestBed.inject(Router).navigateByUrl('/studio/p/alex/zzzzzz');
    answer([
      {
        platform: 'youtube',
        channelID: 'UCx',
        title: 'Mine',
        status: 'verified',
      },
    ]);
    await new Promise((r) => setTimeout(r));
    expect(url()).toBe('/studio/p/alex/zzzzzz');
  });

  it('auto-suggests and lets the user customize their Ask page handle across sign-in', async () => {
    const h = await open('/start');
    page(h).setRaw('@AlexGotQuestions');
    h.detectChanges();
    expect(text(h, 'ask-handle-preview')).toContain(
      'askstage.tv/ask/alexgotquestions',
    );
    page(h).setAskHandle('alex');
    h.detectChanges();
    expect(text(h, 'ask-handle-preview')).toContain('askstage.tv/ask/alex');
    expect(page(h).$resumeUrl()).toContain('handle=alex');

    signedIn.next(true);
    await page(h).continue();
    await settle(h);
    expect(claimAskPage).toHaveBeenCalledWith(SPACE.id, 'alex');
    expect(has(h, 'verify')).toBe(true);
  });

  it('keeps the drafted show when the chosen Ask handle is unavailable and allows Continue anyway', async () => {
    signedIn.next(true);
    claimAskPage.mockRejectedValueOnce(qnastageRefusal('ask_handle_unavailable'));
    const h = await open('/start');
    page(h).setRaw('@AlexGotQuestions');
    page(h).setAskHandle('askstage');
    await page(h).continue();
    await settle(h);

    expect(createShow).toHaveBeenCalledTimes(1);
    expect(text(h, 'error')).toContain('Handle "askstage" is unavailable');
    expect(has(h, 'retry-ask-handle')).toBe(true);
    expect(has(h, 'retry-ask-handle-save')).toBe(true);
    expect(has(h, 'continue-without-handle')).toBe(true);

    page(h).setAskHandle('alex');
    h.detectChanges();
    await page(h).retryAskHandle();
    await settle(h);

    expect(createShow).toHaveBeenCalledTimes(1);
    expect(claimAskPage).toHaveBeenLastCalledWith(SPACE.id, 'alex');
    expect(has(h, 'verify')).toBe(true);
  });

  it('advances past an unavailable Ask handle when clicking Continue anyway', async () => {
    signedIn.next(true);
    claimAskPage.mockRejectedValueOnce(qnastageRefusal('ask_handle_unavailable'));
    const h = await open('/start');
    page(h).setRaw('@AlexGotQuestions');
    page(h).setAskHandle('askstage');
    await page(h).continue();
    await settle(h);

    await page(h).continueWithoutAskHandle();
    await settle(h);
    expect(has(h, 'verify')).toBe(true);
  });

  it('preserves an existing Ask handle when the user did not manually edit the handle', async () => {
    signedIn.next(true);
    getAskPage.mockResolvedValueOnce({
      handle: 'alex',
      publishedAt: '2026-12-07T16:00:00Z',
    });
    const h = await open('/start');
    page(h).setRaw('@AlexGotQuestions');
    await page(h).continue();
    await settle(h);

    expect(getAskPage).toHaveBeenCalledWith(SPACE.id);
    expect(claimAskPage).not.toHaveBeenCalled();
    expect(has(h, 'verify')).toBe(true);
  });
});
