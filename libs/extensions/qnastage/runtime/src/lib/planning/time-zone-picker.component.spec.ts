import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import {
  allZones,
  matchZones,
  TimeZonePickerComponent,
  zoneOffset,
  zoneOption,
} from './time-zone-picker.component';

describe('time zones', () => {
  it('always offers UTC, and a current zone the list lacks', () => {
    const zones = allZones();
    expect(zones).toContain('UTC');
    expect(zones).toContain('Europe/Dublin');
    expect(allZones('Etc/GMT+5')).toContain('Etc/GMT+5');
    expect(allZones('Not/AZone')).not.toContain('Not/AZone');
  });

  it('names offsets with an ASCII minus, so "GMT-5" matches', () => {
    const winter = new Date('2026-01-15T12:00:00Z');
    expect(zoneOffset('America/New_York', winter)).toBe('GMT-5');
    expect(zoneOffset('Not/AZone', winter)).toBe('');
    const options = ['America/New_York', 'Europe/Dublin', 'UTC'].map((z) =>
      zoneOption(z, winter),
    );
    expect(matchZones(options, 'GMT-5').map((o) => o.id)).toEqual([
      'America/New_York',
    ]);
    // A query typed with U+2212 reads the same.
    expect(matchZones(options, 'GMT−5').map((o) => o.id)).toEqual([
      'America/New_York',
    ]);
  });

  it('matches every word of the query against the name', () => {
    const options = ['America/New_York', 'Europe/Dublin', 'UTC'].map((z) =>
      zoneOption(z),
    );
    expect(matchZones(options, 'new york').map((o) => o.id)).toEqual([
      'America/New_York',
    ]);
    expect(matchZones(options, 'utc').map((o) => o.id)).toEqual(['UTC']);
    expect(matchZones(options, '  ')).toBe(options);
    expect(matchZones(options, 'atlantis')).toEqual([]);
    expect(zoneOption('America/New_York').name).toBe('America / New York');
  });
});

describe('TimeZonePickerComponent', () => {
  function setup(zone = 'Europe/Dublin') {
    TestBed.configureTestingModule({ imports: [TimeZonePickerComponent] });
    const fixture = TestBed.createComponent(TimeZonePickerComponent);
    fixture.componentRef.setInput('zone', zone);
    const chosen: string[] = [];
    fixture.componentInstance.zoneChange.subscribe((z) => chosen.push(z));
    fixture.detectChanges();
    return { fixture, chosen };
  }
  /** The picker's protected handlers, as its template calls them. */
  interface PickerInside {
    open(): void;
    choose(zone: string): void;
    readonly $query: { set(q: string): void; (): string };
    readonly $open: () => boolean;
    readonly $matches: () => readonly { id: string }[];
  }
  const picker = (f: { componentInstance: unknown }) =>
    f.componentInstance as PickerInside;

  it('shows the zone in words with its offset', () => {
    const { fixture } = setup();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-test="zone"]')?.textContent).toContain(
      'Europe / Dublin',
    );
  });

  it('searches, and emits a different zone only', () => {
    const { fixture, chosen } = setup();
    picker(fixture).open();
    picker(fixture).$query.set('new york');
    expect(
      picker(fixture)
        .$matches()
        .map((o: { id: string }) => o.id),
    ).toEqual(['America/New_York']);
    picker(fixture).choose('America/New_York');
    picker(fixture).choose('Europe/Dublin');
    expect(chosen).toEqual(['America/New_York']);
    expect(picker(fixture).$open()).toBe(false);
  });

  it("lists this picker's zone even when the browser's list lacks it", () => {
    const { fixture } = setup('Etc/GMT+5');
    picker(fixture).open();
    picker(fixture).$query.set('etc gmt+5');
    expect(
      picker(fixture)
        .$matches()
        .map((o) => o.id),
    ).toContain('Etc/GMT+5');
  });

  it('starts each opening with an empty search', () => {
    const { fixture } = setup();
    picker(fixture).$query.set('x');
    picker(fixture).open();
    expect(picker(fixture).$query()).toBe('');
  });
});
