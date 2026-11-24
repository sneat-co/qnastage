import { CurrencyPipe } from '@angular/common';
import {
  Component,
  DestroyRef,
  ElementRef,
  viewChild,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import {
  PurchaseApi,
  type CardWithdrawal,
  type PurchaseCardQuote,
  type ReturnQuote,
  type ShowPurchase,
  type WithdrawalSource,
} from './purchase-api';

type Saved = { operationID: string; fingerprint: string };

@Component({
  selector: 'amastage-purchase-card-return',
  standalone: true,
  imports: [CurrencyPipe],
  templateUrl: './purchase-card-return.component.html',
  styles: [
    `
      :host {
        display: block;
      }
      select,
      button {
        max-width: 100%;
        font: inherit;
        padding: 0.45rem 0.6rem;
      }
      fieldset {
        margin: 1rem 0;
        min-width: 0;
        padding: 0.75rem 1rem;
        border: 1px solid var(--ion-color-light-shade);
        border-radius: 0.5rem;
      }
      legend {
        padding-inline: 0.35rem;
        font-weight: 600;
      }
      select,
      button {
        min-height: 44px;
        border-radius: 0.45rem;
      }
      button {
        background: var(--ion-color-primary);
        color: var(--ion-color-primary-contrast);
      }
      button:disabled {
        opacity: 0.5;
      }
      :focus-visible {
        outline: 2px solid var(--ion-color-primary);
        outline-offset: 2px;
      }
      label {
        display: grid;
        gap: 0.3rem;
      }
      p {
        overflow-wrap: anywhere;
      }
    `,
  ],
})
export class PurchaseCardReturnComponent {
  readonly userID = input.required<string>();
  readonly spaceID = input.required<string>();
  readonly purchase = input.required<ShowPurchase>();
  readonly preview = input<ReturnQuote>();
  readonly scopeCurrent =
    input.required<(user: string, space: string) => boolean>();
  readonly changed = output<string>();
  readonly unresolved = output<boolean>();
  private readonly api = inject(PurchaseApi);
  private readonly life = inject(DestroyRef);
  protected readonly offer = signal<PurchaseCardQuote | undefined>(undefined);
  protected readonly saved = signal<Saved | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly notice = signal('');
  protected readonly cards = signal<WithdrawalSource[]>([]);
  protected readonly selectedID = signal('');
  protected readonly submitting = signal(false);
  private readonly selector =
    viewChild<ElementRef<HTMLSelectElement>>('selector');
  private serial = 0;
  private memoryKey?: string;
  private memoryReceipt?: Saved;

  constructor() {
    effect(() => {
      const key = this.key(),
        purchase = this.purchase(),
        preview = this.preview();
      untracked(() => {
        this.serial++;
        this.busy.set(false);
        this.offer.set(undefined);
        this.notice.set('');
        this.cards.set([]);
        this.selectedID.set('');
        this.submitting.set(false);
        const receipt = this.restore(key);
        this.saved.set(receipt);
        this.unresolved.emit(!!receipt);
        if (receipt) void this.status();
        else if (this.eligible(purchase, preview)) void this.load();
      });
    });
  }
  private key() {
    return (
      'amastage.card-return.' +
      JSON.stringify([
        this.userID(),
        this.spaceID(),
        this.purchase().purchaseID,
      ])
    );
  }
  private current(key: string, n: number) {
    return (
      !this.life.destroyed &&
      this.scopeCurrent()(this.userID(), this.spaceID()) &&
      this.key() === key &&
      this.serial === n
    );
  }
  private eligible(p: ShowPurchase, q?: ReturnQuote) {
    return (
      !!q &&
      q.refundCents > 0 &&
      q.remaining > 0 &&
      !p.closed &&
      !p.expired &&
      !p.restricted &&
      !p.pendingReturn &&
      !p.reserved &&
      (p.plan === 'pack5' || p.plan === 'pack10' || p.renewalStopped === true)
    );
  }
  private restore(key: string): Saved | undefined {
    if (this.memoryKey === key) return this.memoryReceipt;
    try {
      const data = JSON.parse(sessionStorage.getItem(key) || 'null');
      if (
        typeof data?.operationID === 'string' &&
        /^[a-f0-9]{64}$/.test(data.fingerprint)
      )
        return data;
    } catch {
      /* The Wallet also lists recorded operations. */
    }
    return undefined;
  }
  private remember(key: string, receipt?: Saved) {
    this.memoryKey = key;
    this.memoryReceipt = receipt;
    this.saved.set(receipt);
    this.unresolved.emit(!!receipt);
    try {
      if (receipt) sessionStorage.setItem(key, JSON.stringify(receipt));
      else sessionStorage.removeItem(key);
    } catch {
      /* Keep the receipt in memory if tab storage is unavailable. */
    }
  }
  private async fingerprint(q: PurchaseCardQuote) {
    const bytes = new TextEncoder().encode(
      JSON.stringify([
        q.operationID,
        q.revision,
        q.remaining,
        q.refundCents,
        q.selected?.sourceID,
        q.selected?.last4,
      ]),
    );
    return Array.from(
      new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)),
      (b) => b.toString(16).padStart(2, '0'),
    ).join('');
  }
  protected async load(sourceID?: string) {
    const key = this.key(),
      p = this.purchase(),
      preview = this.preview();
    if (!this.eligible(p, preview) || this.submitting()) return;
    const n = ++this.serial;
    if (sourceID) this.selectedID.set(sourceID);
    this.busy.set(true);
    this.offer.set(undefined);
    this.notice.set('');
    try {
      const q = await this.api.quoteCardReturn(
        this.spaceID(),
        p.purchaseID,
        sourceID,
      );
      if (!this.current(key, n) || preview !== this.preview()) return;
      if (
        q.revision !== preview?.revision ||
        q.currency !== 'EUR' ||
        q.refundCents !== preview.refundCents ||
        q.remaining !== preview.remaining ||
        !Array.isArray(q.options)
      )
        throw Error();
      if (!q.selected || !q.confirmation || !q.operationID) return;
      if (
        new Set(q.options.map((o) => o.sourceID)).size !== q.options.length ||
        !q.options.every(
          (o) =>
            !!o.sourceID &&
            /^\d{4}$/.test(o.last4) &&
            Number.isSafeInteger(o.maxMinor) &&
            o.maxMinor > 0,
        )
      )
        throw Error();
      const eligibleCards = q.options.filter(
        (card) => card.maxMinor >= q.refundCents,
      );
      if (
        !eligibleCards.some(
          (o) =>
            o.sourceID === q.selected?.sourceID &&
            o.last4 === q.selected.last4 &&
            /^\d{4}$/.test(o.last4) &&
            o.maxMinor >= q.refundCents,
        ) ||
        (sourceID && q.selected.sourceID !== sourceID)
      )
        throw Error();
      const saved = this.saved();
      if (
        saved &&
        (saved.operationID !== q.operationID ||
          saved.fingerprint !== (await this.fingerprint(q)))
      ) {
        for (const card of eligibleCards) {
          if (
            card.sourceID !== q.selected.sourceID &&
            saved.operationID === q.operationID &&
            saved.fingerprint ===
              (await this.fingerprint({ ...q, selected: card }))
          ) {
            if (this.current(key, n)) await this.load(card.sourceID);
            return;
          }
        }
        if (this.current(key, n))
          this.notice.set(
            'This quote differs from your original request. Check its status in your wallet.',
          );
        return;
      }
      if (this.current(key, n)) {
        this.selectedID.set(q.selected.sourceID);
        this.cards.set(eligibleCards);
        this.offer.set({ ...q, options: eligibleCards });
      }
    } catch {
      if (this.current(key, n))
        this.notice.set('Card options could not be verified. Try again.');
    } finally {
      if (this.current(key, n)) this.busy.set(false);
    }
  }
  private visibleCardMatches(q: PurchaseCardQuote) {
    const selected = q.selected;
    if (!selected || selected.sourceID !== this.selectedID()) return false;
    if (this.cards().length === 1)
      return this.cards()[0].sourceID === selected.sourceID;
    const picker = this.selector()?.nativeElement;
    return (
      picker?.value === selected.sourceID &&
      picker.selectedOptions[0]?.dataset['last4'] === selected.last4
    );
  }
  protected async confirm() {
    const q = this.offer();
    if (
      this.busy() ||
      !q?.operationID ||
      !q.confirmation ||
      !this.visibleCardMatches(q) ||
      !this.eligible(this.purchase(), this.preview())
    )
      return;
    const key = this.key(),
      n = ++this.serial;
    this.busy.set(true);
    this.submitting.set(true);
    try {
      const saved = {
        operationID: q.operationID,
        fingerprint: await this.fingerprint(q),
      };
      if (
        !this.current(key, n) ||
        this.offer() !== q ||
        !this.visibleCardMatches(q) ||
        this.preview()?.revision !== q.revision ||
        this.preview()?.refundCents !== q.refundCents ||
        this.preview()?.remaining !== q.remaining
      )
        return;
      this.remember(key, saved);
      this.cards.set([]);
      this.offer.set(undefined);
      const op = await this.api.confirmCardReturn(
        this.spaceID(),
        this.purchase().purchaseID,
        q.confirmation,
      );
      if (this.current(key, n)) this.update(key, op, saved, q.refundCents);
    } catch {
      if (this.current(key, n))
        this.notice.set(
          'Your card return could not be confirmed. Check its status before trying again.',
        );
    } finally {
      if (this.current(key, n)) {
        this.busy.set(false);
        this.submitting.set(false);
      }
    }
  }
  protected async status() {
    const saved = this.saved();
    if (!saved || this.busy()) return;
    const key = this.key(),
      n = ++this.serial;
    this.busy.set(true);
    try {
      const op = await this.api.withdrawalStatus({
        operationID: saved.operationID,
      });
      if (this.current(key, n)) this.update(key, op, saved);
    } catch {
      if (this.current(key, n))
        this.notice.set(
          'Your original card return has not been confirmed. Check its status in your wallet or review the same return again.',
        );
    } finally {
      if (this.current(key, n)) this.busy.set(false);
    }
  }
  private update(
    key: string,
    op: CardWithdrawal,
    saved: Saved,
    expected?: number,
  ) {
    if (
      op.operationID !== saved.operationID ||
      !Number.isSafeInteger(op.amountMinor) ||
      op.amountMinor <= 0 ||
      (expected !== undefined && op.amountMinor !== expected)
    )
      throw Error();
    const text = {
      reserved: 'Card refund reserved.',
      processing: 'Card refund processing.',
      succeeded: 'Card refund completed.',
      failed: 'Card refund failed. Check your shared balance.',
      canceled: 'Card refund canceled. Check your shared balance.',
    }[op.status];
    if (!text) throw Error();
    this.notice.set(text + ' Details are in your wallet.');
    this.remember(key);
    this.changed.emit(text + ' Details are in your wallet.');
  }
}
