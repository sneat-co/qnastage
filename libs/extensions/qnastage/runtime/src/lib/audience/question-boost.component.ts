import {
  Component,
  computed,
  effect,
  inject,
  InjectionToken,
  input,
  OnDestroy,
  signal,
  untracked,
} from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { IonButton } from '@ionic/angular/ion-button';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import { type BoardRow, REMOVED_TEXT } from '../board/board-sync';

import {
  QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE,
  singleShowTestCheckoutURL,
} from '../planning/single-show-checkout-api';
import {
  type CreditOffer,
  type QuestionCreditDraft,
  readCreditDraft,
  saveCreditDraft,
  validCreditOffer,
  validCreditOrderID,
} from './question-credit-draft';

/**
 * A definitive refusal: a 4xx that a retry of the same request cannot change.
 * A 409 is one only as QnAStage's invalid_state (the question or show can no
 * longer be boosted); any other conflict may still be in flight.
 */
function refused(e: unknown): boolean {
  if (!(e instanceof HttpErrorResponse) || e.status < 400 || e.status >= 500)
    return false;
  if (e.status === 409)
    return (
      (e.error as { error?: { code?: string } } | null)?.error?.code ===
      'invalid_state'
    );
  return ![408, 425, 429].includes(e.status);
}

/**
 * The approval numbers missing from the rows: hidden questions are left out of
 * the lists, so they show as gaps in n (a gap before a still-unloaded page
 * reads the same until it arrives).
 */
export function hiddenNumbers(rows: readonly BoardRow[]): string {
  const seen = new Set(rows.map((r) => r.n));
  const gaps: number[] = [],
    max = Math.max(0, ...seen);
  for (let n = 1; n <= max; n++) if (!seen.has(n)) gaps.push(n);
  // The highest n too: hiding the top question leaves no gap, only a lower max.
  return max + '/' + gaps.join(',');
}

export const QNASTAGE_TEST_QUESTION_BOOSTS = new InjectionToken<boolean>(
  'QNASTAGE_TEST_QUESTION_BOOSTS',
);
export interface BoostVisit {
  code: string;
  user: string;
  stamp: string;
  current(): boolean;
}
interface CreditLot {
  orderID: string;
  state: string;
  available: number;
  reserved: number;
  reservationState?: string;
  requestID?: string;
  units?: number;
}
interface CreditPage {
  lots: CreditLot[] | null;
  next?: string;
}
interface BoostCommand {
  action: 'reserve_question_boost' | 'release_question_boost';
  orderID: string;
  requestID: string;
  units: number;
  releaseID?: string;
}

