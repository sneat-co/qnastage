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
  /** The staff asked this person's client to reconnect (Apply now). */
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

/** The line the other side proposed, which this side may accept or reject. */
export function pendingLine(
  c: ShowCaption,
  side: 'self' | 'moderator',
): string | undefined {
  if (side === 'self')
    return c.state === 'awaiting-user' ? c.moderatorLine : undefined;
  return c.state === 'awaiting-moderator' ? c.userLine : undefined;
}

/** `show_caption`, `show_captions`, `set_caption`, `accept_caption`, `reject_caption`. */
@Injectable({ providedIn: 'root' })
export class CaptionSource {
  private readonly api = inject(SneatApiService);

  /** The caller's own caption, or (staff) `userID`'s. */
  async get(code: string, signal: AbortSignal, userID?: string) {
    const params: Record<string, string> = { code };
    if (userID) params['userID'] = userID;
    const a = await this.run(
      this.api.get<{ caption: ShowCaption }>(
        'askstage/show_caption',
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
  ): Promise<readonly ShowCaption[]> {
    const a = await this.run(
      this.api.get<{ captions: ShowCaption[] }>(
        'askstage/show_captions',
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
      'askstage/set_caption',
      { code, line: line.trim(), rev, ...(userID && { userID }) },
      signal,
    );
  }

  accept(code: string, rev: number, signal: AbortSignal, userID?: string) {
    return this.change(
      'askstage/accept_caption',
      { code, rev, ...(userID && { userID }) },
      signal,
    );
  }

  reject(code: string, rev: number, signal: AbortSignal, userID?: string) {
    return this.change(
      'askstage/reject_caption',
      { code, rev, ...(userID && { userID }) },
      signal,
    );
  }

  /** The staff's Apply now: that person's client reconnects itself. */
  requestRejoin(
    code: string,
    rev: number,
    userID: string,
    signal: AbortSignal,
  ) {
    return this.change(
      'askstage/request_caption_rejoin',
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

/** The lower third (A16): title and subtitle, one line each, at most 64. */
export interface StreamBanner {
  readonly title: string;
  readonly subtitle: string;
}

export const MAX_BANNER_CHARS = 64;

/**
 * A caption split for the lower third: "Alex T - Founder of AskStage.tv" →
 * title "Alex T", subtitle "Founder of AskStage.tv" (at the first " - ").
 */
export function bannerOf(line: string): StreamBanner {
  const at = line.indexOf(' - ');
  return at < 0
    ? { title: line.trim(), subtitle: '' }
    : { title: line.slice(0, at).trim(), subtitle: line.slice(at + 3).trim() };
}

/** `set_stream_banner`: show (with title) or hide the lower third. */
@Injectable({ providedIn: 'root' })
export class StreamBannerSource {
  private readonly api = inject(SneatApiService);

  set(code: string, banner: StreamBanner | undefined, signal: AbortSignal) {
    const body = banner
      ? {
          code,
          title: banner.title.trim(),
          subtitle: banner.subtitle.trim(),
          visible: true,
        }
      : { code, visible: false };
    return firstValueFrom(
      this.api
        .post<object>('askstage/set_stream_banner', body)
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}
