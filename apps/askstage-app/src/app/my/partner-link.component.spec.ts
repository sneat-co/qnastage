import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { ASKSTAGE_REFERRAL_CONFIG } from '@sneat/extension-askstage';
import { BehaviorSubject, of, Subject } from 'rxjs';
import { PartnerLinkComponent } from './partner-link.component';

const code = 'mi_' + 'a'.repeat(32);
const landing = new URL('https://referral.example/app');
const config = {
  partnerLinksEnabled: true,
  serverAcceptsReferralCodes: true,
  landing,
  store: { isReferralCode: (value: unknown) => value === code },
};
const partner = { uid: 'partner', isAnonymous: false };

function setup(options: Partial<typeof config> = {}) {
  const users = new BehaviorSubject<typeof partner | null>(partner);
  const post = vi.fn().mockReturnValue(of({ code }));
  TestBed.configureTestingModule({
    imports: [PartnerLinkComponent],
    providers: [
      { provide: SneatAuthStateService, useValue: { authUser: users } },
      { provide: SneatApiService, useValue: { post } },
      {
        provide: ASKSTAGE_REFERRAL_CONFIG,
        useValue: { ...config, ...options },
      },
    ],
  });
  const fixture = TestBed.createComponent(PartnerLinkComponent);
  const host: HTMLElement = fixture.nativeElement;
  function button() {
    fixture.detectChanges();
    return host.querySelector<HTMLElement>('ion-button');
  }
  async function click() {
    button()?.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }
  fixture.detectChanges();
  return { post, users, fixture, host, button, click };
}

describe('Partner referral link on My profile', () => {
  it('mints only on request and copies the approved landing with the native code', async () => {
    const { post, click, host } = setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal(
      'navigator',
      Object.assign(Object.create(navigator), { clipboard: { writeText } }),
    );
    try {
      expect(post).not.toHaveBeenCalled();
      await click();
      expect(post.mock.calls).toEqual([
        ['invites/my_referral_link', { productID: 'askstage' }],
      ]);
      expect(host.querySelector('input')?.value).toBe(
        landing.href + '?ref=' + code,
      );
      await click();
      expect(writeText).toHaveBeenCalledWith(landing.href + '?ref=' + code);
      expect(host.textContent).toContain('Link copied.');
      writeText.mockRejectedValue(new Error('denied'));
      await click();
      expect(host.textContent).toContain('copy it manually');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it.each([
    { partnerLinksEnabled: false },
    { serverAcceptsReferralCodes: false },
    { serverAcceptsReferralCodes: 'false' as unknown as boolean },
    { landing: new URL('http://untrusted.example/app') },
    {
      landing: {
        origin: landing.origin,
        pathname: '//other.example/app',
      } as URL,
    },
    { landing: { origin: 'invalid', pathname: '/app' } as URL },
  ])('conceals unconfigured or invalid links without minting', (options) => {
    const { button, post } = setup(options);
    expect(button()).toBeNull();
    expect(post).not.toHaveBeenCalled();
  });

  it('erases a prior visit and withholds any late link, including after same-user reentry', async () => {
    const { users, post, button, fixture, host } = setup();
    const reply = new Subject<{ code: string }>();
    post.mockReturnValue(reply);
    button()?.click();
    button()?.click();
    expect(post).toHaveBeenCalledTimes(1);
    users.next(null);
    expect(button()).toBeNull();
    users.next({ uid: 'guest', isAnonymous: true });
    expect(button()).toBeNull();
    users.next(partner);
    reply.next({ code });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(host.querySelector('input')).toBeNull();
    expect(button()?.textContent).toContain('Get referral link');
  });

  it('offers recovery after a refused mint or unexpected native reply', async () => {
    const { post, click, host } = setup();
    post.mockReturnValueOnce(of({ code: 'https://other.example' }));
    await click();
    expect(host.textContent).toContain('unavailable');
    expect(host.querySelector('input')).toBeNull();
    await click();
    expect(host.querySelector('input')?.value).toBe(
      landing.href + '?ref=' + code,
    );
  });
});