@Component({
  selector: 'qnastage-question-boost',
  imports: [IonButton],
  templateUrl: './question-boost.component.html',
})
export class QuestionBoostComponent implements OnDestroy {
  readonly visit = input.required<BoostVisit>();
  readonly rows = input.required<readonly BoardRow[]>();
  private readonly api = inject(SneatApiService);
  private destroyed = false;
  private sequence = 0;
  private pending?: BoostCommand;
  /**
   * Questions the host hid on which this viewer holds a reserved lot, from
   * the server (the public lists leave hidden questions out). Release only.
   */
  private readonly heldHidden = signal<readonly BoardRow[]>([]);
  private heldSignature?: string;
  /** The retry timer fired: it reads now, even a few ms before `until`. */
  private heldRetrying = false;
  private heldRetry?: ReturnType<typeof setTimeout>;
  /** Bumped by the viewer's own reserve or release: the held list is read again. */
  private readonly heldRefresh = signal(0);
  /** A failed read backs off (5 s doubling, capped at 5 min) so an outage is not retried on every poll. */
  private heldBackoff = { fails: 0, until: 0 };
  protected readonly questions = computed(() => {
    return [
      ...this.rows().filter((r) => !!r.text && r.status !== 'h'),
      ...this.heldHidden(),
    ];
  });
  /** The selected question takes no new credits: the show or the question is closed to boosts. */
  protected readonly closed = computed(
    () => this.releaseOnly() || this.selected()?.status === 'h',
  );
  private readonly navigate = inject(QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE);
  protected readonly offer = signal<CreditOffer | undefined>(undefined);
  protected readonly enabled = signal(false);
  /** The show is not enrolled for boosts: credits can only be released. */
  protected readonly releaseOnly = signal(false);
  protected readonly draft = signal<QuestionCreditDraft | undefined>(undefined);
  protected readonly checkoutMessage = signal('');
  protected price(offer: CreditOffer) {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency: offer.currency,
    }).format(offer.amountMinor / 100);
  }
  protected readonly selected = signal<BoardRow | undefined>(undefined);
  protected readonly page = signal<CreditPage | undefined>(undefined);
  protected readonly selectedOrder = signal('');
  protected readonly quantity = signal(1);
  protected readonly busy = signal(false);
  protected readonly message = signal('');
  protected readonly ambiguous = signal(false);
  protected readonly lot = computed(() =>
    this.page()?.lots?.find((l) => l.orderID === this.selectedOrder()),
  );
  protected readonly publiclyListed = computed(() =>
    this.questions().some(
      (q) =>
        q.id === this.selected()?.id &&
        q.status !== 'f' &&
        q.status !== 'h' &&
        q.text !== REMOVED_TEXT,
    ),
  );
  protected readonly canReserve = computed(() => {
    const lot = this.lot(),
      units = this.quantity();
    return (
      !!lot &&
      !this.releaseOnly() &&
      lot.state === 'funded' &&
      !this.page()?.lots?.some((l) => !!l.reservationState) &&
      !this.page()?.next &&
      this.publiclyListed() &&
      Number.isSafeInteger(units) &&
      units > 0 &&
      units <= lot.available
    );
  });

  constructor() {
    const first = computed(() => this.questions()[0]?.id);
    effect(() => {
      // Read on first load, after the viewer's own reserve or release, and when
      // the hidden question numbers change (gaps in the approval numbers n:
      // a vote or reorder changes none, so it sends nothing).
      const visit = this.visit(),
        signature = this.heldRefresh() + ':' + hiddenNumbers(this.rows());
      if (
        signature === this.heldSignature ||
        (!this.heldRetrying && Date.now() < this.heldBackoff.until)
      )
        return;
      this.heldRetrying = false;
      this.heldSignature = signature;
      void this.post<{ questions: { id: string; n: number }[] | null }>(
        'question_boost_hidden',
        '',
        {},
      )
        .then((a) => {
          if (this.destroyed || !visit.current()) return;
          this.heldBackoff = { fails: 0, until: 0 };
          this.heldHidden.set(
            (a.questions ?? []).map((q) => ({
              id: q.id,
              n: q.n,
              status: 'h',
            })),
          );
        })
        .catch(() => {
          this.heldSignature = undefined;
          const fails = this.heldBackoff.fails + 1,
            delay = Math.min(5_000 * 2 ** (fails - 1), 300_000);
          this.heldBackoff = { fails, until: Date.now() + delay };
          // The retry no longer waits for a board change.
          clearTimeout(this.heldRetry);
          this.heldRetry = setTimeout(() => {
            if (this.destroyed) return;
            this.heldRetrying = true;
            this.heldRefresh.update((n) => n + 1);
          }, delay);
        });
    });
    effect((onCleanup) => {
      const visit = this.visit(),
        original = readCreditDraft(visit),
        id = original?.questionID ?? first();
      if (!id || !visit.current() || untracked(this.enabled)) return;
      let current = true;
      onCleanup(() => {
        current = false;
      });
      void this.post<
        CreditOffer & { available: boolean; releaseOnly?: boolean }
      >('question_boost_offer', id, {})
        .then((o) => {
          if (
            !current ||
            this.destroyed ||
            !visit.current() ||
            typeof o?.available !== 'boolean'
          )
            return;
          this.enabled.set(true);
          this.releaseOnly.set(o.releaseOnly === true);
          if (o.available && validCreditOffer(o))
            this.offer.set({
              units: o.units,
              amountMinor: o.amountMinor,
              currency: o.currency,
            });
          if (original) {
            this.draft.set(original);
            this.selected.set(
              this.questions().find((q) => q.id === original.questionID),
            );
            void this.checkPurchase();
          }
        })
        .catch(() => {
          /* No paid controls without a verified configured backend. */
        });
    });
  }
  ngOnDestroy() {
    this.destroyed = true;
    clearTimeout(this.heldRetry);
    this.sequence++;
  }
  private post<T>(path: string, id: string, input: object) {
    const scope = this.visit();
    return firstValueFrom(
      this.api.post<T>('qnastage/' + path, {
        code: scope.code,
        questionID: id,
        expectedUserID: scope.user,
        input,
      }),
    );
  }
  protected async choose(id: string) {
    if (this.busy() || this.draft() || !this.visit().current()) return;
    this.checkoutMessage.set('');
    this.selected.set(this.questions().find((q) => q.id === id));
    this.pending = undefined;
    this.ambiguous.set(false);
    this.page.set(undefined);
    this.selectedOrder.set('');
    this.quantity.set(1);
    this.message.set('');
    if (this.selected()) await this.load();
  }
  protected async buy() {
    const scope = this.visit();
    if (this.busy() || !scope.current()) return;
    const offer = this.offer(),
      question = this.selected();
    let original = this.draft();
    if (!original) {
      if (!offer || !question || !this.publiclyListed()) return;
      original = {
        requestID: crypto.randomUUID(),
        questionID: question.id,
        offer,
      };
    }
    const seq = ++this.sequence;
    this.busy.set(true);
    try {
      // Persist consent before admission. A browser which cannot retain the original never sends.
      saveCreditDraft(scope, original);
      this.draft.set(original);
      const result = await this.post<{ orderID: string; url: string }>(
        'checkout_question_credits',
        original.questionID,
        {
          requestID: original.requestID,
          offer: original.offer,
        },
      );
      if (!this.current(seq)) return;
      if (
        !validCreditOrderID(result.orderID) ||
        (original.orderID && original.orderID !== result.orderID)
      )
        throw Error('Checkout original changed');
      const known = { ...original, orderID: result.orderID };
      saveCreditDraft(scope, known);
      this.draft.set(known);
      if (result.url) this.navigate(singleShowTestCheckoutURL(result.url));
      else
        this.checkoutMessage.set('Check the status of your original purchase.');
    } catch (e) {
      if (!this.current(seq)) {
        // A later action or visit owns the draft now.
      } else if (!original.orderID && refused(e)) {
        // The backend refused this request outright and no order exists for
        // it: the saved consent would only be refused again, so it is dropped.
        saveCreditDraft(scope, undefined);
        this.draft.set(undefined);
        this.checkoutMessage.set(
          'Checkout was refused. Choose a question to try again.',
        );
      } else
        this.checkoutMessage.set(
          'Checkout could not be confirmed. Resume the same purchase to try again.',
        );
    } finally {
      if (this.current(seq)) this.busy.set(false);
    }
  }

  protected async checkPurchase() {
    const scope = this.visit(),
      original = this.draft();
    if (this.busy() || !scope.current() || !original) return;
    const seq = ++this.sequence;
    this.busy.set(true);
    let fundedOrder = '';
    try {
      const lot = await this.post<CreditLot>(
        'question_boost_status',
        original.questionID,
        original.orderID
          ? { orderID: original.orderID }
          : { requestID: original.requestID },
      );
      if (!this.current(seq)) return;
      if (
        !validCreditOrderID(lot.orderID) ||
        (original.orderID && lot.orderID !== original.orderID)
      )
        throw Error('Wrong original');
      switch (lot.state) {
        case 'funded':
        case 'expired':
        case 'restricted':
          saveCreditDraft(scope, undefined);
          this.draft.set(undefined);
          this.checkoutMessage.set(
            lot.state === 'funded'
              ? 'Your credit purchase is funded.'
              : lot.state === 'expired'
                ? 'Checkout expired without payment.'
                : 'This purchase is restricted.',
          );
          if (lot.state === 'funded' && this.selected())
            fundedOrder = lot.orderID;
          break;
        case 'pending':
          if (!original.orderID) {
            const known = { ...original, orderID: lot.orderID };
            saveCreditDraft(scope, known);
            this.draft.set(known);
          }
          this.checkoutMessage.set(
            'Payment is pending. Check again after checkout.',
          );
          break;
        default:
          throw Error('Unknown purchase status');
      }
    } catch (e) {
      if (!this.current(seq)) {
        // A later action or visit owns the draft now.
      } else if (
        !original.orderID &&
        e instanceof HttpErrorResponse &&
        e.status === 404
      ) {
        // No order exists for this request: the checkout never started.
        saveCreditDraft(scope, undefined);
        this.draft.set(undefined);
        this.checkoutMessage.set(
          'No purchase was started. Choose a question to try again.',
        );
      } else
        this.checkoutMessage.set(
          'Purchase status is unavailable. Your original checkout is saved in this tab.',
        );
    } finally {
      if (this.current(seq)) this.busy.set(false);
    }
    if (fundedOrder && this.current(seq)) {
      await this.load();
      if (
        !this.destroyed &&
        scope.current() &&
        this.page()?.lots?.some((l) => l.orderID === fundedOrder) &&
        !this.page()?.lots?.some((l) => !!l.reservationState)
      ) {
        this.selectedOrder.set(fundedOrder);
      }
    }
  }

  private current(seq: number) {
    return !this.destroyed && seq === this.sequence && this.visit().current();
  }
  protected async load(more = false) {
    const row = this.selected();
    if (!row || !this.visit().current() || this.busy()) return;
    const seq = ++this.sequence;
    this.busy.set(true);
    this.message.set('');
    try {
      const previous = more ? this.page() : undefined;
      const p = await this.post<CreditPage>('question_boost_lots', row.id, {
        cursor: previous?.next ?? '',
      });
      if (!this.current(seq)) return;
      const lots = [...(previous?.lots ?? []), ...(p.lots ?? [])];
      this.page.set({ lots, next: p.next });
      const original = lots.find((l) => !!l.reservationState);
      if (original) {
        this.selectedOrder.set(original.orderID);
        if (
          this.pending?.action !== 'release_question_boost' ||
          original.reservationState === 'released' ||
          original.reservationState === 'consumed'
        ) {
          this.pending = undefined;
          this.ambiguous.set(false);
        } else {
          this.message.set(
            'Your credits are still reserved. Retry the original release.',
          );
        }
      } else if (lots.length === 1 && !p.next)
        this.selectedOrder.set(lots[0].orderID);
    } catch {
      if (this.current(seq))
        this.message.set('Your credits could not be loaded. Try again.');
    } finally {
      if (this.current(seq)) this.busy.set(false);
    }
  }
  protected async change(release: boolean) {
    const lot = this.lot(),
      row = this.selected();
    if (!lot || !row || this.busy() || !this.visit().current()) return;
    if (!this.pending) {
      if (release) {
        if (lot.reservationState !== 'reserved' || !lot.requestID || !lot.units)
          return;
        this.pending = {
          action: 'release_question_boost',
          orderID: lot.orderID,
          units: lot.units,
          requestID: lot.requestID,
          releaseID: crypto.randomUUID(),
        };
      } else {
        if (!this.canReserve()) return;
        this.pending = {
          action: 'reserve_question_boost',
          orderID: lot.orderID,
          units: this.quantity(),
          requestID: crypto.randomUUID(),
        };
      }
    }
    const { action, ...body } = this.pending,
      seq = ++this.sequence;
    this.busy.set(true);
    this.message.set('');
    try {
      const result = await this.post<CreditLot>(action, row.id, body);
      if (!this.current(seq)) return;
      if (
        result.orderID !== lot.orderID ||
        result.requestID !== body.requestID ||
        result.units !== body.units ||
        (action === 'release_question_boost' &&
          result.reservationState !== 'released') ||
        (result.reservationState !== 'reserved' &&
          result.reservationState !== 'released' &&
          result.reservationState !== 'consumed')
      )
        throw new Error('Unexpected original');
      this.page.update((p) => ({
        ...p,
        lots: (p?.lots ?? []).map((l) =>
          l.orderID === result.orderID ? result : l,
        ),
      }));
      this.pending = undefined;
      this.ambiguous.set(false);
      this.heldRefresh.update((n) => n + 1);
    } catch {
      if (this.current(seq)) {
        this.ambiguous.set(true);
        this.message.set(
          'The result is unconfirmed. Check your credits or retry this same request.',
        );
      }
    } finally {
      if (this.current(seq)) this.busy.set(false);
    }
  }
}
