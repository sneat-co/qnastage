import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { getStandardSneatProviders } from '@sneat/app';
import { askstageAppEnvironmentConfig } from '../environments/environment';
import { SneatAuthStateService } from '@sneat/auth-core';
import { BehaviorSubject } from 'rxjs';
import { App } from './app';
import { provideAskstageRouter } from './app-router';

@Component({ template: '' })
class MenuRoutePage {}

describe('App', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      imports: [App],
      // App extends BaseAppComponent, which injects auth/analytics/etc., so the
      // real app provider set is required for it to be created.
      providers: [
        ...getStandardSneatProviders(askstageAppEnvironmentConfig),
        provideRouter([]),
      ],
    }),
  );

  it('creates the root component', () => {
    const fixture = TestBed.createComponent(App);
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('renders the Ionic app shell', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('ion-app')).toBeTruthy();
  });

  it('links the side menu to joining, finding and hosting a show (Studio)', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const items = [...host.querySelectorAll('ion-menu ion-item')].map((i) =>
      i.textContent?.trim(),
    );
    expect(items.slice(0, 3)).toEqual(['Join a show', 'Find a show', 'Studio']);
    const links = [...host.querySelectorAll('ion-menu ion-item')].map((i) =>
      i.getAttribute('href'),
    );
    expect(links.slice(0, 3)).toEqual(['/', '/shows', '/studio']);
  });

  it('keeps the root home href when no app-home override is provided', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const brand = (fixture.nativeElement as HTMLElement).querySelector(
      'a.brand',
    );
    expect(brand?.getAttribute('href')).toBe('/');
  });

  it('renders app home hrefs and marks Join active only on the configured home', async () => {
    TestBed.configureTestingModule({ providers: provideAskstageRouter() });
    const router = TestBed.inject(Router);
    router.resetConfig([
      { path: 'app', component: MenuRoutePage },
      { path: 'studio', component: MenuRoutePage },
    ]);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const brand = host.querySelector('a.brand') as HTMLAnchorElement;
    const join = host.querySelector('ion-menu ion-item') as HTMLElement;
    expect(brand.getAttribute('href')).toBe('/app');
    expect(new URL(brand.href).pathname).toBe('/app');
    expect(join.getAttribute('href')).toBe('/app');

    await router.navigateByUrl('/app');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(join.classList.contains('active')).toBe(true);

    await router.navigateByUrl('/studio');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(join.classList.contains('active')).toBe(false);
  });

  it('shows Admin in the side menu to the platform admin email only', () => {
    const authUser = new BehaviorSubject<{ email?: string } | null>(null);
    TestBed.overrideProvider(SneatAuthStateService, {
      useValue: { authUser, authState: authUser, authStatus: authUser },
    });
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const admin = () =>
      (fixture.nativeElement as HTMLElement).querySelector(
        '[data-test="admin-menu"]',
      );
    expect(admin()).toBeNull();
    authUser.next({ email: 'someone@example.com' });
    fixture.detectChanges();
    expect(admin()).toBeNull();
    authUser.next({ email: 'Alex@Sneat.co' });
    fixture.detectChanges();
    expect(admin()?.getAttribute('href')).toBe('/admin');
  });
});
