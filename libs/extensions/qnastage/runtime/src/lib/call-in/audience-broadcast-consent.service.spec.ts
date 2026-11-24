import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RoomCallHub } from '../captions/room-call';
import { AudienceBroadcastConsentService } from './audience-broadcast-consent.service';
import {
  QNASTAGE_BROADCAST_CONSENT_SOURCE,
  type BroadcastConsentSource,
} from './broadcast-consent-source';

const scope = { code: 'k7f2xm', current: () => true };
const withdrawn = {
  consent: 'withdrawn',
  cleanup: { scope: 'current_call_in', state: 'complete' },
};

function controller() {
  const read = vi
    .fn<BroadcastConsentSource['read']>()
    .mockResolvedValue({ consent: 'yes' });
  const withdraw = vi.fn<BroadcastConsentSource['withdraw']>();
  const media = {
    mediaOff: vi.fn(),
    holdMediaOff: vi.fn(),
    releaseMedia: vi.fn(),
    useShow: vi.fn(),
  };
  TestBed.configureTestingModule({
    providers: [
      AudienceBroadcastConsentService,
      {
        provide: QNASTAGE_BROADCAST_CONSENT_SOURCE,
        useValue: { read, withdraw },
      },
      { provide: RoomCallHub, useValue: media },
    ],
  });
  const service = TestBed.inject(AudienceBroadcastConsentService);
  return { service, read, withdraw, media };
}

afterEach(() => TestBed.resetTestingModule());

describe('broadcast withdrawal narrows first (L68)', () => {
  it('turns camera and microphone off before the request and releases the hold once saved', async () => {
    const { service, withdraw, media } = controller();
    service.open(scope);
    await vi.waitFor(() => expect(service.$consent()).toBe('yes'));
    const release = vi.fn();
    withdraw.mockResolvedValueOnce(withdrawn);
    await service.withdraw(scope, false, release);
    expect(media.holdMediaOff).toHaveBeenCalledWith('k7f2xm', 'withdrawal');
    expect(media.holdMediaOff.mock.invocationCallOrder[0]).toBeLessThan(
      withdraw.mock.invocationCallOrder[0],
    );
    expect(media.holdMediaOff.mock.invocationCallOrder[0]).toBeLessThan(
      release.mock.invocationCallOrder[0],
    );
    expect(media.releaseMedia).toHaveBeenCalledWith('k7f2xm', 'withdrawal');
    expect(service.$consent()).toBe('withdrawn');
  });

  it('keeps camera and microphone off and says so when the request fails', async () => {
    const { service, read, withdraw, media } = controller();
    service.open(scope);
    await vi.waitFor(() => expect(service.$consent()).toBe('yes'));
    withdraw.mockRejectedValueOnce({ status: 503 });
    await service.withdraw(scope, false, () => undefined);
    expect(media.holdMediaOff).toHaveBeenCalledOnce();
    expect(media.releaseMedia).not.toHaveBeenCalled();
    expect(service.$problem()).toContain('Your camera and microphone stay off');
    // a read still saying "yes" keeps the hold: the withdrawal is unsaved
    await service.check(scope);
    expect(media.releaseMedia).not.toHaveBeenCalled();
    // a read showing it saved after all ends the hold
    read.mockResolvedValueOnce({ consent: 'withdrawn' });
    await service.check(scope);
    expect(media.releaseMedia).toHaveBeenCalledWith('k7f2xm', 'withdrawal');
  });

  it('ends the hold when the person offers again', async () => {
    const { service, media } = controller();
    service.open(scope);
    await service.confirmOffer(scope);
    expect(media.releaseMedia).toHaveBeenCalledWith('k7f2xm', 'withdrawal');
  });
});
