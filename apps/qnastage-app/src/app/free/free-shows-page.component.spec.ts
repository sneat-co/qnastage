import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { QNASTAGE_PLANNER, OrganiserSpace } from '@sneat/extension-qnastage';
import { BehaviorSubject, of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  QNASTAGE_FREE_SHOWS_API,
  FreeShowsPageComponent,
  normalizeCode,
  refusalText,
} from './free-shows-page.component';

type Team = { id: string; title: string };

const claimed = (spaceID: string) => ({
  code: 'FREECODE22',
  spaceID,
  units: 3,
  band: '2',
  periodEnd: '2027-11-20T10:00:00Z',
});

async function render(opts: {
  spaces: readonly Team[] | undefined;
  code?: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
  account?: string;
  claim?: ReturnType<typeof vi.fn>;
  ensure?: ReturnType<typeof vi.fn>;
}) {
  const claim =
    opts.claim ?? vi.fn(async (_code: string, space: string) => claimed(space));
  const retry = vi.fn();
  const ensure =
    opts.ensure ?? vi.fn(async () => ({ id: 'new-team', title: 'Me' }));
  TestBed.configureTestingModule({
    imports: [FreeShowsPageComponent],
    providers: [
      provideRouter([]),
      {
        provide: ActivatedRoute,
        useValue: {
          paramMap: opts.code ?? of(convertToParamMap({ code: 'FREECODE22' })),
        },
      },
      {
        provide: QNASTAGE_PLANNER,
        useValue: {
          account: of(opts.account ?? 'ready'),
          spaces: new BehaviorSubject(opts.spaces),
          retry,
        },
      },
      { provide: QNASTAGE_FREE_SHOWS_API, useValue: { claim } },
      { provide: OrganiserSpace, useValue: { ensure } },
    ],
  });
  const fixture = TestBed.createComponent(FreeShowsPageComponent);
  await settle(fixture);
  return { fixture, claim, ensure, retry };
}

async function settle(fixture: {
  detectChanges(): void;
  whenStable(): Promise<unknown>;
}) {
  for (let i = 0; i < 3; i++) {
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
  }
  fixture.detectChanges();
}

const q = (el: HTMLElement, sel: string) =>
  el.querySelectorAll(`[data-test="${sel}"]`);

type Page = { claim(): Promise<void>; chosen: { set(v: string): void } };

