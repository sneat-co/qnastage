import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE } from '../planning/single-show-checkout-api';
import { HttpErrorResponse } from '@angular/common/http';
import { of, throwError } from 'rxjs';
import { QuestionBoostComponent } from './question-boost.component';

const row = { id: 'q_0123456789ABCDEFGH', n: 3, text: 'Original question?' };
const funded = {
  orderID: 'lot-original',
  state: 'funded',
  available: 13,
  reserved: 0,
};
interface Command {
  orderID: string;
  units: number;
  requestID: string;
  releaseID?: string;
}
function mount(
  options: {
    enabled?: boolean;
    loseRelease?: boolean;
    otherLot?: boolean;
    user?: string;
    loseCheckout?: boolean;
    checkoutStatus?: number;
    checkoutCode?: string;
    statusError?: number;
    releaseOnly?: boolean;
    reserved?: boolean;
    purchaseState?: string;
    underMinimum?: boolean;
    knownRows?: boolean;
    /** The server lists this question as hidden with the viewer's reservation. */
    heldHidden?: boolean;
    heldError?: boolean;
  } = {},
) {
  const user = options.user ?? 'signed-viewer';
  const navigate = vi.fn();
  let active = true;
  let stored: typeof funded & {
    units?: number;
    reservationState?: string;
    requestID?: string;
  } = options.reserved
    ? {
        ...funded,
        available: 10,
        reserved: 3,
        units: 3,
        reservationState: 'reserved',
        requestID: 'reserve-original',
      }
    : { ...funded };
  let lost = false;
  const post = vi.fn(
    (
      path: string,
      body: { expectedUserID: string; questionID: string; input: Command },
    ) => {
      if (path.endsWith('question_boost_hidden')) {
        if (body.expectedUserID !== user) throw Error('Wrong original');
        return options.heldError
          ? throwError(() => Error('down'))
          : of({
              questions: options.heldHidden ? [{ id: row.id, n: row.n }] : [],
            });
      }
      if (body.expectedUserID !== user || body.questionID !== row.id)
        throw Error('Wrong original');
      if (path.endsWith('_offer'))
        return options.enabled === false
          ? throwError(() => Error('off'))
          : options.releaseOnly
            ? of({
                available: false,
                releaseOnly: true,
                units: 0,
                amountMinor: 0,
                currency: '',
              })
            : of({
                available: true,
                units: options.underMinimum ? 13 : 50,
                amountMinor: options.underMinimum ? 130 : 500,
                currency: 'EUR',
              });
      if (path.endsWith('_lots'))
        return of({
          lots: options.otherLot
            ? [stored, { ...funded, orderID: 'other-lot' }]
            : [stored],
        });
      if (path.endsWith('checkout_question_credits') && options.checkoutStatus)
        return throwError(
          () =>
            new HttpErrorResponse({
              status: options.checkoutStatus,
              error: options.checkoutCode
                ? { error: { code: options.checkoutCode } }
                : null,
            }),
        );
      if (path.endsWith('checkout_question_credits'))
        return options.loseCheckout
          ? throwError(() => Error('response lost'))
          : of({
              orderID: funded.orderID,
              url: 'https://checkout.stripe.com/c/pay/cs_test_safe',
            });
      if (path.endsWith('question_boost_status') && options.statusError)
        return throwError(
          () => new HttpErrorResponse({ status: options.statusError }),
        );
      if (path.endsWith('question_boost_status'))
        return of({ ...funded, state: options.purchaseState ?? 'pending' });
      if (path.includes('reserve_question')) {
        stored = {
          ...stored,
          requestID: body.input.requestID,
          units: body.input.units,
          reservationState: 'reserved',
          available: 13 - body.input.units,
          reserved: body.input.units,
        };
        return of(stored);
      }
      if (path.includes('release_question')) {
        if (options.loseRelease && !lost) {
          lost = true;
          return throwError(() => Error('Connection lost before send'));
        }
        stored = {
          ...stored,
          reservationState: 'released',
          available: 13,
          reserved: 0,
        };
        return of(stored);
      }
      throw Error(path);
    },
  );
  TestBed.configureTestingModule({
    imports: [QuestionBoostComponent],
    providers: [
      { provide: SneatApiService, useValue: { post } },
      { provide: ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE, useValue: navigate },
    ],
  });
  const fix = TestBed.createComponent(QuestionBoostComponent);
  fix.componentRef.setInput('visit', {
    code: 'ABCDE',
    user,
    stamp: 'st_synthetic',
    current: () => active,
  });
  fix.componentRef.setInput('rows', options.knownRows === false ? [] : [row]);
  fix.detectChanges();
  async function render() {
    await fix.whenStable();
    fix.detectChanges();
  }
  const el: HTMLElement = fix.nativeElement;
  function select(index: number, value: string) {
    const e = el.querySelectorAll('select')[index];
    e.value = value;
    e.dispatchEvent(new Event('change'));
    fix.detectChanges();
  }
  function button(label: string): HTMLElement {
    const b = Array.from(el.querySelectorAll<HTMLElement>('ion-button')).find(
      (b) => b.textContent?.trim().startsWith(label),
    );
    if (!b) throw Error(label);
    return b;
  }
  return {
    fix,
    el,
    render,
    select,
    button,
    post,
    navigate,
    leave: () => {
      active = false;
    },
  };
}
describe('question boost from the signed board', () => {
  beforeEach(() => sessionStorage.clear());
  for (const lost of [false, true]) {
    it(
      'recovers the original consent across account changes and reload; lost reply=' +
        lost,
      async () => {
        const begin = mount({ loseCheckout: lost });
        await begin.render();
        begin.select(0, row.id);
        await begin.render();
        begin.button('Buy 50 test credits').click();
        await begin.render();
        const purchase = begin.post.mock.calls.find(([path]) =>
          path.endsWith('checkout_question_credits'),
        );
        expect(purchase?.[1].input).toMatchObject({
          offer: { units: 50, amountMinor: 500, currency: 'EUR' },
          requestID: expect.any(String),
        });
        expect(begin.navigate).toHaveBeenCalledTimes(lost ? 0 : 1);
        expect(sessionStorage.length).toBe(1);
        expect(
          sessionStorage.getItem(sessionStorage.key(0) ?? ''),
        ).not.toContain('checkout.stripe.com');
        begin.fix.destroy();
        TestBed.resetTestingModule();
        const other = mount({ user: 'different-person' });
        await other.render();
        expect(other.el.textContent).not.toContain('Resume original checkout');
        expect(other.post.mock.calls.some(([p]) => p.endsWith('_status'))).toBe(
          false,
        );
        other.fix.destroy();
        TestBed.resetTestingModule();
        const back = mount({ purchaseState: 'pending', knownRows: false });
        await back.render();
        await vi.waitFor(() => {
          back.fix.detectChanges();
          expect(back.el.textContent).toContain('Payment is pending');
        });
        expect(
          back.post.mock.calls.find(([p]) => p.endsWith('_status'))?.[1].input,
        ).toEqual(
          lost
            ? { requestID: purchase?.[1].input.requestID }
            : { orderID: funded.orderID },
        );
        expect(back.navigate).not.toHaveBeenCalled();
        back.fix.destroy();
        TestBed.resetTestingModule();
        const returned = mount({ purchaseState: 'funded' });
        await returned.render();
        await vi.waitFor(() => {
          returned.fix.detectChanges();
          expect(returned.el.textContent).toContain(
            'Your credit purchase is funded',
          );
        });
        await vi.waitFor(() => {
          returned.fix.detectChanges();
          expect(returned.el.textContent).toContain('13 available');
        });
        expect(
          returned.post.mock.calls.find(([p]) => p.endsWith('_status'))?.[1]
            .input,
        ).toEqual({ orderID: funded.orderID });
        expect(
          returned.post.mock.calls.filter(([p]) =>
            p.endsWith('checkout_question_credits'),
          ),
        ).toHaveLength(0);
        expect(sessionStorage.length).toBe(0);
      },
    );
  }
  for (const [status, code] of [
    [400, undefined],
    [409, 'invalid_state'],
    [409, 'stale'],
  ] as const) {
    it(
      'drops a refused checkout draft so the viewer can retry; status=' +
        status +
        ' ' +
        code,
      async () => {
        const m = mount({ checkoutStatus: status, checkoutCode: code });
        await m.render();
        m.select(0, row.id);
        await m.render();
        m.button('Buy 50 test credits').click();
        await m.render();
        if (code !== 'stale') {
          expect(sessionStorage.length).toBe(0);
          expect(m.el.textContent).toContain('Checkout was refused');
          expect(m.el.textContent).not.toContain('Resume original checkout');
          // A new attempt is a new request, not the refused one.
          const first = m.post.mock.calls.find(([p]) =>
            p.endsWith('checkout_question_credits'),
          )?.[1].input.requestID;
          m.button('Buy 50 test credits').click();
          await m.render();
          const requests = m.post.mock.calls
            .filter(([p]) => p.endsWith('checkout_question_credits'))
            .map(([, b]) => b.input.requestID);
          expect(requests).toHaveLength(2);
          expect(requests[1]).not.toBe(first);
        } else {
          // A conflict may still be in flight: the original consent is kept.
          expect(sessionStorage.length).toBe(1);
          expect(m.el.textContent).toContain('Resume original checkout');
        }
      },
    );
  }
  it('drops a saved draft whose checkout never started', async () => {
    const begin = mount({ loseCheckout: true });
    await begin.render();
    begin.select(0, row.id);
    await begin.render();
    begin.button('Buy 50 test credits').click();
    await begin.render();
    expect(sessionStorage.length).toBe(1);
    begin.fix.destroy();
    TestBed.resetTestingModule();
    const back = mount({ statusError: 404 });
    await vi.waitFor(() => {
      back.fix.detectChanges();
      expect(back.el.textContent).toContain('No purchase was started');
    });
    expect(sessionStorage.length).toBe(0);
    expect(back.el.textContent).not.toContain('Resume original checkout');
    back.fix.destroy();
    TestBed.resetTestingModule();
    // A failed status read of a known order keeps its draft.
    sessionStorage.clear();
    const known = mount();
    await known.render();
    known.select(0, row.id);
    await known.render();
    known.button('Buy 50 test credits').click();
    await known.render();
    known.fix.destroy();
    TestBed.resetTestingModule();
    const kept = mount({ statusError: 404 });
    await vi.waitFor(() => {
      kept.fix.detectChanges();
      expect(kept.el.textContent).toContain('Purchase status is unavailable');
    });
    expect(sessionStorage.length).toBe(1);
  });
  it('keeps release reachable on a show closed to boosts', async () => {
    const x = mount({ releaseOnly: true, reserved: true });
    await x.render();
    expect(x.el.textContent).toContain('Boosts are closed for this show');
    x.select(0, row.id);
    await x.render();
    expect(() => x.button('Buy')).toThrow();
    expect(x.el.textContent).not.toContain('Reserve credits for question');
    x.button('Release 3').click();
    await x.render();
    expect(x.el.textContent).toContain('Released 3 credits');
    expect(x.el.querySelector('input')).toBeNull();
    expect(x.el.textContent).not.toContain('No credits are available');
  });
  it('lists a question the host hid on which the viewer holds a reservation, for release only', async () => {
    const x = mount({ reserved: true, knownRows: false, heldHidden: true });
    await x.render();
    await x.render();
    expect(x.el.querySelectorAll('option').length).toBe(2);
    expect(x.el.textContent).toContain('Hidden by the host');
    x.select(0, row.id);
    await x.render();
    expect(() => x.button('Buy')).toThrow();
    expect(x.el.textContent).not.toContain('Reserve credits for question');
    expect(x.el.querySelector('input')).toBeNull();
    x.button('Release 3').click();
    await x.render();
    expect(x.el.textContent).toContain('Released 3 credits');
  });
  it('lists no hidden question without a reservation', async () => {
    const x = mount();
    await x.render();
    expect(x.el.querySelectorAll('option').length).toBe(2);
    expect(x.el.textContent).not.toContain('Hidden by the host');
  });
  it('reads the held hidden questions only on first load, a new gap in n, the own reserve or release, and the backoff retry', async () => {
    const x = mount({ reserved: true });
    const reads = () =>
      x.post.mock.calls.filter(([p]) => p.endsWith('question_boost_hidden'))
        .length;
    const at = (...ns: number[]) =>
      x.fix.componentRef.setInput(
        'rows',
        ns.map((n) => ({ ...row, id: n === row.n ? row.id : 'q' + n, n })),
      );
    at(row.n);
    await x.render();
    expect(reads()).toBe(1); // first load
    // A vote or a reorder changes no gap.
    x.fix.componentRef.setInput('rows', [{ ...row, votes: 5 }]);
    await x.render();
    at(row.n);
    await x.render();
    expect(reads()).toBe(1);
    // A hidden question shows as a gap in n.
    at(row.n, row.n + 2);
    await x.render();
    expect(reads()).toBe(2);
    at(row.n + 2, row.n);
    await x.render();
    expect(reads()).toBe(2); // reordered, same gap
    // The viewer's own release reads it again.
    at(row.n);
    await x.render();
    const before = reads();
    x.select(0, row.id);
    await x.render();
    x.button('Release 3').click();
    await x.render();
    expect(reads()).toBe(before + 1);
  });
  it('reads again when the host hides the highest-numbered question, and then shows Release', async () => {
    let hidden = false;
    const x = mount({ reserved: true });
    x.post.mockImplementation(((path: string, body: { questionID: string }) => {
      if (path.endsWith('_offer'))
        return of({ available: false, releaseOnly: true });
      if (path.endsWith('question_boost_hidden'))
        return of({ questions: hidden ? [{ id: row.id, n: row.n }] : [] });
      if (path.endsWith('_lots'))
        return of({
          lots: [
            {
              orderID: 'lot',
              state: 'funded',
              available: 10,
              reserved: 3,
              units: 3,
              reservationState: 'reserved',
              requestID: 'r',
            },
          ],
        });
      throw Error(path + body.questionID);
    }) as never);
    const reads = () =>
      x.post.mock.calls.filter(([p]) => p.endsWith('question_boost_hidden'))
        .length;
    // Contiguous numbers 1..3: hiding 3 leaves no gap, only a lower maximum.
    const low = [1, 2].map((n) => ({ ...row, id: 'q-low' + n, n }));
    const top = { ...row, id: 'q-top', n: 3 };
    x.fix.componentRef.setInput('rows', [...low, top]);
    await x.render();
    const first = reads();
    // The host hides the top question: no gap appears, only a lower max.
    hidden = true;
    x.fix.componentRef.setInput('rows', low);
    await x.render();
    expect(reads()).toBe(first + 1);
    expect(x.el.textContent).toContain('Hidden by the host');
  });
  it('retries a failed read of the held hidden questions after its backoff, without a board change', async () => {
    const realSetTimeout = globalThis.setTimeout;
    let retry: (() => void) | undefined;
    let delay = 0;
    const spy = vi
      .spyOn(globalThis, 'setTimeout')
      .mockImplementation(((fn: () => void, ms?: number, ...a: unknown[]) => {
        if (ms === 5_000) {
          retry = fn;
          delay = ms;
          return 0 as never;
        }
        return realSetTimeout(fn, ms, ...a);
      }) as never);
    let now = Date.now();
    const clock = vi.spyOn(Date, 'now').mockImplementation(() => now);
    try {
      const x = mount({ heldError: true });
      await x.render();
      const reads = () =>
        x.post.mock.calls.filter(([p]) => p.endsWith('question_boost_hidden'))
          .length;
      expect(reads()).toBe(1);
      expect(delay).toBe(5_000);
      now += 4_990; // the timer fires a few ms before the backoff ends
      retry?.();
      await x.render();
      expect(reads()).toBe(2);
    } finally {
      clock.mockRestore();
      spy.mockRestore();
    }
  });
  it('offers no checkout for a question its author removed', async () => {
    const x = mount();
    x.fix.componentRef.setInput('rows', [
      { ...row, text: "removed at the author's request" },
    ]);
    await x.render();
    x.select(0, row.id);
    await x.render();
    expect(() => x.button('Buy')).toThrow();
  });
  it('withholds checkout below the approved minimum while allowing a one-credit reservation from an existing lot', async () => {
    const x = mount({ underMinimum: true });
    await x.render();
    x.select(0, row.id);
    await x.render();
    expect(() => x.button('Buy')).toThrow();
    x.button('Reserve credits').click();
    await x.render();
    expect(x.el.textContent).toContain('1 credit reserved');
  });
  it('keeps paid controls hidden when the backend has no offer', async () => {
    const x = mount({ enabled: false });
    await x.render();
    expect(x.el.querySelector('section')).toBeNull();
    // Only the offer and the read of the viewer's hidden questions went out.
    expect(x.post.mock.calls.map(([path]) => path).sort()).toEqual([
      'askstage/question_boost_hidden',
      'askstage/question_boost_offer',
    ]);
  });
  it('selects an original lot, reserves units, and recovers a lost release with the same request', async () => {
    const x = mount({ loseRelease: true, otherLot: true });
    await x.render();
    x.select(0, row.id);
    await x.render();
    expect(x.el.querySelector('input')).toBeNull();
    x.select(1, funded.orderID);
    await x.render();
    const n = x.el.querySelector('input');
    if (!n) throw Error('No quantity');
    n.value = '3';
    n.dispatchEvent(new Event('input'));
    x.fix.detectChanges();
    x.button('Reserve credits').click();
    await x.render();
    expect(x.el.textContent).toContain('3 credits reserved');
    x.button('Release 3').click();
    await x.render();
    expect(x.el.textContent).toContain('unconfirmed');
    x.button('Check credits').click();
    await x.render();
    expect(x.el.textContent).toContain('still reserved');
    x.button('Retry same').click();
    await x.render();
    expect(x.el.textContent).toContain('Released 3 credits');
    const releases = x.post.mock.calls.filter(([path]) =>
      path.includes('release_question'),
    );
    expect(releases).toHaveLength(2);
    expect(releases[1][1]).toEqual(releases[0][1]);
    expect(() => x.button('Reserve credits')).toThrow();
  });
  it('does not send a stale click after a change of account', async () => {
    const x = mount();
    await x.render();
    x.select(0, row.id);
    await x.render();
    x.leave();
    x.button('Reserve credits').click();
    await x.render();
    expect(x.post.mock.calls.map((c) => c[0])).not.toContain(
      'askstage/reserve_question_boost',
    );
  });
});
