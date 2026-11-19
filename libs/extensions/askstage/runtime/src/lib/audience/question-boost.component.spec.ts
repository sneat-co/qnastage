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
    purchaseState?: string;
    underMinimum?: boolean;
    knownRows?: boolean;
  } = {},
) {
  const user = options.user ?? 'signed-viewer';
  const navigate = vi.fn();
  let active = true;
  let stored: typeof funded & {
    units?: number;
    reservationState?: string;
    requestID?: string;
  } = { ...funded };
  let lost = false;
  const post = vi.fn(
    (
      path: string,
      body: { expectedUserID: string; questionID: string; input: Command },
    ) => {
      if (body.expectedUserID !== user || body.questionID !== row.id)
        throw Error('Wrong original');
      if (path.endsWith('_offer'))
        return options.enabled === false
          ? throwError(() => Error('off'))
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
          () => new HttpErrorResponse({ status: options.checkoutStatus }),
        );
      if (path.endsWith('checkout_question_credits'))
        return options.loseCheckout
          ? throwError(() => Error('response lost'))
          : of({
              orderID: funded.orderID,
              url: 'https://checkout.stripe.com/c/pay/cs_test_safe',
            });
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
  for (const status of [400, 409]) {
    it(
      'drops a refused checkout draft so the viewer can retry; status=' +
        status,
      async () => {
        const m = mount({ checkoutStatus: status });
        await m.render();
        m.select(0, row.id);
        await m.render();
        m.button('Buy 50 test credits').click();
        await m.render();
        if (status === 400) {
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
    expect(x.post).toHaveBeenCalledTimes(1);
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
