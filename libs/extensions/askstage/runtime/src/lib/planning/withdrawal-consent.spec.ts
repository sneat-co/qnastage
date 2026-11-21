import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import {
  WITHDRAWAL_CONSENT_VERSION,
  WithdrawalConsentComponent,
  withdrawalConsentBody,
  withdrawalConsentText,
} from './withdrawal-consent';

describe('withdrawal consent', () => {
  it('names the same version the server requires', () => {
    const go = readFileSync(
      resolve(
        __dirname,
        '../../../../../../../backend/showpurchase/withdrawal_consent.go',
      ),
      'utf8',
    );
    expect(go).toContain(
      `const WithdrawalConsentVersion = "${WITHDRAWAL_CONSENT_VERSION}"`,
    );
    expect(withdrawalConsentBody()).toEqual({
      accepted: true,
      version: WITHDRAWAL_CONSENT_VERSION,
    });
  });

  it('asks for immediate start and acknowledges the lost right', () => {
    for (const units of [1, 5, 10]) {
      const text = withdrawalConsentText(units);
      expect(text).toContain('Start my AskStage access now');
      expect(text).toContain('14-day withdrawal period');
      expect(text).toContain('I lose my right to withdraw');
    }
    expect(withdrawalConsentText(1)).toContain('once my show is delivered');
    expect(withdrawalConsentText(5)).toContain(
      'once all my shows are delivered',
    );
  });

  it('starts unticked, links the policies and reports a tick', () => {
    const fixture = TestBed.createComponent(WithdrawalConsentComponent);
    fixture.componentRef.setInput('units', 5);
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    const box = el.querySelector<HTMLIonCheckboxElement>(
      '[data-test=withdrawal-consent]',
    );
    expect(box?.checked).toBe(false);
    expect(box?.getAttribute('aria-required')).toBe('true');
    expect(box?.textContent?.trim()).toBe(withdrawalConsentText(5));
    expect(el.querySelector('a[href="/terms/"]')).toBeTruthy();
    expect(
      el.querySelector('a[href="/payment-and-refund-policy/"]'),
    ).toBeTruthy();
    box?.dispatchEvent(
      new CustomEvent('ionChange', { detail: { checked: true } }),
    );
    expect(fixture.componentInstance.accepted()).toBe(true);
    fixture.componentRef.setInput('disabled', true);
    fixture.detectChanges();
    expect(box?.disabled).toBe(true);
  });
});
