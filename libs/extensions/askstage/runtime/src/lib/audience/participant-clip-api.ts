import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** The host supplies this only for an enabled video show, a verified full
 * account and the draft-ID-bound video routes. Ordinary startup omits it. */
export interface ParticipantClipConfig {
  eligible(code: string, userID: string): boolean;
  readonly uploadOrigin: string;
  readonly aiSuggestions: boolean;
}
export function hasParticipantClipConfig(
  config: ParticipantClipConfig | null,
): config is ParticipantClipConfig {
  if (
    !config ||
    typeof config.aiSuggestions !== 'boolean' ||
    typeof config.eligible !== 'function'
  )
    return false;
  try {
    const url = new URL(config.uploadOrigin);
    return url.protocol === 'https:' && url.origin === config.uploadOrigin;
  } catch {
    return false;
  }
}
export const ASKSTAGE_PARTICIPANT_CLIPS =
  new InjectionToken<ParticipantClipConfig>('ASKSTAGE_PARTICIPANT_CLIPS');

interface UploadLink {
  url: string;
  method: string;
  headers?: Record<string, string>;
  expiresAt: string;
}
export interface ClipUpload {
  uploadID: string;
  clip: UploadLink;
  still: UploadLink;
}
export interface CheckedClip {
  uploadID: string;
  checkID: string;
  state: string;
  seconds: number;
  aiText?: string;
}

@Injectable({ providedIn: 'root' })
export class ParticipantClipApi {
  private readonly api = inject(SneatApiService);
  private readonly config = inject(ASKSTAGE_PARTICIPANT_CLIPS);
  choose(code: string, requestID: string) {
    return firstValueFrom(
      this.api.post<ClipUpload>('askstage/video_choose', { code, requestID }),
    );
  }
  check(code: string, uploadID: string) {
    return firstValueFrom(
      this.api.post<CheckedClip>('askstage/video_check', { code, uploadID }),
    );
  }
  discard(code: string, uploadID: string) {
    return firstValueFrom(
      this.api.post<{ done: boolean }>('askstage/video_discard', {
        code,
        uploadID,
      }),
    );
  }
  send(
    code: string,
    uploadID: string,
    checkID: string,
    requestID: string,
    text: string,
    displayName: string,
  ) {
    return firstValueFrom(
      this.api.post<{ id: string }>('askstage/video_send', {
        code,
        uploadID,
        checkID,
        requestID,
        text,
        displayName,
      }),
    );
  }
  async upload(cap: UploadLink, blob: Blob, signal: AbortSignal) {
    const url = new URL(cap.url);
    if (
      url.protocol !== 'https:' ||
      url.origin !== this.config.uploadOrigin ||
      url.username ||
      url.password ||
      url.hash ||
      !(Date.parse(cap.expiresAt) > Date.now()) ||
      cap.method !== 'PUT'
    )
      throw new Error('Invalid private upload link');
    const headers = new Headers(cap.headers);
    headers.forEach((value, key) => {
      if (key !== 'content-type' || value !== blob.type)
        throw new Error('Unsupported upload headers');
    });
    headers.set('Content-Type', blob.type);
    const response = await fetch(url, {
      method: 'PUT',
      body: blob,
      headers,
      signal,
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      cache: 'no-store',
    });
    if (!response.ok) throw new Error('Upload failed');
  }
}
