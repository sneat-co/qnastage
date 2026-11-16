import { DemoPlanningApi } from './demo-planning';

const code = (err: unknown) =>
  (err as { error?: { error?: { code?: string } } }).error?.error?.code;

async function published(minutesAhead: number) {
  const api = new DemoPlanningApi();
  const s = api.shows[0];
  api.shows[0] = {
    ...s,
    start: new Date(Date.now() + minutesAhead * 60_000).toISOString(),
  };
  await api.publishShow({ spaceID: s.spaceID, showID: s.id });
  return { api, ref: { spaceID: s.spaceID, showID: s.id } };
}

describe('DemoPlanningApi.startShow (like start_show)', () => {
  it('goes live from 30 minutes before the start, and a repeat answers as it is', async () => {
    const { api, ref } = await published(20);
    expect((await api.startShow(ref)).state).toBe('live');
    expect((await api.startShow(ref)).state).toBe('live');
  });

  it('refuses too early, too late, a plan and a cancelled show with invalid_state', async () => {
    const early = await published(45);
    await expect(early.api.startShow(early.ref)).rejects.toSatisfy(
      (e) => code(e) === 'invalid_state',
    );
    const late = await published(-25 * 60);
    await expect(late.api.startShow(late.ref)).rejects.toSatisfy(
      (e) => code(e) === 'invalid_state',
    );
    const api = new DemoPlanningApi();
    const plan = { spaceID: 'demo-studio', showID: api.shows[1].id };
    await expect(api.startShow(plan)).rejects.toSatisfy(
      (e) => code(e) === 'invalid_state',
    );
    const c = await published(20);
    await c.api.cancelShow(c.ref);
    await expect(c.api.startShow(c.ref)).rejects.toSatisfy(
      (e) => code(e) === 'invalid_state',
    );
  });

  it('answers no_calendar_entry without a start, and show_not_found for an unknown show', async () => {
    const api = new DemoPlanningApi();
    api.shows[1] = { ...api.shows[1], state: 'scheduled' };
    await expect(
      api.startShow({ spaceID: 'demo-studio', showID: api.shows[1].id }),
    ).rejects.toSatisfy((e) => code(e) === 'no_calendar_entry');
    await expect(
      api.startShow({ spaceID: 'demo-studio', showID: 'sh_nope' }),
    ).rejects.toSatisfy((e) => code(e) === 'show_not_found');
  });
});
