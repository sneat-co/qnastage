import { TestBed } from '@angular/core/testing';
import { DOCUMENT } from '@angular/common';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HostGuestsComponent } from './host-guests.component';
import { GuestInviteSource, type ShowGuests } from './guest-invite-source';

function mount(
  initial: ShowGuests | Error = { invites: [], guests: [], limit: 20 },
) {
  let current: ShowGuests | Error = initial;
  const source = {
    list: vi.fn(async () => {
      if (current instanceof Error) throw current;
      return current;
    }),
    create: vi.fn(async () => {
      const i = { inviteID: 'mi_1', pin: 'p1', status: 'pending' as const };
      if (!(current instanceof Error))
        current = { ...current, invites: [i, ...current.invites] };
      return i;
    }),
    revoke: vi.fn(async (_c: string, id: string) => {
      if (!(current instanceof Error))
        current = {
          ...current,
          invites: current.invites.map((i) =>
            i.inviteID === id
              ? { inviteID: id, status: 'revoked' as const }
              : i,
          ),
        };
      return { inviteID: id, status: 'revoked' };
    }),
    removeGuest: vi.fn(async (_c: string, id: string) => {
      if (!(current instanceof Error))
        current = {
          ...current,
          guests: current.guests.filter((g) => g.contactID !== id),
        };
      return { contactID: id, role: 'guest' };
    }),
  };
  const writeText = vi.fn(async () => undefined);
  Object.defineProperty(navigator, 'clipboard', {
    value: { writeText },
    configurable: true,
  });
  TestBed.configureTestingModule({
    imports: [HostGuestsComponent],
    providers: [{ provide: GuestInviteSource, useValue: source }],
  });
  const fixture = TestBed.createComponent(HostGuestsComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.detectChanges();
  const settle = async () => {
    await vi.advanceTimersByTimeAsync(0);
    fixture.detectChanges();
  };
  const click = async (name: string) => {
    fixture.nativeElement.querySelector(`[data-test=${name}]`).click();
    await settle();
  };
  const origin = TestBed.inject(DOCUMENT).location.origin;
  return { fixture, source, click, settle, writeText, origin };
}
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent;

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  TestBed.resetTestingModule();
});

describe('host guests card', () => {
  it('creates a single-use link on the show page and copies it', async () => {
    const { fixture, source, click, settle, writeText, origin } = mount();
    await settle();
    expect(text(fixture)).toContain('No guests yet.');
    await click('create-guest-invite');
    expect(source.create).toHaveBeenCalledWith('rc8zf4', expect.anything());
    const url = `${origin}/show/rc8zf4?invite=mi_1&pin=p1`;
    expect(writeText).toHaveBeenCalledWith(url);
    expect(text(fixture)).toContain('Invite link copied');
    expect(text(fixture)).toContain(url);
    expect(text(fixture)).toContain('Not used yet');
  });

  it('copies a pending link again and revokes it', async () => {
    const { fixture, source, click, settle, writeText } = mount({
      invites: [{ inviteID: 'mi_2', pin: 'p2', status: 'pending' }],
      guests: [],
      limit: 20,
    });
    await settle();
    await click('copy-invite');
    expect(writeText).toHaveBeenCalledWith(
      expect.stringContaining('invite=mi_2&pin=p2'),
    );
    await click('revoke-invite');
    expect(source.revoke).toHaveBeenCalledWith(
      'rc8zf4',
      'mi_2',
      expect.anything(),
    );
    expect(text(fixture)).toContain('Invite revoked');
    expect(text(fixture)).toContain('Revoked');
    expect(
      fixture.nativeElement.querySelector('[data-test=copy-invite]'),
    ).toBeNull();
  });

  it('lists accepted guests and removes one', async () => {
    const { fixture, source, click, settle } = mount({
      invites: [{ inviteID: 'mi_3', status: 'accepted' }],
      guests: [{ contactID: 'c9', name: 'Bob' }],
      limit: 20,
    });
    await settle();
    expect(text(fixture)).toContain('Bob');
    expect(text(fixture)).toContain('Accepted');
    // Removing the guest, not revoking the used link, is the action here.
    expect(
      fixture.nativeElement.querySelector('[data-test=revoke-invite]'),
    ).toBeNull();
    await click('remove-guest');
    expect(source.removeGuest).toHaveBeenCalledWith(
      'rc8zf4',
      'c9',
      expect.anything(),
    );
    expect(text(fixture)).toContain('Guest removed');
  });

  it('shows the link as text when the clipboard is blocked', async () => {
    const { fixture, click, settle, writeText } = mount();
    writeText.mockRejectedValueOnce(new Error('blocked'));
    await settle();
    await click('create-guest-invite');
    expect(text(fixture)).toContain('Copy the link below');
  });

  it('reports a failed create and an unavailable list', async () => {
    const { fixture, source, click, settle } = mount(new Error('down'));
    await settle();
    expect(text(fixture)).toContain('The guest list is not available');
    source.create.mockRejectedValueOnce(new Error('x'));
    await click('create-guest-invite');
    expect(text(fixture)).toContain('could not be created');
  });
});
