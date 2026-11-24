import type { Provider } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { provideQnastage } from '../provide-qnastage';
import {
  QNASTAGE_HOST_BROADCAST_WORDING,
  readHostBroadcastWording,
} from './host-broadcast-source';
import {
  HOST_BROADCAST_NOTICE,
  HOST_BROADCAST_NOTICE_ID,
} from './host-broadcast-notice';

describe('host broadcast notice', () => {
  it('uses the ID the sneat-go host is configured with', () => {
    expect(HOST_BROADCAST_NOTICE_ID).toBe('qnastage-host-broadcast-v1');
    expect(HOST_BROADCAST_NOTICE.wording).toBe('qnastage-host-broadcast-v1');
  });

  it('is provided by provideQnastage and accepted by the host panel reader', () => {
    const providers = provideQnastage().filter(
      (p) =>
        (p as { provide?: unknown }).provide ===
        QNASTAGE_HOST_BROADCAST_WORDING,
    ) as Provider[];
    expect(providers).toHaveLength(1);
    TestBed.configureTestingModule({ providers });
    expect(TestBed.inject(QNASTAGE_HOST_BROADCAST_WORDING)).toBe(
      HOST_BROADCAST_NOTICE,
    );
    const shown = TestBed.runInInjectionContext(readHostBroadcastWording);
    expect(shown?.wording).toBe('qnastage-host-broadcast-v1');
    expect(shown?.text).toContain('camera and microphone');
  });
});
