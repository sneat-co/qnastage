import { CurrencyPipe, DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { QNASTAGE_SUPPORT_EMAIL } from '@sneat/extension-qnastage';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  input,
  type OnInit,
  signal,
} from '@angular/core';
import {
  PurchaseApi,
  type CardWithdrawal,
  type WithdrawalQuote,
  type WithdrawalSource,
  type WithdrawalWallet,
} from './purchase-api';

type EnabledWallet = Extract<WithdrawalWallet, { enabled: true }>;
const validMinor = (v: number) => Number.isSafeInteger(v) && v >= 0;
const labels = {
  reserved: 'Reserved for withdrawal',
  processing: 'Processing',
  succeeded: 'Sent to your card',
  canceled: 'Canceled before sending',
  failed: 'Failed or reversed',
} as const;
function validOperation(v: CardWithdrawal): boolean {
  return (
    typeof v?.operationID === 'string' &&
    !!v.operationID &&
    (v.needsReview === undefined || typeof v.needsReview === 'boolean') &&
    Object.prototype.hasOwnProperty.call(labels, v.status) &&
    (v.createdAt === undefined ||
      (typeof v.createdAt === 'string' &&
        Number.isFinite(Date.parse(v.createdAt)))) &&
    validMinor(v.amountMinor) &&
    v.amountMinor > 0
  );
}
function validSource(v: WithdrawalSource): boolean {
  return (
    typeof v?.sourceID === 'string' &&
    !!v.sourceID &&
    typeof v.last4 === 'string' &&
    /^[0-9]{4}$/.test(v.last4) &&
    validMinor(v.maxMinor)
  );
}
function toMinor(value: string): number | undefined {
  const match = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(value.trim());
  if (!match) return undefined;
  const n = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
  return validMinor(n) && n > 0 ? n : undefined;
}

