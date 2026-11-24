import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';

export interface ViewerRoleAnswer {
  readonly contactID: string;
  readonly role: string;
}

export interface ShowViewer {
  readonly contactID: string;
  readonly name: string;
}

/** `GET amastage/show_viewers?code=`: the show's viewers and their limit (20, a demo 2). */
export interface ShowViewers {
  readonly viewers: readonly ShowViewer[];
  readonly limit: number;
}

export interface ShowContact {
  readonly contactID: string;
  readonly name: string;
}

/** grant_staff_role / revoke_staff_role with role `viewer` (same body; a show has at most 20 viewers, a demo 2). */
@Injectable({ providedIn: 'root' })
export class ViewerRolesSource {
  private readonly api = inject(SneatApiService);

  list(code: string, signal: AbortSignal) {
    return firstValueFrom(
      this.api
        .get<ShowViewers>(
          'amastage/show_viewers',
          new HttpParams({ fromObject: { code } }),
        )
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }

  /** `GET amastage/show_contacts?code=&q=`: the Space's people matching 2+ characters (up to 20). */
  async contacts(code: string, q: string, signal: AbortSignal) {
    const a = await firstValueFrom(
      this.api
        .get<{ contacts: readonly ShowContact[] }>(
          'amastage/show_contacts',
          new HttpParams({ fromObject: { code, q } }),
        )
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
    return a?.contacts ?? [];
  }

  grant(code: string, contactID: string, signal: AbortSignal) {
    return this.post('amastage/grant_staff_role', code, contactID, signal);
  }

  revoke(code: string, contactID: string, signal: AbortSignal) {
    return this.post('amastage/revoke_staff_role', code, contactID, signal);
  }

  private post(
    path: string,
    code: string,
    contactID: string,
    signal: AbortSignal,
  ) {
    return firstValueFrom(
      this.api
        .post<ViewerRoleAnswer>(path, { code, contactID, role: 'viewer' })
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}
