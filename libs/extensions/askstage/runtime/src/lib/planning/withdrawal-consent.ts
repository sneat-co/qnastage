import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  model,
} from '@angular/core';
import { IonCheckbox } from '@ionic/angular/ion-checkbox';

/**
 * The version of the checkout line below (EU Consumer Rights Directive,
 * Art. 16(m)): the payer asks for the shows to start inside the 14-day
 * withdrawal period and acknowledges losing that right once they are
 * performed. Any change to the text is a new version, in step with
 * `WithdrawalConsentVersion` in backend/showpurchase/withdrawal_consent.go
 * (the spec checks they match). The server refuses any other version.
 */
export const WITHDRAWAL_CONSENT_VERSION = 'askstage-withdrawal-2026-11-21';

/** The exact line for a checkout of `units` shows (1 for a single show). */
export function withdrawalConsentText(units: number): string {
  return units === 1
    ? 'Start my AskStage access now, within the 14-day withdrawal period. I understand I lose my right to withdraw once my show is delivered.'
    : 'Start my AskStage access now, within the 14-day withdrawal period. I understand I lose my right to withdraw once all my shows are delivered.';
}

/** The answer a new checkout request carries. */
export interface WithdrawalConsentBody {
  readonly accepted: true;
  readonly version: string;
}

export const withdrawalConsentBody = (): WithdrawalConsentBody => ({
  accepted: true,
  version: WITHDRAWAL_CONSENT_VERSION,
});

/**
 * The required, unticked withdrawal-right checkbox shown right above a
 * checkout's pay button. The host disables its button until `accepted`.
 */
@Component({
  selector: 'askstage-withdrawal-consent',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCheckbox],
  styles: `
    :host {
      display: block;
      margin-block: 0.75rem;
    }
    ion-checkbox {
      width: 100%;
      min-height: 44px;
      white-space: normal;
    }
    ion-checkbox::part(label) {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    p {
      margin-block: 0.25rem 0;
      margin-inline-start: 2rem;
      font-size: 0.875rem;
    }
  `,
  template: `
    <ion-checkbox
      data-test="withdrawal-consent"
      aria-required="true"
      labelPlacement="end"
      justify="start"
      [checked]="accepted()"
      [disabled]="disabled()"
      (ionChange)="accepted.set($event.detail.checked)"
      >{{ text() }}</ion-checkbox
    >
    <p>
      <a
        href="/terms/"
        target="_blank"
        rel="noopener"
        aria-label="Terms (opens in a new tab)"
        >Terms</a
      >
      ·
      <a
        href="/payment-and-refund-policy/"
        target="_blank"
        rel="noopener"
        aria-label="Payment and refund policy (opens in a new tab)"
        >Payment and refund policy</a
      >
    </p>
  `,
})
export class WithdrawalConsentComponent {
  /** Shows this checkout buys: 1 for a single show. */
  readonly units = input.required<number>();
  readonly disabled = input(false);
  readonly accepted = model(false);
  protected readonly text = computed(() => withdrawalConsentText(this.units()));
}
