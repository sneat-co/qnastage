import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, type Observable } from 'rxjs';

/**
 * A person's tile caption on a show (studio-show-design A8, R4b–R4e): their
 * own line, the moderator's line (effective at once, the person accepts or
 * rejects it; rejecting keeps them out until both agree), the agreed line,
 * the effective line and the state. Every change names `rev`.
 */
export interface ShowCaption {
  readonly userID: string;
  readonly userLine?: string;
  readonly moderatorLine?: string;
  readonly agreed?: string;
  /** The line in use now (entry tokens carry it): the moderator's once set. */
  readonly effective?: string;
  readonly state: CaptionState;
  /**
   * The host asked this person's client to reconnect (Apply now). It
   * persists: a client reconnects only for a request later than its own
   * join (its entry token's issue time).
   */
  readonly rejoinRequestedAt?: string;
  readonly rev: number;
  readonly updatedAt?: string;
  readonly updatedBy?: string;
}

export type CaptionState =
  'agreed' | 'awaiting-user' | 'awaiting-moderator' | 'rejected-by-user';

/** One line, at most 48 characters (the tile label). */
export const MAX_CAPTION_CHARS = 48;

/** A line the server accepts: trimmed, 1..48 characters, no line break. */
export function validCaptionLine(line: string): boolean {
  const chars = [...line.trim()];
  return (
    chars.length > 0 &&
    chars.length <= MAX_CAPTION_CHARS &&
    chars.every((c) => {
      const n = c.codePointAt(0) ?? 0;
      return n >= 0x20 && n !== 0x7f;
    })
  );
}

/**
 * A caption with what the UI needs (show_caption, show_captions): whether it
 * is the caller's own, whether the person is on air (host, guest, speaker:
 * the only people with a caption to change), on the stream now (the host,
 * or a guest on stage with broadcast consent: only they may be featured),
 * a host or co-host (a moderator does not change their line), and featured
 * in the lower third now.
 */
export interface CaptionRow extends ShowCaption {
  readonly mine?: boolean;
  readonly onAir?: boolean;
  readonly onStream?: boolean;
  readonly host?: boolean;
  readonly featured?: boolean;
}

/**
 * The line the other side proposed, which this side may accept. A person who
 * rejected the moderator's line may still accept it, and the moderator may
 * accept the person's counter-proposal, so both sides offer Accept while
 * rejected-by-user (Meetingus's rules).
 */
export function pendingLine(
  c: ShowCaption,
  side: 'self' | 'moderator',
): string | undefined {
  if (side === 'self')
    return c.state === 'awaiting-user' || c.state === 'rejected-by-user'
      ? c.moderatorLine
      : undefined;
  return c.state === 'awaiting-moderator' || c.state === 'rejected-by-user'
    ? c.userLine
    : undefined;
}

/**
 * The agreed line Apply now would put on the stream, or nothing: only an
 * agreed caption is applied (a reconnect while the person rejects the
 * moderator's line would be refused entry: a kick).
 */
export function applicableLine(c: ShowCaption): string | undefined {
  return c.state === 'agreed' && c.agreed ? c.agreed : undefined;
}

/** `show_caption`, `show_captions`, `set_caption`, `accept_caption`, `reject_caption`. */
@Injectable({ providedIn: 'root' })
export class CaptionSource {
  private readonly api = inject(SneatApiService);

  /** The caller's own caption, or (staff) `userID`'s. */
  async get(
    code: string,
    signal: AbortSignal,
    userID?: string,
  ): Promise<CaptionRow> {
    const params: Record<string, string> = { code };
    if (userID) params['userID'] = userID;
    const a = await this.run(
      this.api.get<{ caption: CaptionRow }>(
        'qnastage/show_caption',
        new HttpParams({ fromObject: params }),
      ),
      signal,
    );
    return a.caption;
  }

  /** Every attendee's caption, for the show's staff. */
  async list(
    code: string,
    signal: AbortSignal,
  ): Promise<readonly CaptionRow[]> {
    const a = await this.run(
      this.api.get<{ captions: CaptionRow[] }>(
        'qnastage/show_captions',
        new HttpParams({ fromObject: { code } }),
      ),
      signal,
    );
    return a.captions ?? [];
  }

  /** Proposes a line (own, or as a moderator for `userID`). */
  set(
    code: string,
    line: string,
    rev: number,
    signal: AbortSignal,
    userID?: string,
  ) {
    return this.change(
      'qnastage/set_caption',
      { code, line: line.trim(), rev, ...(userID && { userID }) },
      signal,
    );
  }

  accept(code: string, rev: number, signal: AbortSignal, userID?: string) {
    return this.change(
      'qnastage/accept_caption',
      { code, rev, ...(userID && { userID }) },
      signal,
    );
  }

  reject(code: string, rev: number, signal: AbortSignal, userID?: string) {
    return this.change(
      'qnastage/reject_caption',
      { code, rev, ...(userID && { userID }) },
      signal,
    );
  }

  /** The host's Apply now: that person's client reconnects itself. */
  requestRejoin(
    code: string,
    rev: number,
    userID: string,
    signal: AbortSignal,
  ) {
    return this.change(
      'qnastage/request_caption_rejoin',
      { code, rev, userID },
      signal,
    );
  }

  private async change(path: string, body: object, signal: AbortSignal) {
    const a = await this.run(
      this.api.post<{ caption: ShowCaption }>(path, body),
      signal,
    );
    return a.caption;
  }

  private run<T>(o: Observable<T>, signal: AbortSignal): Promise<T> {
    return firstValueFrom(o.pipe(takeUntil(fromEvent(signal, 'abort'))));
  }
}

/** The line in use now: what the next entry token carries. */
export function effectiveLine(c: ShowCaption): string {
  return c.effective || c.agreed || c.userLine || '';
}

/**
 * `set_stream_banner` (A16): features an on-air person (the server puts
 * their agreed caption on the stream as the lower third) or hides it.
 */
@Injectable({ providedIn: 'root' })
export class StreamBannerSource {
  private readonly api = inject(SneatApiService);

  set(code: string, userID: string | undefined, signal: AbortSignal) {
    const body = userID
      ? { code, userID, visible: true }
      : { code, visible: false };
    return firstValueFrom(
      this.api
        .post<object>('qnastage/set_stream_banner', body)
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}

/**
 * The caller's own caption, read at most once per page tick however many
 * components want it ("your caption" and the in-call rejoin): a read made
 * within OWN_CAPTION_SHARE_MS answers the same promise.
 */
export const OWN_CAPTION_SHARE_MS = 2000;

@Injectable({ providedIn: 'root' })
export class OwnCaption {
  private readonly source = inject(CaptionSource);
  private last?: { code: string; at: number; read: Promise<CaptionRow> };

  get(code: string): Promise<CaptionRow> {
    const now = Date.now();
    if (this.last?.code === code && now - this.last.at < OWN_CAPTION_SHARE_MS)
      return this.last.read;
    const read = this.source.get(code, new AbortController().signal);
    this.last = { code, at: now, read };
    return read;
  }

  /** Forgets the shared read (after a change, the next read is fresh). */
  forget(): void {
    this.last = undefined;
  }
}

/** `board/{code}/on_stream` (public): the agreed lines on the picture now. */
@Injectable({ providedIn: 'root' })
export class OnStreamSource {
  private readonly api = inject(SneatApiService);

  async lines(code: string): Promise<readonly string[]> {
    const a = await firstValueFrom(
      this.api.getAsAnonymous<{ lines?: string[] }>(
        `qnastage/board/${encodeURIComponent(code)}/on_stream`,
      ),
    );
    return a.lines ?? [];
  }
}
