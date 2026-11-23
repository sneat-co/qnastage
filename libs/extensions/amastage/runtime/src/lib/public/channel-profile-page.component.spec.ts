import { HttpErrorResponse } from '@angular/common/http';
import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AMASTAGE_APP_HOME } from '../app-home';
import { settle } from '../planning/planning-fakes.testing';
import {
  ChannelProfilePageComponent,
  channelInitials,
} from './channel-profile-page.component';
import { AMASTAGE_PUBLIC_PAGE_API } from './public-page-api';
import { CHANNEL, fakeApi } from './public-fakes.testing';
import { ChannelLookup } from './public-routing';

function mount(api = fakeApi(), handle = '@TheCreator') {
  TestBed.configureTestingModule({
    imports: [ChannelProfilePageComponent],
    providers: [
      provideRouter([]),
      { provide: AMASTAGE_PUBLIC_PAGE_API, useValue: api },
      { provide: AMASTAGE_APP_HOME, useValue: '/app' },
    ],
  });
  return {
    api,
    create: () => {
      const fixture = TestBed.createComponent(ChannelProfilePageComponent);
      fixture.componentRef.setInput('handle', handle);
      return fixture;
    },
  };
}

const el = (f: { nativeElement: HTMLElement }, t: string) =>
  f.nativeElement.querySelector(`[data-test="${t}"]`) as HTMLElement | null;

afterEach(() => TestBed.resetTestingModule());

describe('channelInitials', () => {
  it.each([
    ['The Creator', 'TC'],
    ['cooking', 'C'],
    ['  ', '?'],
  ])('%j → %s', (title, initials) => {
    expect(channelInitials(title)).toBe(initials);
  });
});

describe('ChannelProfilePageComponent', () => {
  it('shows the channel header, its YouTube link and "No public shows yet"; noindex for the MVP', async () => {
    const { api, create } = mount();
    const fixture = create();
    const text = await settle(fixture);
    expect(api.channel).toHaveBeenCalledWith('youtube', '@TheCreator');
    expect(el(fixture, 'channel-title')?.textContent).toBe('The Creator');
    const link = el(fixture, 'channel-link') as HTMLAnchorElement;
    expect(link.href).toBe('https://www.youtube.com/@TheCreator');
    expect(link.target).toBe('_blank');
    expect(text).toContain('@TheCreator');
    expect(el(fixture, 'no-shows')?.textContent).toContain(
      'No public shows yet',
    );
    const doc = TestBed.inject(DOCUMENT);
    expect(doc.title).toBe('The Creator · AMAStage.tv');
    expect(
      doc.head.querySelector('meta[name="robots"]')?.getAttribute('content'),
    ).toBe('noindex');
    fixture.destroy();
    expect(doc.title).toBe('AMAStage.tv');
  });

  it('uses the answer the dispatcher kept, without a second read', async () => {
    const { api, create } = mount();
    TestBed.inject(ChannelLookup).hold(CHANNEL);
    const fixture = create();
    await settle(fixture);
    expect(api.channel).not.toHaveBeenCalled();
    expect(el(fixture, 'channel-title')?.textContent).toBe('The Creator');
  });

  it('an unknown handle says "No channel answers to this link" with a way home', async () => {
    const { create } = mount(
      fakeApi({
        channel: vi.fn(async () =>
          Promise.reject(new HttpErrorResponse({ status: 404 })),
        ),
      }),
      '@NoSuchCreator',
    );
    const fixture = create();
    const text = await settle(fixture);
    expect(text).toContain('No channel answers to this link');
    expect(text).toContain('youtube/@NoSuchCreator');
    expect(
      el(fixture, 'missing')?.querySelector('ion-button')?.getAttribute('href'),
    ).toBe('/app');
  });

  it('no connection offers Retry', async () => {
    const channel = vi
      .fn()
      .mockRejectedValueOnce(new HttpErrorResponse({ status: 0 }))
      .mockResolvedValueOnce(CHANNEL);
    const { create } = mount(fakeApi({ channel }));
    const fixture = create();
    expect(await settle(fixture)).toContain('We could not open this channel');
    (el(fixture, 'failed')?.querySelector('ion-button') as HTMLElement).click();
    expect(await settle(fixture)).toContain('No public shows yet');
  });
});
