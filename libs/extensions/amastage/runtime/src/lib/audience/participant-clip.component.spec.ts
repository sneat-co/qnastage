import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { SneatApiService } from '@sneat/api';
import { ParticipantClipComponent } from './participant-clip.component';
import {
  AMASTAGE_PARTICIPANT_CLIPS,
  ParticipantClipApi,
  hasParticipantClipConfig,
} from './participant-clip-api';
import { ParticipantRecording, CLIP_MIME } from './participant-recording';

const code = 'abcd12',
  uploadID = 'up_' + 'a'.repeat(20),
  checkID = 'at_' + 'b'.repeat(20);
const cap = {
  url: 'https://uploads.test/take',
  method: 'PUT',
  expiresAt: new Date(Date.now() + 500_000).toISOString(),
};
const take = {
  clip: new Blob(['clip'], { type: 'video/mp4' }),
  still: new Blob(['still'], { type: 'image/jpeg' }),
};
const cfg = {
  eligible: () => true,
  uploadOrigin: 'https://uploads.test',
  aiSuggestions: false,
};
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});
function setup(supported = true) {
  vi.stubGlobal('isSecureContext', true);
  vi.stubGlobal('MediaRecorder', {
    isTypeSupported: (s: string) => supported && s === CLIP_MIME,
  });
  Object.defineProperty(navigator, 'mediaDevices', {
    value: { getUserMedia: vi.fn() },
    configurable: true,
  });
  vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:local');
  vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined);
  const checked = { uploadID, checkID, state: 'checked', seconds: 3 };
  const api = {
    choose: vi.fn().mockResolvedValue({ uploadID, clip: cap, still: cap }),
    upload: vi.fn().mockResolvedValue(undefined),
    check: vi.fn().mockResolvedValue(checked),
    discard: vi.fn().mockResolvedValue({ done: true }),
    send: vi.fn().mockResolvedValue({ id: 'question' }),
  };
  const capture = vi
    .spyOn(ParticipantRecording.prototype, 'start')
    .mockImplementation(async (_video, complete, _fail, started) => {
      started();
      complete(take);
    });
  TestBed.configureTestingModule({
    imports: [ParticipantClipComponent],
    providers: [
      { provide: AMASTAGE_PARTICIPANT_CLIPS, useValue: cfg },
      { provide: ParticipantClipApi, useValue: api },
    ],
  });
  const fix = TestBed.createComponent(ParticipantClipComponent);
  let current = true;
  fix.componentRef.setInput('visit', { code, current: () => current });
  fix.componentRef.setInput('initialName', 'Ada');
  fix.detectChanges();
  const host = fix.nativeElement as HTMLElement;
  const button = (s: string) =>
    [...host.querySelectorAll<HTMLElement>('ion-button')].find(
      (x) => x.textContent?.trim() === s,
    );
  async function click(s: string) {
    button(s)?.click();
    await fix.whenStable();
    fix.detectChanges();
  }
  function consent() {
    host.querySelector<HTMLInputElement>('input[type=checkbox]')?.click();
    fix.detectChanges();
  }
  return {
    fix,
    host,
    button,
    click,
    consent,
    api,
    capture,
    lose: () => {
      current = false;
    },
  };
}
describe('Participant video question', () => {
  it('requires consent, permits local retake, then checks and sends the exact take with a fixed retry identity', async () => {
    const { fix, host, button, click, consent, api, capture } = setup();
    expect(host.textContent).toContain('creator may play');
    await click('Start recording');
    expect(capture).not.toHaveBeenCalled();
    consent();
    await click('Start recording');
    await click('Discard and retake');
    expect(api.choose).not.toHaveBeenCalled();
    await click('Start recording');
    await click('Use this clip');
    expect(api.upload).toHaveBeenCalledTimes(2);
    expect(api.check).toHaveBeenCalledWith(code, uploadID);
    expect((button('Send video question') as HTMLButtonElement).disabled).toBe(
      true,
    );
    await click('Send video question');
    expect(api.send).not.toHaveBeenCalled();
    const text = host.querySelector('textarea');
    if (!text) throw new Error('Expected reviewed clip text field');
    text.value = 'What happens next?';
    text.dispatchEvent(new Event('input'));
    fix.detectChanges();
    api.send.mockRejectedValueOnce(Error('lost response'));
    await click('Send video question');
    expect(text.disabled).toBe(true);
    const sent = vi.fn();
    fix.componentInstance.submitted.subscribe(sent);
    await click('Send video question');
    expect(api.send.mock.calls[0]).toEqual([
      code,
      uploadID,
      checkID,
      expect.any(String),
      'What happens next?',
      'Ada',
    ]);
    expect(api.send.mock.calls[1]).toEqual(api.send.mock.calls[0]);
    expect(sent).toHaveBeenCalledOnce();
  });
  it('withholds send after mismatched or legacy check and discards only the original draft', async () => {
    const { api, button, click, consent } = setup();
    consent();
    await click('Start recording');
    api.check.mockResolvedValue({ state: 'checked', seconds: 3 });
    await click('Use this clip');
    expect(button('Send video question')).toBeUndefined();
    await click('Discard and retake');
    expect(api.discard).toHaveBeenCalledWith(code, uploadID);
  });
  it('suppresses every later network step when the account changes during upload', async () => {
    const { api, click, consent, lose } = setup();
    consent();
    await click('Start recording');
    api.upload.mockImplementationOnce(async () => lose());
    await click('Use this clip');
    expect(api.upload).toHaveBeenCalledTimes(1);
    expect(api.check).not.toHaveBeenCalled();
  });
  it('keeps a typed fallback without camera prompts when H.264 and AAC are unsupported', () => {
    const { host, button, capture } = setup(false);
    expect(host.textContent).toContain('still type');
    expect(button('Start recording')).toBeUndefined();
    expect(capture).not.toHaveBeenCalled();
  });
});

