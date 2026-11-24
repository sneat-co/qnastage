import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { CALLER_BROADCAST_NOTICE as notice } from './caller-broadcast-notice';
import { QNASTAGE_CALL_IN_CONSENT, readCallInConsent } from './call-in-source';

describe('caller broadcast notice identity', () => {
  it('identifies all displayed paragraphs and the affirmative sentence', async () => {
    const lines = [notice.heading, notice.live, notice.replay, notice.text];
    const hash = await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(lines.join('\n')),
    );
    const hex = Array.from(new Uint8Array(hash), (b) =>
      b.toString(16).padStart(2, '0'),
    ).join('');
    expect(notice.wording).toBe('caller-' + hex);
  });

  it.each([
    ['old wording', { ...notice, wording: 'synthetic-v1' }],
    ['substituted text', { ...notice, text: 'Join the chat.' }],
  ])('leaves affirmative controls closed for %s', (_, value) => {
    TestBed.configureTestingModule({
      providers: [{ provide: QNASTAGE_CALL_IN_CONSENT, useValue: value }],
    });
    expect(TestBed.runInInjectionContext(readCallInConsent)).toBeUndefined();
  });
});
