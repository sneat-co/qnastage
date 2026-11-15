import { firstValueFrom } from 'rxjs';
import {
  type HostSource,
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  ASKSTAGE_HOST_SOURCE,
} from '@sneat/extension-askstage';
import { DemoHostShow, provideDemoHostSourceIfAsked } from './demo-host-source';

const at = (pathname: string, search: string, hostname = 'localhost') => ({
  hostname,
  pathname,
  search,
});
const body = (questionID: string) => ({
  code: 'k7f2xm',
  questionID,
  requestID: 'r',
});

describe('provideDemoHostSourceIfAsked', () => {
  it('is off unless localhost, /host/{code} and ?demo all hold', () => {
    expect(provideDemoHostSourceIfAsked(undefined)).toEqual([]);
    expect(
      provideDemoHostSourceIfAsked(at('/host/k7f2xm', '?demo', 'askstage.tv')),
    ).toEqual([]);
    expect(provideDemoHostSourceIfAsked(at('/k7f2xm', '?demo'))).toEqual([]);
    expect(provideDemoHostSourceIfAsked(at('/host/k7f2xm', ''))).toEqual([]);
  });

  it('provides one show for the staff and the public board, and a signed-in viewer', async () => {
    const p = provideDemoHostSourceIfAsked(
      at('/host/k7f2xm', '?demo&as=moderator'),
    ) as {
      provide: unknown;
      useValue: unknown;
    }[];
    expect(p.map((x) => x.provide)).toEqual([
      ASKSTAGE_HOST_SOURCE,
      ASKSTAGE_AUDIENCE_SOURCE,
      ASKSTAGE_AUDIENCE_VIEWER,
    ]);
    const show = p[0].useValue as DemoHostShow;
    expect(p[1].useValue).toBe(show.audience);
    expect((await show.board('k7f2xm')).role).toBe('moderator');
    const viewer = p[2].useValue as {
      signedIn: import('rxjs').Observable<boolean>;
    };
    expect(await firstValueFrom(viewer.signedIn)).toBe(true);
  });

  it('can act as a signed-out viewer', async () => {
    const p = provideDemoHostSourceIfAsked(
      at('/host/k7f2xm', '?demo&as=signedout'),
    ) as {
      useValue: { signedIn: import('rxjs').Observable<boolean> };
    }[];
    expect(await firstValueFrom(p[2].useValue.signedIn)).toBe(false);
  });
});

