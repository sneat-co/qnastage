import { firstValueFrom } from 'rxjs';
import {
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

  it('answers the current status for a question in the wrong status, and fails on request', async () => {
    const show = new DemoHostShow('live', 'host', 'present');
    expect((await show.finish(body('qa2'))).status).toBe('approved');
    await expect(show.present(body('qa2'))).rejects.toMatchObject({
      status: 503,
    });
  });

  it('refuses commands after End, and keeps a close final', async () => {
    const ended = new DemoHostShow('ended', 'host', null);
    await expect(ended.approve(body('qw1'))).rejects.toMatchObject({
      status: 409,
    });
    const closed = new DemoHostShow('closed', 'host', null);
    expect(
      (
        await closed.setSubmissions({
          code: 'k7f2xm',
          submissions: 'open',
          requestID: 'r',
        })
      ).submissions,
    ).toBe('closed');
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
