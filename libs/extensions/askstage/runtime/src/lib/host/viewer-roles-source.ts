import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';

export interface ViewerRoleAnswer {
  readonly contactID: string;
  readonly role: string;
}

/** grant_staff_role / revoke_staff_role with role `viewer` (same body; a show has at most 20 viewers, a demo 2). */
@Injectable({ providedIn: 'root' })
export class ViewerRolesSource {
  private readonly api = inject(SneatApiService);

  grant(code: string, contactID: string, signal: AbortSignal) {
    return this.post('askstage/grant_staff_role', code, contactID, signal);
  }

  revoke(code: string, contactID: string, signal: AbortSignal) {
    return this.post('askstage/revoke_staff_role', code, contactID, signal);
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
