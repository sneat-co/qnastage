import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** `GET amastage/my_show_participation?code=` (signed in): `viewer` is true for a viewer-role holder. */
@Injectable({ providedIn: 'root' })
export class ViewerRoleSource {
  private readonly api = inject(SneatApiService);
  async isViewer(code: string): Promise<boolean> {
    const a = await firstValueFrom(
      this.api.get<{ viewer?: boolean }>(
        'amastage/my_show_participation',
        new HttpParams({ fromObject: { code } }),
      ),
    );
    return a?.viewer === true;
  }
}