describe('Participant clip HTTP boundary', () => {
  it('writes only signed, unexpired PUT capabilities at the configured private origin, without credentials or redirects', async () => {
    const fetcher = vi.fn().mockResolvedValue({ ok: true });
    vi.stubGlobal('fetch', fetcher);
    const post = vi.fn().mockReturnValue(of({}));
    TestBed.configureTestingModule({
      providers: [
        { provide: AMASTAGE_PARTICIPANT_CLIPS, useValue: cfg },
        { provide: SneatApiService, useValue: { post } },
      ],
    });
    const api = TestBed.inject(ParticipantClipApi),
      signal = new AbortController().signal;
    for (const bad of [
      { url: 'https://other.test/file' },
      { url: 'https://user@uploads.test/file' },
      { method: 'GET' },
      { expiresAt: 'invalid' },
      { headers: { Authorization: 'test' } },
    ]) {
      await expect(
        api.upload({ ...cap, ...bad }, take.clip, signal),
      ).rejects.toThrow();
    }
    expect(fetcher).not.toHaveBeenCalled();
    await api.upload(cap, take.clip, signal);
    expect(fetcher.mock.calls[0][1]).toMatchObject({
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      body: take.clip,
    });
    await api.choose(code, 'choose-id');
    await api.check(code, uploadID);
    await api.discard(code, uploadID);
    await api.send(code, uploadID, checkID, 'send-id', 'Q?', 'Ada');
    expect(post.mock.calls).toEqual([
      ['amastage/video_choose', { code, requestID: 'choose-id' }],
      ['amastage/video_check', { code, uploadID }],
      ['amastage/video_discard', { code, uploadID }],
      [
        'amastage/video_send',
        {
          code,
          uploadID,
          checkID,
          requestID: 'send-id',
          text: 'Q?',
          displayName: 'Ada',
        },
      ],
    ]);
  });
});

describe('Participant recording capability', () => {
  it('requires a valid private HTTPS upload origin and explicit processing policy', () => {
    expect(hasParticipantClipConfig(cfg)).toBe(true);
    for (const uploadOrigin of [
      'http://uploads.test',
      'https://user@uploads.test',
      'https://uploads.test/path',
      'undefined',
    ]) {
      expect(hasParticipantClipConfig({ ...cfg, uploadOrigin })).toBe(false);
    }
  });
  it('stops delayed camera and microphone permissions before use after authority changes', async () => {
    const stop = vi.fn();
    Object.defineProperty(navigator, 'mediaDevices', {
      value: {
        getUserMedia: vi
          .fn()
          .mockResolvedValue({ getTracks: () => [{ stop }, { stop }] }),
      },
      configurable: true,
    });
    const video = document.createElement('video');
    const started = vi.fn();
    await new ParticipantRecording().start(
      video,
      vi.fn(),
      vi.fn(),
      started,
      () => false,
    );
    expect(stop).toHaveBeenCalledTimes(2);
    expect(started).not.toHaveBeenCalled();
  });
});
