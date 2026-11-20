import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ASKSTAGE_ADMIN_API, PLATFORM_ADMIN_EMAIL } from './admin-api';

describe('SneatAdminApi', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('calls the admin routes', async () => {
    const http = { get: vi.fn(() => of({})), post: vi.fn(() => of({})) };
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: http }],
    });
    const api = TestBed.inject(ASKSTAGE_ADMIN_API);
    await api.creators();
    await api.purchases();
    await api.discounts();
    await api.problems();
    await api.switches();
    await api.lookup({ email: 'a+b@example.com' });
    await api.lookup({ platform: 'youtube', channelID: 'UC x' });
    await api.disableDiscount('ASK7QX2P');
    await api.freeShows();
    await api.createFreeShows({ email: 'a@b.c', units: 2, band: '1' });
    await api.revokeFreeShows('FREECODE22');
    expect(http.get.mock.calls.map((c) => (c as unknown[])[0])).toEqual([
      'askstage/admin/creators',
      'askstage/admin/purchases',
      'askstage/admin/discounts',
      'askstage/admin/problems',
      'askstage/admin/switches',
      'askstage/admin/lookup?email=a%2Bb%40example.com',
      'askstage/admin/lookup?platform=youtube&channelID=UC+x',
      'askstage/admin/free_shows',
    ]);
    expect(http.post).toHaveBeenCalledWith('askstage/admin/create_free_shows', {
      email: 'a@b.c',
      units: 2,
      band: '1',
    });
    expect(http.post).toHaveBeenCalledWith('askstage/admin/revoke_free_shows', {
      id: 'FREECODE22',
    });
    expect(http.post).toHaveBeenCalledWith('askstage/admin/disable_discount', {
      id: 'ASK7QX2P',
    });
    expect(PLATFORM_ADMIN_EMAIL).toBe('alex@sneat.co');
  });
});