describe('FreeShowsPageComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('claims for the only team and offers the next steps', async () => {
    const { fixture, claim } = await render({
      spaces: [{ id: 'sp1', title: 'Mine' }],
    });
    const el: HTMLElement = fixture.nativeElement;
    expect(
      el
        .querySelector('[data-test="free-shows-claim"] > ion-item-divider')
        ?.getAttribute('color'),
    ).toBe('light');
    expect(q(el, 'team')).toHaveLength(0);
    expect(q(el, 'one-team')[0].textContent).toContain('Mine');
    await (fixture.componentInstance as unknown as Page).claim();
    await settle(fixture);
    expect(claim).toHaveBeenCalledWith('FREECODE22', 'sp1');
    expect(q(el, 'claimed')[0].textContent).toContain('3 free shows are yours');
    expect(q(el, 'claimed')[0].textContent).toContain('10,000–99,999');
    expect(q(el, 'plan')).toHaveLength(1);
    expect(q(el, 'my-shows')).toHaveLength(1);
    await (fixture.componentInstance as unknown as Page).claim();
    expect(claim).toHaveBeenCalledTimes(1);
  });

  it('asks which team when there are several', async () => {
    const { fixture, claim } = await render({
      spaces: [
        { id: 'a', title: 'A' },
        { id: 'b', title: 'B' },
      ],
    });
    const page = fixture.componentInstance as unknown as Page;
    expect(q(fixture.nativeElement, 'team')).toHaveLength(1);
    await page.claim();
    expect(claim).not.toHaveBeenCalled();
    page.chosen.set('b');
    await page.claim();
    expect(claim).toHaveBeenCalledWith('FREECODE22', 'b');
  });

  it('makes the organiser team first when there is none', async () => {
    const { fixture, claim, ensure } = await render({ spaces: [] });
    await (fixture.componentInstance as unknown as Page).claim();
    expect(ensure).toHaveBeenCalled();
    expect(claim).toHaveBeenCalledWith('FREECODE22', 'new-team');
  });

  it('never makes a team for a link that is not a code', async () => {
    const code = new BehaviorSubject(convertToParamMap({ code: 'nope' }));
    const { fixture, claim, ensure } = await render({ spaces: [], code });
    await (fixture.componentInstance as unknown as Page).claim();
    await settle(fixture);
    expect(ensure).not.toHaveBeenCalled();
    expect(claim).not.toHaveBeenCalled();
    expect(q(fixture.nativeElement, 'claim-error')[0].textContent).toContain(
      'no such code',
    );
    expect(normalizeCode(' freecode22 ')).toBe('FREECODE22');
  });

  it('starts over when the route opens another code', async () => {
    const code = new BehaviorSubject(convertToParamMap({ code: 'freecode22' }));
    const { fixture, claim } = await render({
      spaces: [{ id: 'sp1', title: 'Mine' }],
      code,
    });
    await (fixture.componentInstance as unknown as Page).claim();
    await settle(fixture);
    expect(claim).toHaveBeenCalledWith('FREECODE22', 'sp1');
    expect(q(fixture.nativeElement, 'claimed')).toHaveLength(1);
    code.next(convertToParamMap({ code: 'OTHERCODE2' }));
    await settle(fixture);
    expect(q(fixture.nativeElement, 'claimed')).toHaveLength(0);
    await (fixture.componentInstance as unknown as Page).claim();
    expect(claim).toHaveBeenLastCalledWith('OTHERCODE2', 'sp1');
  });

  it('says why a claim was refused', async () => {
    const claim = vi.fn(async () => {
      throw new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'channel_not_linked' } },
      });
    });
    const { fixture } = await render({
      spaces: [{ id: 'sp1', title: 'x' }],
      claim,
    });
    await (fixture.componentInstance as unknown as Page).claim();
    await settle(fixture);
    expect(q(fixture.nativeElement, 'claim-error')[0].textContent).toContain(
      'Link the channel',
    );
    expect(q(fixture.nativeElement, 'link-channel')).toHaveLength(1);
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 403,
          error: { error: { code: 'email_not_verified' } },
        }),
      ),
    ).toContain('Verify your email');
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 409,
          error: { error: { code: 'discount_checkout_open' } },
        }),
      ),
    ).toContain('open discounted checkout');
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 404,
          error: { error: { code: 'not_found' } },
        }),
      ),
    ).toContain('not available right now');
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 401,
          error: { error: { code: 'unauthenticated' } },
        }),
      ),
    ).toContain('Sign in again');
    expect(refusalText(new Error('x'))).toContain('Try again');
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 500,
          error: { error: { code: 'other' } },
        }),
      ),
    ).toContain('Try again');
    expect(
      refusalText(
        new HttpErrorResponse({
          status: 410,
          error: { error: { code: 'free_shows_closed' } },
        }),
      ),
    ).toContain('revoked');
  });

  it('waits for the account and offers a retry when it fails', async () => {
    const loading = await render({ spaces: undefined, account: 'loading' });
    expect(
      loading.fixture.nativeElement.querySelector('ion-spinner'),
    ).not.toBeNull();
    TestBed.resetTestingModule();
    const failed = await render({ spaces: undefined, account: 'failed' });
    expect(q(failed.fixture.nativeElement, 'account-failed')).toHaveLength(1);
    (
      failed.fixture.nativeElement.querySelector(
        '[data-test="account-failed"] ion-button',
      ) as HTMLElement
    ).click();
    expect(failed.retry).toHaveBeenCalled();
  });

  it('posts the claim to the API', async () => {
    const post = vi.fn(() => of(claimed('sp1')));
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    await TestBed.inject(QNASTAGE_FREE_SHOWS_API).claim('FREECODE22', 'sp1');
    expect(post).toHaveBeenCalledWith('qnastage/claim_free_shows', {
      code: 'FREECODE22',
      spaceID: 'sp1',
    });
  });
});
