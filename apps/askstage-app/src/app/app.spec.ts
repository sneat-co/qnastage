import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { getStandardSneatProviders } from '@sneat/app';
import { askstageAppEnvironmentConfig } from '../environments/environment';
import { App } from './app';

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

  it('links the side menu to joining and hosting a show', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const items = [...host.querySelectorAll('ion-menu ion-item')].map((i) =>
      i.textContent?.trim(),
    );
    expect(items.slice(0, 2)).toEqual(['Join a show', 'Host a show']);
  });
});
