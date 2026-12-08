import { TestBed } from '@angular/core/testing';
import { DOCUMENT } from '@angular/common';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HostGuestsComponent } from './host-guests.component';
import { QNASTAGE_PLANNING_DIALOGS } from '../planning/planning-dialogs';
import { GuestInviteSource, type ShowGuests } from './guest-invite-source';

const qnastageHttpError = (status: number, code: string) => ({
  status,
  error: { error: { code, message: 'x' } },
});

function mount(
  initial: ShowGuests | Error = {
    invites: [],
    guests: [],
    limit: 20,
    stageRev: 1,
  },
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
  const setGuestStage = vi.fn<
    (
      code: string,
      contactID: string,
      onStage: boolean,
      rev: number,
    ) => Promise<{
      contactID: string;
      onStage: boolean;
      rev: number;
      broadcast: 'yes';
    }>
  >(async (_c, id, onStage) => ({
    contactID: id,
    onStage,
    rev: 2,
    broadcast: 'yes' as const,
  }));
  Object.assign(source, { setGuestStage });
  const confirm = vi.fn(async () => true);
  const writeText = vi.fn(async () => undefined);
  Object.defineProperty(navigator, 'clipboard', {
    value: { writeText },
    configurable: true,
  });
  TestBed.configureTestingModule({
    imports: [HostGuestsComponent],
    providers: [
      { provide: GuestInviteSource, useValue: source },
      { provide: QNASTAGE_PLANNING_DIALOGS, useValue: { confirm } },
    ],
  });
  const fixture = TestBed.createComponent(HostGuestsComponent);
  fixture.componentRef.setInput('code', 'rc8zf4');
  fixture.componentRef.setInput('publicPath', '/ask/alex/2026-12-20');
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
  const setCurrent = (c: ShowGuests) => {
    current = c;
  };
  return {
    fixture,
    source,
    click,
    settle,
    writeText,
    origin,
    setGuestStage,
    confirm,
    setCurrent,
  };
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
    fixture.componentRef.setInput('publicPath', '/ask/alex/2026-12-20');
    fixture.detectChanges();
    await settle();
    expect(text(fixture)).toContain('No guests yet.');
    await click('create-guest-invite');
    expect(source.create).toHaveBeenCalledWith('rc8zf4', expect.anything());
    const url = `${origin}/ask/alex/2026-12-20?invite=mi_1&pin=p1`;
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
      stageRev: 1,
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
    const { fixture, source, click, settle, confirm } = mount({
      invites: [{ inviteID: 'mi_3', status: 'accepted' }],
      guests: [
        { contactID: 'c9', name: 'Bob', onStage: false, broadcast: 'absent' },
      ],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    expect(text(fixture)).toContain('Bob');
    expect(text(fixture)).toContain('Accepted');
    // Removing the guest, not revoking the used link, is the action here.
    expect(
      fixture.nativeElement.querySelector('[data-test=revoke-invite]'),
    ).toBeNull();
    await click('remove-guest');
    expect(confirm).toHaveBeenCalledWith(
      expect.objectContaining({
        message: 'Removing is permanent for this show',
      }),
    );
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

const G = (over: Record<string, unknown> = {}) => ({
  contactID: 'c9',
  name: 'Bob',
  onStage: false,
  broadcast: 'absent' as const,
  ...over,
});

describe('guest stage and consent', () => {
  it('shows the consent state and the waiting note', async () => {
    const { fixture, settle } = mount({
      invites: [],
      guests: [G(), G({ contactID: 'c2', name: 'Ann', broadcast: 'yes' })],
      limit: 20,
      stageRev: 3,
    });
    await settle();
    const t = text(fixture);
    expect(t).toContain('Agreed to broadcast');
    expect(t).toContain('Waiting for consent');
    expect(t).toContain('will not appear on the stream until they agree');
  });

  it('does not remove when the confirmation is declined', async () => {
    const { source, click, settle, confirm } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    confirm.mockResolvedValueOnce(false);
    await settle();
    await click('remove-guest');
    expect(source.removeGuest).not.toHaveBeenCalled();
  });

  it('moves participant controls between lanes after the server confirms a stage change', async () => {
    const bob = G({ onStage: true, broadcast: 'yes' });
    const mira = G({ contactID: 'c10', name: 'Mira' });
    const initial = {
      invites: [],
      guests: [bob, mira],
      limit: 20,
      stageRev: 7,
    };
    const { fixture, settle, setCurrent, setGuestStage } = mount(initial);
    setGuestStage.mockImplementationOnce(
      async (_code, contactID, onStage, rev) => {
        setCurrent({
          ...initial,
          guests: [bob, { ...mira, onStage }],
          stageRev: rev + 1,
        });
        return { contactID, onStage, rev: rev + 1, broadcast: 'yes' };
      },
    );
    await settle();
    const stage = fixture.nativeElement.querySelector(
      'section[aria-label="On stage"]',
    );
    const backstage = fixture.nativeElement.querySelector(
      'section[aria-label="Backstage"]',
    );
    expect(stage.textContent).toContain('Bob');
    expect(backstage.textContent).toContain('Mira');
    backstage.querySelector('[data-test="toggle-stage"]').click();
    await settle();
    expect(setGuestStage).toHaveBeenCalledWith(
      'rc8zf4',
      'c10',
      true,
      7,
      expect.anything(),
    );
    expect(stage.textContent).toContain('Mira');
    expect(backstage.textContent).toContain('Nobody is backstage.');
  });

  it('puts a guest on stage with the current revision', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 7,
    });
    await settle();
    expect(text(fixture)).toContain('Put on stage');
    await click('toggle-stage');
    expect(setGuestStage).toHaveBeenCalledWith(
      'rc8zf4',
      'c9',
      true,
      7,
      expect.anything(),
    );
    expect(text(fixture)).toContain('Bob is on stage.');
  });

  it('takes a guest off stage', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G({ onStage: true, broadcast: 'yes' })],
      limit: 20,
      stageRev: 4,
    });
    await settle();
    expect(text(fixture)).toContain('Take off stage');
    await click('toggle-stage');
    expect(setGuestStage).toHaveBeenCalledWith(
      'rc8zf4',
      'c9',
      false,
      4,
      expect.anything(),
    );
  });

  it('refetches and retries once on stale', async () => {
    const { fixture, click, settle, setGuestStage, source, setCurrent } = mount(
      {
        invites: [],
        guests: [G()],
        limit: 20,
        stageRev: 1,
      },
    );
    await settle();
    setCurrent({ invites: [], guests: [G()], limit: 20, stageRev: 5 });
    setGuestStage.mockRejectedValueOnce(qnastageHttpError(409, 'stale'));
    await click('toggle-stage');
    expect(setGuestStage).toHaveBeenCalledTimes(2);
    expect(setGuestStage.mock.calls[1][3]).toBe(5);
    expect(source.list).toHaveBeenCalledTimes(3);
    expect(text(fixture)).toContain('Bob is on stage.');
    expect(
      fixture.nativeElement.querySelector('[data-test=guests-problem]'),
    ).toBeNull();
  });

  it('stops after a second stale', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    setGuestStage.mockRejectedValue(qnastageHttpError(409, 'stale'));
    await click('toggle-stage');
    expect(setGuestStage).toHaveBeenCalledTimes(2);
    expect(text(fixture)).toContain('kept changing');
  });

  it('says the stage is full', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    setGuestStage.mockRejectedValueOnce(qnastageHttpError(409, 'stage_full'));
    await click('toggle-stage');
    expect(text(fixture)).toContain(
      'at most 6 people can be on air (host, callers and guests together)',
    );
  });

  it('says guests go on stage once the show is live', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    setGuestStage.mockRejectedValueOnce(
      qnastageHttpError(409, 'invalid_state'),
    );
    await click('toggle-stage');
    expect(text(fixture)).toContain(
      'Guests can go on stage once the show is live.',
    );
  });

  it('treats a plain 404 as a generic error, not a lost guest', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    setGuestStage.mockRejectedValueOnce(qnastageHttpError(404, 'not_found'));
    await click('toggle-stage');
    expect(text(fixture)).not.toContain('no longer a guest');
    expect(setGuestStage).toHaveBeenCalledTimes(1);
  });

  it('says the person is no longer a guest on guest_not_found', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    setGuestStage.mockRejectedValueOnce(
      qnastageHttpError(404, 'guest_not_found'),
    );
    await click('toggle-stage');
    expect(text(fixture)).toContain('no longer a guest');
  });

  it('shows a busy state while the change is in flight', async () => {
    const { fixture, click, settle, setGuestStage } = mount({
      invites: [],
      guests: [G()],
      limit: 20,
      stageRev: 1,
    });
    await settle();
    let release!: () => void;
    setGuestStage.mockImplementationOnce(
      () =>
        new Promise((r) => {
          release = () =>
            r({ contactID: 'c9', onStage: true, rev: 2, broadcast: 'yes' });
        }),
    );
    await click('toggle-stage');
    expect(
      fixture.nativeElement.querySelector('[data-test=stage-busy]'),
    ).toBeTruthy();
    expect(
      (
        fixture.nativeElement.querySelector(
          '[data-test=toggle-stage]',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    release();
    await settle();
    expect(
      fixture.nativeElement.querySelector('[data-test=stage-busy]'),
    ).toBeNull();
  });
});
