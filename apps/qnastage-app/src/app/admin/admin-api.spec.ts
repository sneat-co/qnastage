import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { QNASTAGE_ADMIN_API, PLATFORM_ADMIN_EMAIL } from './admin-api';

describe('SneatAdminApi', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('calls the admin routes', async () => {
    const http = { get: vi.fn(() => of({})), post: vi.fn(() => of({})) };
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: http }],
    });
    const api = TestBed.inject(QNASTAGE_ADMIN_API);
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
    await api.foundingStatus?.('founding-v1');
    await api.releaseFoundingAllocation?.({
      campaignId: 'founding-v1',
      tier: 'champion',
      additionalPlaces: 10,
    });
    await api.setFoundingStatus?.({
      campaignId: 'founding-v1',
      status: 'active',
    });
    expect(http.get.mock.calls.map((c) => (c as unknown[])[0])).toEqual([
      'qnastage/admin/creators',
      'qnastage/admin/purchases',
      'qnastage/admin/discounts',
      'qnastage/admin/problems',
      'qnastage/admin/switches',
      'qnastage/admin/lookup?email=a%2Bb%40example.com',
      'qnastage/admin/lookup?platform=youtube&channelID=UC+x',
      'qnastage/admin/free_shows',
      'qnastage/admin/founding?campaignId=founding-v1',
    ]);
    expect(http.post).toHaveBeenCalledWith(
      'qnastage/admin/founding/release_allocation',
      { campaignId: 'founding-v1', tier: 'champion', additionalPlaces: 10 },
    );
    expect(http.post).toHaveBeenCalledWith(
      'qnastage/admin/founding/set_status',
      { campaignId: 'founding-v1', status: 'active' },
    );
    expect(http.post).toHaveBeenCalledWith('qnastage/admin/create_free_shows', {
      email: 'a@b.c',
      units: 2,
      band: '1',
    });
    expect(http.post).toHaveBeenCalledWith('qnastage/admin/revoke_free_shows', {
      id: 'FREECODE22',
    });
    expect(http.post).toHaveBeenCalledWith('qnastage/admin/disable_discount', {
      id: 'ASK7QX2P',
    });
    expect(PLATFORM_ADMIN_EMAIL).toBe('alex@sneat.co');
  });
});