describe('DemoHostShow', () => {
  it('moves an approved question onto the public list at a new version', async () => {
    const show = new DemoHostShow('live', 'host', null);
    const before = await show.board('k7f2xm');
    expect(before.queue).toHaveLength(4);
    const a = await show.approve(body('qw1'));
    expect(a.status).toBe('approved');
    const after = await show.board('k7f2xm');
    expect(after.v).toBe(before.v + 1);
    expect(after.queue.map((q) => q.id)).not.toContain('qw1');
    const list = await show.audience.board('k7f2xm').list(after.v);
    expect(list.entries?.some((e) => e.id === 'qw1' && e.text)).toBe(true);
  });

  it('strips a hidden question from the public list and raises removedAt', async () => {
    const show = new DemoHostShow('live', 'host', null);
    await show.hide(body('qa2'));
    const s = await show.board('k7f2xm');
    expect(s.removedAt).toBe(s.v);
    const list = await show.audience.board('k7f2xm').list(s.v);
    expect(list.entries?.find((e) => e.id === 'qa2')).toEqual({
      id: 'qa2',
      n: 2,
      hidden: true,
    });
  });

  it('hides an approved, an on-air and an answered question; hiding the on-air one takes it off air', async () => {
    const show = new DemoHostShow('live', 'host', null);
    expect((await show.hide(body('qa7'))).status).toBe('hidden'); // finished
    expect((await show.hide(body('qa1'))).status).toBe('hidden'); // presenting
    const s = await show.board('k7f2xm');
    expect(s.current).toBeUndefined();
    const list = await show.audience.board('k7f2xm').list(s.v);
    expect(list.current).toBeUndefined();
    expect(list.statusOf?.['qa1']).toBe('h');
  });

  it('presents over the on-air question: the current one is finished in the same step', async () => {
    const show = new DemoHostShow('live', 'host', null);
    expect((await show.present(body('qa2'))).status).toBe('presenting');
    const s = await show.board('k7f2xm');
    expect(s.current).toBe('qa2');
    const list = await show.audience.board('k7f2xm').list(s.v);
    expect(list.statusOf?.['qa1']).toBe('f');
    expect(list.statusOf?.['qa2']).toBe('p');
  });

  it('reopens a pause any number of times', async () => {
    const show = new DemoHostShow('paused', 'host', null);
    // Each change sends the rev the board shows, as the dashboard does.
    const set = async (submissions: 'open' | 'paused') => {
      const { rev } = await show.board('k7f2xm');
      return show.setSubmissions({
        code: 'k7f2xm',
        rev,
        submissions,
        requestID: 'r',
      });
    };
    for (let i = 0; i < 3; i++) {
      expect((await set('open')).submissions).toBe('open');
      expect((await set('paused')).submissions).toBe('paused');
    }
  });

  it('refuses a change from an older rev as stale, like the server', async () => {
    const show = new DemoHostShow('live', 'host', null);
    const { rev } = await show.board('k7f2xm');
    const send = (submissions: 'open' | 'paused' | 'closed') =>
      show.setSubmissions({ code: 'k7f2xm', rev, submissions, requestID: 'r' });
    expect((await send('paused')).submissions).toBe('paused');
    await expect(send('closed')).rejects.toMatchObject({
      status: 409,
      error: { error: { code: 'stale' } },
    });
    // Asking for the current state answers it, whatever rev.
    expect((await send('paused')).submissions).toBe('paused');
  });

  it('uses neutral labels for names, never person-like ones', async () => {
    const show = new DemoHostShow('live', 'host', null);
    const s = await show.board('k7f2xm');
    const list = await show.audience.board('k7f2xm').list(s.v);
    for (const n of [
      ...s.queue.map((q) => q.name),
      ...(list.entries ?? []).map((e) => e.name ?? ''),
    ])
      expect(n).toMatch(/^Viewer \d+$/);
    const p = provideDemoHostSourceIfAsked(
      at('/host/k7f2xm', '?demo&as=moderator'),
    ) as { useValue: { displayName: import('rxjs').Observable<string> } }[];
    expect(await firstValueFrom(p[2].useValue.displayName)).toBe(
      'Demo moderator',
    );
  });

  it('answers the current status for a question in the wrong status, and fails on request', async () => {
    const show = new DemoHostShow('live', 'host', 'present');
    expect((await show.finish(body('qa2'))).status).toBe('approved');
    await expect(show.present(body('qa2'))).rejects.toMatchObject({
      status: 503,
    });
  });

  it('refuses commands after End (but Hide), and keeps a close final', async () => {
    const ended = new DemoHostShow('ended', 'host', null);
    await expect(ended.approve(body('qw1'))).rejects.toMatchObject({
      status: 409,
    });
    const closed = new DemoHostShow('closed', 'host', null);
    expect(
      (
        await closed.setSubmissions({
          code: 'k7f2xm',
          rev: (await closed.board('k7f2xm')).rev,
          submissions: 'open',
          requestID: 'r',
        })
      ).submissions,
    ).toBe('closed');
  });

  const show = (code = 'k7f2xm') => ({ code, requestID: 'r' });
  // Called through the interface: the demo ignores the body.
  const api = (x: DemoHostShow): HostSource => x;
  const ids = { spaceID: 'demo-space', showID: 'sh_demo' };

  it('planning: a private show with no date yet and no questions; publish needs a date', async () => {
    const d = new DemoHostShow('planning', 'host', null);
    const b = await d.board('k7f2xm');
    expect(b.state).toBe('planning');
    expect(b.header.start).toBeUndefined();
    expect(b.queue).toHaveLength(0);
    await expect(api(d).publish(show())).rejects.toMatchObject({ status: 409 });
    expect(
      (await d.setDate({ ...show(), start: '2026-11-20T18:00:00Z' })).state,
    ).toBe('planning'); // setting a date does not publish
    expect((await d.board('k7f2xm')).header.start).toBe('2026-11-20T18:00:00Z');
    expect((await api(d).publish(show())).state).toBe('scheduled');
  });

  it('walks scheduled → live → ending, with no way back', async () => {
    const d = new DemoHostShow('scheduled', 'host', null);
    await expect(api(d).end(show())).rejects.toMatchObject({ status: 409 });
    expect((await api(d).start(show())).state).toBe('live');
    await expect(api(d).cancel(ids)).rejects.toMatchObject({ status: 409 });
    expect((await api(d).end(show())).state).toBe('ending');
    await expect(api(d).start(show())).rejects.toMatchObject({ status: 409 });
  });

  it('cancels only from scheduled, for good; deletes only a planning show', async () => {
    const d = new DemoHostShow('scheduled', 'host', null);
    expect((await api(d).cancel(ids)).show.state).toBe('cancelled');
    await expect(api(d).start(show())).rejects.toMatchObject({ status: 409 });
    await expect(api(d).deleteShow(show())).rejects.toMatchObject({
      status: 409,
    });
    const p = new DemoHostShow('planning', 'host', null);
    expect((await api(p).deleteShow(show())).deleted).toBe(true);
    await expect(p.board('k7f2xm')).rejects.toMatchObject({ status: 404 });
  });

  it('opens a cancelled show read-only, and keeps Hide after End', async () => {
    expect(
      (await new DemoHostShow('cancelled', 'host', null).board('k7f2xm')).state,
    ).toBe('cancelled');
    const ended = new DemoHostShow('ended', 'host', null);
    expect((await ended.hide(body('qa2'))).status).toBe('hidden');
  });

  it('refuses the staff board as asked', async () => {
    await expect(
      new DemoHostShow('forbidden', 'host', null).board('k7f2xm'),
    ).rejects.toMatchObject({ status: 403 });
    await expect(
      new DemoHostShow('notfound', 'host', null).board('k7f2xm'),
    ).rejects.toMatchObject({ status: 404 });
  });
});
