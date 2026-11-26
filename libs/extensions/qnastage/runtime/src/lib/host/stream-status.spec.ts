import { describe, expect, it } from 'vitest';
import {
  endpointHost,
  endpointStatuses,
  lineText,
  nextLines,
} from './stream-status';

function must<T>(v: T | undefined): T {
  if (v === undefined) throw new Error('missing');
  return v;
}

const ids = {
  landscape: '6f1c3e2a-4444-5aaa-8bbb-0123456789ab',
  portrait: '6f1c3e2a-5555-5aaa-8bbb-0123456789ab',
};

describe('Studio destination status line (A15)', () => {
  it('follows each instance through the real event sequence', () => {
    let lines = nextLines({}, ids, 'live-streaming-started', {
      instanceId: ids.landscape,
    });
    expect(lines.landscape?.state).toBe('started');
    lines = nextLines(lines, ids, 'live-streaming-updated', {
      state: 'connected',
      instanceId: ids.landscape,
    });
    lines = nextLines(lines, ids, 'live-streaming-updated', {
      state: 'interrupted',
      instanceId: ids.portrait,
    });
    expect(lineText(must(lines.landscape))).toBe('Landscape: live');
    expect(lineText(must(lines.portrait))).toBe(
      'Vertical: interrupted, reconnecting',
    );
    lines = nextLines(lines, ids, 'nonfatal-error', {
      action: 'nonfatal-error',
      type: 'live-streaming-warning',
      warningMsg:
        'rtmp-warning: Error from RTMP url: rtmp://a.test:1936/live/SECRETKEY',
      details: {
        instanceId: ids.portrait,
        endpoints: ['rtmp://a.test:1936/live/SECRETKEY', 'nonsense', 7],
      },
    });
    expect(lines.portrait).toEqual({
      orientation: 'portrait',
      state: 'warning',
      endpoints: ['a.test:1936'],
    });
    expect(lineText(must(lines.portrait))).toBe(
      'Vertical: a destination failed (a.test:1936)',
    );
    expect(JSON.stringify(lines)).not.toContain('SECRET');
    lines = nextLines(lines, ids, 'live-streaming-stopped', {
      instanceId: ids.landscape,
    });
    expect(lineText(must(lines.landscape))).toBe('Landscape: stopped');
  });
  it('ignores other instances, unknown states and events', () => {
    const lines = nextLines({}, ids, 'live-streaming-started', {
      instanceId: 'other',
    });
    expect(lines).toEqual({});
    expect(
      nextLines({}, undefined, 'live-streaming-started', {
        instanceId: ids.landscape,
      }),
    ).toEqual({});
    expect(
      nextLines({}, ids, 'live-streaming-updated', {
        state: 'weird',
        instanceId: ids.landscape,
      }),
    ).toEqual({});
    expect(
      nextLines({}, ids, 'live-streaming-other', { instanceId: ids.landscape }),
    ).toEqual({});
    const failed = nextLines({}, ids, 'live-streaming-error', {
      instanceId: ids.landscape,
      errorMsg: 'rtmp://a/key=secret',
    });
    expect(failed).toEqual({
      landscape: { orientation: 'landscape', state: 'error' },
    });
    expect(lineText(must(failed.landscape))).toBe(
      'Landscape: the stream failed',
    );
    expect(
      nextLines({}, ids, 'nonfatal-error', {
        type: 'live-streaming-warning',
        details: { instanceId: ids.landscape },
      }).landscape?.endpoints,
    ).toEqual([]);
    expect(
      nextLines(
        {},
        { landscape: ids.landscape },
        'live-streaming-started',
        null,
      ),
    ).toEqual({});
  });
  it('hears a warning only as nonfatal-error of type live-streaming-warning', () => {
    expect(
      nextLines({}, ids, 'nonfatal-error', {
        type: 'screen-share-error',
        details: { instanceId: ids.landscape },
      }),
    ).toEqual({});
    // daily-js 0.94 has no live-streaming-warning event.
    expect(
      nextLines({}, ids, 'live-streaming-warning', {
        details: { instanceId: ids.landscape },
      }),
    ).toEqual({});
    // Without an instance it belongs to the only stream; with two, to none.
    const one = { landscape: ids.landscape };
    expect(
      nextLines({}, one, 'nonfatal-error', { type: 'live-streaming-warning' })
        .landscape?.state,
    ).toBe('warning');
    expect(
      nextLines({}, ids, 'nonfatal-error', { type: 'live-streaming-warning' }),
    ).toEqual({});
  });

  it('keeps one destination interrupted while its sibling reports connected', () => {
    const update = (state: string, endpoint: string) => ({
      instanceId: ids.landscape,
      state,
      endpoint: { endpoint },
    });
    let lines = nextLines({}, ids, 'live-streaming-started', {
      instanceId: ids.landscape,
    });
    lines = nextLines(
      lines,
      ids,
      'live-streaming-updated',
      update('interrupted', 'rtmps://a.rtmp.youtube.com/live2/SECRETKEY'),
    );
    lines = nextLines(
      lines,
      ids,
      'live-streaming-updated',
      update('connected', 'rtmp://twitch.test/live/SECRETKEY'),
    );
    expect(lines.landscape?.state).toBe('interrupted');
    expect(JSON.stringify(lines)).not.toContain('SECRET');
    // A warning in between keeps what each destination last said.
    lines = nextLines(lines, ids, 'nonfatal-error', {
      type: 'live-streaming-warning',
      details: { instanceId: ids.landscape },
    });
    lines = nextLines(
      lines,
      ids,
      'live-streaming-updated',
      update('connected', 'rtmp://twitch.test/live/SECRETKEY'),
    );
    expect(lines.landscape?.state).toBe('interrupted');
    lines = nextLines(
      lines,
      ids,
      'live-streaming-updated',
      update('connected', 'rtmps://a.rtmp.youtube.com/live2/SECRETKEY'),
    );
    expect(lines.landscape?.state).toBe('connected');
    // A restart forgets the destinations.
    lines = nextLines(lines, ids, 'live-streaming-started', {
      instanceId: ids.landscape,
    });
    expect(lines.landscape).toEqual({
      orientation: 'landscape',
      state: 'started',
    });
    // An endpoint that is neither host:port nor a plain name is not kept.
    lines = nextLines(
      lines,
      ids,
      'live-streaming-updated',
      update('interrupted', 'https://x.test/a?key=SECRET'),
    );
    expect(lines.landscape).toEqual({
      orientation: 'landscape',
      state: 'interrupted',
    });
  });

  it('retains a destination warning until its own ingest reconnects', () => {
    const start = nextLines({}, ids, 'nonfatal-error', {
      type: 'live-streaming-warning',
      instanceId: ids.landscape,
      details: { endpoints: ['rtmp://failed.test/live/SECRET'] },
    });
    const update = (lines: typeof start, endpoint: string) =>
      nextLines(lines, ids, 'live-streaming-updated', {
        state: 'connected',
        instanceId: ids.landscape,
        endpoint: { endpoint },
      });

    const sibling = update(start, 'rtmps://working.test/live/SECRET');
    expect(sibling.landscape?.state).toBe('warning');
    expect(endpointStatuses(must(sibling.landscape))).toEqual([
      { host: 'failed.test', state: 'warning' },
      { host: 'working.test', state: 'connected' },
    ]);
    expect(update(sibling, 'UNTRUSTED_PLAIN_KEY')).toEqual(sibling);
    const restored = update(sibling, 'rtmp://failed.test/live/SECRET');
    expect(restored.landscape?.state).toBe('connected');
    expect(endpointStatuses(must(restored.landscape))).toEqual([
      { host: 'failed.test', state: 'connected' },
      { host: 'working.test', state: 'connected' },
    ]);
  });

  it('keeps only host:port of RTMP endpoints', () => {
    expect(endpointHost('rtmps://a.rtmp.youtube.com/live2/key')).toBe(
      'a.rtmp.youtube.com',
    );
    expect(endpointHost('https://x.test/a')).toBeUndefined();
    expect(endpointHost('not a url')).toBeUndefined();
    expect(endpointHost(undefined)).toBeUndefined();
  });
});