@Component({
  selector: 'qnastage-card-withdrawal',
  imports: [CurrencyPipe, DatePipe],
  templateUrl: './card-withdrawal.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    section {
      border-block-start: 1px solid var(--ion-color-light-shade);
      padding-block: 0.75rem;
    }
    label {
      display: block;
      margin-block: 0.75rem;
    }
    input,
    select,
    button {
      font: inherit;
      min-height: 44px;
      padding: 0.45rem 0.65rem;
      max-width: 100%;
    }
    input {
      display: block;
      margin-top: 0.25rem;
      width: 10rem;
    }
    button {
      margin: 0.25rem 0.5rem 0.25rem 0;
      border-radius: 0.45rem;
    }
    .confirm {
      background: var(--ion-color-primary);
      color: var(--ion-color-primary-contrast);
    }
    li {
      margin-block: 0.75rem;
    }
    [role='alert'] {
      color: var(--ion-color-danger-shade);
    }
  `,
})
export class CardWithdrawalComponent implements OnInit {
  protected readonly supportEmail = inject(QNASTAGE_SUPPORT_EMAIL);
  protected readonly encodeReference = encodeURIComponent;
  readonly payer = input.required<string>();
  private readonly api = inject(PurchaseApi);
  private readonly lifetime = inject(DestroyRef);
  protected readonly wallet = signal<EnabledWallet | undefined>(undefined);
  protected readonly quote = signal<WithdrawalQuote | undefined>(undefined);
  protected readonly amount = signal('');
  protected readonly busy = signal(false);
  protected readonly message = signal('');
  protected readonly error = signal('');
  protected readonly labels = labels;
  protected readonly recovering = signal(false);
  protected readonly pendingRequest = signal(false);
  protected readonly sameRequest = signal(true);
  private revision = 0;
  protected readonly stale = signal(false);

  ngOnInit(): void {
    void this.refresh();
  }

  private get key() {
    return 'qnastage:card-withdrawal:' + this.payer();
  }
  private get current() {
    return !this.lifetime.destroyed;
  }

  private async requestProof(
    id: string,
    amount: number,
    source: WithdrawalSource,
  ): Promise<string> {
    const payload = JSON.stringify([id, amount, source.sourceID, source.last4]);
    const hash = await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(payload),
    );
    return Array.from(new Uint8Array(hash), (x) =>
      x.toString(16).padStart(2, '0'),
    ).join('');
  }

  async refresh(): Promise<void> {
    const version = ++this.revision;
    this.quote.set(undefined);
    this.stale.set(true);
    try {
      const result = await this.api.withdrawals();
      if (!this.current || version !== this.revision) return;
      if (!result.enabled) {
        this.wallet.set(undefined);
        return;
      }
      if (
        result.currency !== 'EUR' ||
        !validMinor(result.availableMinor) ||
        !Array.isArray(result.operations) ||
        !result.operations.every(validOperation)
      )
        throw new Error();
      this.wallet.set(result);
      if (this.stale()) this.error.set('');
      this.stale.set(false);
      const id = sessionStorage.getItem(this.key);
      this.pendingRequest.set(!!id);
      if (id && !this.busy()) {
        this.recovering.set(true);
        await this.recover();
      }
    } catch (e) {
      if (!this.current || version !== this.revision) return;
      if (
        e instanceof HttpErrorResponse &&
        (e.status === 401 || e.status === 403)
      ) {
        this.wallet.set(undefined);
        this.quote.set(undefined);
        return;
      }
      if (this.wallet()) {
        this.stale.set(true);
        this.quote.set(undefined);
        this.error.set(
          'Your balance could not be refreshed. Refresh before making another withdrawal.',
        );
      }
    }
  }

  protected edit(value: string): void {
    this.amount.set(value);
    this.quote.set(undefined);
    this.message.set('');
    this.error.set('');
  }

  protected async preview(sourceID?: string): Promise<void> {
    const amount = toMinor(this.amount());
    const wallet = this.wallet();
    if (!wallet || this.stale() || this.busy() || this.recovering()) return;
    this.quote.set(undefined);
    this.message.set('');
    this.error.set('');
    if (!amount || amount > wallet.availableMinor) {
      this.error.set(
        'Enter an amount within your available balance, using up to two decimal places.',
      );
      return;
    }
    const version = this.revision;
    this.busy.set(true);
    try {
      const q = await this.api.quoteWithdrawal(amount, sourceID);
      if (!this.current || version !== this.revision) return;
      if (
        q.currency !== 'EUR' ||
        q.amountMinor !== amount ||
        !validMinor(q.availableMinor) ||
        !Array.isArray(q.options) ||
        !q.options.every(validSource) ||
        new Set(q.options.map((s) => s.sourceID)).size !== q.options.length ||
        (q.selected &&
          (!validSource(q.selected) ||
            q.selected.maxMinor < amount ||
            q.availableMinor < amount ||
            (sourceID && q.selected.sourceID !== sourceID) ||
            !q.options.some(
              (s) =>
                s.sourceID === q.selected?.sourceID &&
                s.last4 === q.selected.last4 &&
                s.maxMinor === q.selected.maxMinor,
            )))
      )
        throw new Error();
      const stored = sessionStorage.getItem(this.key);
      let matching = true;
      if (stored && q.selected) {
        const [id, proof] = stored.split('.');
        matching = proof === (await this.requestProof(id, amount, q.selected));
      }
      if (!this.current || version !== this.revision) return;
      this.sameRequest.set(matching);
      this.wallet.update(
        (w) => w && { ...w, availableMinor: q.availableMinor },
      );
      this.quote.set(q);
    } catch {
      if (this.current)
        this.error.set(
          'This amount or card could not be confirmed. Refresh and review it again.',
        );
    } finally {
      if (this.current) this.busy.set(false);
    }
  }

  protected async confirm(): Promise<void> {
    const q = this.quote();
    if (
      !q?.selected ||
      !this.sameRequest() ||
      this.recovering() ||
      this.busy() ||
      this.stale() ||
      q.amountMinor > (this.wallet()?.availableMinor ?? 0)
    )
      return;
    this.busy.set(true);
    this.error.set('');
    this.message.set('');
    let sent = false;
    try {
      const stored = sessionStorage.getItem(this.key);
      const id = stored?.split('.')[0] || crypto.randomUUID();
      const proof = await this.requestProof(id, q.amountMinor, q.selected);
      if (!this.current || this.quote() !== q || this.stale()) return;
      const key = id + '.' + proof;
      if (stored && stored !== key) {
        this.sameRequest.set(false);
        return;
      }
      sessionStorage.setItem(this.key, key);
      this.pendingRequest.set(true);
      sent = true;
      const op = await this.api.confirmWithdrawal(
        id,
        q.amountMinor,
        q.selected.sourceID,
      );
      if (!this.current) return;
      if (!validOperation(op) || op.amountMinor !== q.amountMinor)
        throw new Error();
      this.accept(op);
      this.remember(op, id);
      sessionStorage.removeItem(this.key);
      this.pendingRequest.set(false);
      this.edit('');
      this.message.set(this.labels[op.status]);
      await this.refresh();
    } catch {
      if (this.current) {
        this.recovering.set(sent);
        this.error.set(
          sent
            ? 'Confirmation could not be verified. Check the original request before trying again.'
            : 'This browser could not save the request for recovery. No withdrawal was sent.',
        );
      }
    } finally {
      if (this.current) this.busy.set(false);
    }
  }

  protected async recover(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      const id = sessionStorage.getItem(this.key);
      if (!id) throw new Error();
      const op = await this.api.withdrawalStatus({
        requestID: id.split('.')[0],
      });
      if (!this.current) return;
      if (!validOperation(op)) throw new Error();
      this.accept(op);
      this.remember(op, id.split('.')[0]);
      sessionStorage.removeItem(this.key);
      this.pendingRequest.set(false);
      this.recovering.set(false);
      this.edit('');
      this.message.set(this.labels[op.status]);
      await this.refresh();
    } catch (e) {
      if (!this.current) return;
      if (e instanceof HttpErrorResponse && e.status === 404) {
        this.recovering.set(false);
        this.quote.set(undefined);
        this.message.set(
          'No withdrawal was recorded when we checked. Review the original amount and card again to retry.',
        );
      } else {
        this.error.set(
          'The original request could not be checked. Try checking again.',
        );
      }
    } finally {
      if (this.current) this.busy.set(false);
    }
  }

  private accept(op: CardWithdrawal): void {
    this.wallet.update(
      (w) =>
        w && {
          ...w,
          operations: [
            op,
            ...w.operations.filter((i) => i.operationID !== op.operationID),
          ],
        },
    );
  }

  private remember(op: CardWithdrawal, requestID: string): void {
    const key = this.key + '.' + op.operationID;
    if (op.status === 'processing' || op.status === 'reserved') {
      sessionStorage.setItem(key, requestID);
    } else {
      sessionStorage.removeItem(key);
    }
  }

  protected retryRequest(op: CardWithdrawal): string | null {
    if (op.status !== 'reserved' && op.status !== 'processing') return null;
    try {
      return sessionStorage.getItem(this.key + '.' + op.operationID);
    } catch {
      return null;
    }
  }

  protected async update(
    op: CardWithdrawal,
    action: 'check' | 'cancel' | 'retry',
  ): Promise<void> {
    const requestID = this.retryRequest(op);
    if (
      this.busy() ||
      (action === 'cancel' && op.status !== 'reserved') ||
      (action === 'retry' && !requestID)
    )
      return;
    this.busy.set(true);
    this.error.set('');
    this.message.set('');
    try {
      const result =
        action === 'retry' && requestID
          ? await this.api.resumeWithdrawal(requestID, op.operationID)
          : action === 'cancel'
            ? await this.api.cancelWithdrawal(op.operationID)
            : await this.api.withdrawalStatus({ operationID: op.operationID });
      if (!this.current) return;
      if (
        !validOperation(result) ||
        result.operationID !== op.operationID ||
        result.amountMinor !== op.amountMinor
      )
        throw new Error();
      this.accept(result);
      if (requestID) this.remember(result, requestID);
      this.message.set(this.labels[result.status]);
      await this.refresh();
    } catch {
      if (this.current)
        this.error.set(
          'The withdrawal could not be updated. Check its current status.',
        );
    } finally {
      if (this.current) this.busy.set(false);
    }
  }
}
