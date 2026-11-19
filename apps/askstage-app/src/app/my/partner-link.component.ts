import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  Injectable,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { ASKSTAGE_REFERRAL_CONFIG } from '@sneat/extension-askstage';
import { distinctUntilChanged, firstValueFrom, map } from 'rxjs';

@Injectable({ providedIn: 'root' })
export class PartnerLinks {
  private readonly config = inject(ASKSTAGE_REFERRAL_CONFIG, {
    optional: true,
  });
  private readonly api = inject(SneatApiService);
  private readonly landing = this.configuredLanding();
  readonly enabled = !!this.landing;

  private configuredLanding(): URL | undefined {
    if (
      this.config?.partnerLinksEnabled !== true ||
      this.config.serverAcceptsReferralCodes !== true
    )
      return;
    try {
      const { origin, pathname } = this.config.landing;
      const url = new URL(pathname, origin);
      if (
        url.protocol === 'https:' &&
        url.origin === origin &&
        url.pathname === pathname &&
        !url.username &&
        !url.password &&
        !url.search &&
        !url.hash
      )
        return url;
    } catch {
      /* An invalid landing disables the control. */
    }
    return undefined;
  }

  async get(): Promise<string> {
    if (!this.landing || !this.config)
      throw new Error('Referral links unavailable');
    const response = await firstValueFrom(
      this.api.post<{ code: string }>('invites/my_referral_link', {
        productID: 'askstage',
      }),
    );
    if (!this.config.store.isReferralCode(response?.code))
      throw new Error('Invalid referral code');
    const link = new URL(this.landing.href);
    link.searchParams.set('ref', response.code);
    return link.href;
  }
}

@Component({
  selector: 'askstage-partner-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCard, IonCardContent, IonButton],
  template: `
    @if (links.enabled && user()) {
      <ion-card>
        <ion-card-content>
          <h2>Your creator referral link</h2>
          @if (url(); as link) {
            <label
              >Referral link<input
                readonly
                [value]="link"
                (focus)="field.select()"
                #field
            /></label>
            <ion-button (click)="copy()" [disabled]="busy()"
              >Copy link</ion-button
            >
          } @else {
            <ion-button (click)="get()" [disabled]="busy()"
              >Get referral link</ion-button
            >
          }
          <p role="status">{{ message() }}</p>
        </ion-card-content>
      </ion-card>
    }
  `,
  styles:
    'input { display:block; box-sizing:border-box; width:100%; font:inherit; padding:.45rem; }',
})
export class PartnerLinkComponent {
  protected readonly links = inject(PartnerLinks);
  protected readonly user = signal<string | undefined>(undefined);
  protected readonly url = signal('');
  protected readonly message = signal('');
  protected readonly busy = signal(false);
  private visit = 0;

  constructor() {
    const auth = inject(SneatAuthStateService);
    inject(DestroyRef).onDestroy(() => this.visit++);
    if (this.links.enabled) {
      auth.authUser
        .pipe(
          map((user) => (user?.isAnonymous === false ? user.uid : undefined)),
          distinctUntilChanged(),
          takeUntilDestroyed(),
        )
        .subscribe((user) => {
          this.visit++;
          this.user.set(user);
          this.url.set('');
          this.message.set('');
          this.busy.set(false);
        });
    }
  }

  protected async get() {
    if (!this.user() || this.busy()) return;
    const visit = this.visit;
    this.busy.set(true);
    this.message.set('Getting your link…');
    try {
      const link = await this.links.get();
      if (visit === this.visit) {
        this.url.set(link);
        this.message.set('');
      }
    } catch {
      if (visit === this.visit)
        this.message.set('Your referral link is unavailable. Try again later.');
    } finally {
      if (visit === this.visit) this.busy.set(false);
    }
  }

  protected async copy() {
    if (!this.user() || !this.url() || this.busy()) return;
    const visit = this.visit;
    this.busy.set(true);
    try {
      await navigator.clipboard.writeText(this.url());
      if (visit === this.visit) this.message.set('Link copied.');
    } catch {
      if (visit === this.visit)
        this.message.set('Select the referral link and copy it manually.');
    } finally {
      if (visit === this.visit) this.busy.set(false);
    }
  }
}
