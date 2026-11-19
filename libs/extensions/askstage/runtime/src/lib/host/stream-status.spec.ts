import { describe, expect, it } from 'vitest';
import { endpointHost, lineText, nextLines } from './stream-status';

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
    lines = nextLines(lines, ids, 'live-streaming-warning', {
      action: 'nonfatal-error',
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
      nextLines({}, ids, 'live-streaming-warning', {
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
  it('keeps only host:port of RTMP endpoints', () => {
    expect(endpointHost('rtmps://a.rtmp.youtube.com/live2/key')).toBe(
      'a.rtmp.youtube.com',
    );
    expect(endpointHost('https://x.test/a')).toBeUndefined();
    expect(endpointHost('not a url')).toBeUndefined();
    expect(endpointHost(undefined)).toBeUndefined();
  });
});
