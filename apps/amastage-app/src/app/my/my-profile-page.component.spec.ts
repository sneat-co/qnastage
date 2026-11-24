import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { PartnerLinkComponent } from './partner-link.component';
import {
  ActivatedRoute,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { getStandardSneatProviders } from '@sneat/app';
import { amastageAppEnvironmentConfig } from '../../environments/environment';
import { MyProfilePageComponent } from './my-profile-page.component';

// Renders the profile page with the app's real provider set so the embedded
// sneat-user-auth-accounts / sneat-user-country DI chains resolve (catches a
// missing provider that would only surface at runtime as NG0201).
describe('MyProfilePageComponent', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      imports: [MyProfilePageComponent],
      providers: [
        ...getStandardSneatProviders(amastageAppEnvironmentConfig),
        provideRouter([]),
      ],
    }),
  );

  it('immediately destroys referral state when Ionic detaches profile and recreates it on reentry', () => {
    const fixture = TestBed.createComponent(MyProfilePageComponent);
    fixture.detectChanges();
    const first = fixture.debugElement.query(
      By.directive(PartnerLinkComponent),
    ).componentInstance;
    fixture.changeDetectorRef.detach();
    fixture.componentInstance.ionViewWillLeave();
    expect(
      fixture.debugElement.query(By.directive(PartnerLinkComponent)),
    ).toBeNull();
    fixture.componentInstance.ionViewWillEnter();
    fixture.changeDetectorRef.reattach();
    fixture.detectChanges();
    expect(
      fixture.debugElement.query(By.directive(PartnerLinkComponent))
        .componentInstance,
    ).not.toBe(first);
  });

  it('opens the referral view from a cold query and restores the standard profile in place', () => {
    const params = new BehaviorSubject(convertToParamMap({ view: 'referral' }));
    TestBed.overrideProvider(ActivatedRoute, {
      useValue: { queryParamMap: params },
    });
    const fixture = TestBed.createComponent(MyProfilePageComponent);
    fixture.detectChanges();
    const host: HTMLElement = fixture.nativeElement;
    expect(host.querySelector('sneat-user-auth-accounts')).toBeNull();
    expect(host.querySelector('ion-title')?.textContent).toContain(
      'Your referral link',
    );
    expect(host.querySelector('a')?.getAttribute('href')).toBe('/my');
    expect(host.textContent).toContain(
      'Personal referral links are not available yet.',
    );
    params.next(convertToParamMap({}));
    fixture.detectChanges();
    expect(host.querySelector('sneat-user-auth-accounts')).toBeTruthy();
    expect(host.textContent).not.toContain(
      'Personal referral links are not available yet.',
    );
  });

  it('renders the profile (all DI resolves, no NG0201)', () => {
    const fixture = TestBed.createComponent(MyProfilePageComponent);
    fixture.detectChanges();
    expect(fixture.componentInstance).toBeTruthy();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('sneat-user-auth-accounts')).toBeTruthy();
  });
});
