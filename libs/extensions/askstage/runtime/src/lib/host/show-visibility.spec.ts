import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { ASKSTAGE_PLANNING_API } from '../planning/planning-api';
import {
  FakePlanningApi,
  GOLDEN_SHOW,
} from '../planning/planning-fakes.testing';
import { ShowVisibilityComponent } from './show-visibility.component';

afterEach(() => TestBed.resetTestingModule());

async function mount(api: FakePlanningApi, state = 'scheduled') {
  TestBed.configureTestingModule({
    imports: [ShowVisibilityComponent],
    providers: [{ provide: ASKSTAGE_PLANNING_API, useValue: api }],
  });
  const fixture = TestBed.createComponent(ShowVisibilityComponent);
  fixture.componentRef.setInput('code', GOLDEN_SHOW.code);
  fixture.componentRef.setInput('state', state);
  fixture.detectChanges();
  await new Promise((r) => setTimeout(r));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const cmp = fixture.componentInstance as unknown as {
    set(on: boolean): Promise<void>;
    $error(): string;
  };
  return { fixture, el, cmp };
}

describe('ShowVisibilityComponent (AP-6d in Studio)', () => {
  it('makes a published show public and back, from the answer', async () => {
    const api = new FakePlanningApi();
    api.shows = [{ ...GOLDEN_SHOW, state: 'scheduled' }];
    const { el, cmp, fixture } = await mount(api);
    expect(el.querySelector('[data-test=visibility-card]')).not.toBeNull();
    expect(el.textContent).toContain('listed on your channel profile');
    await cmp.set(true);
    fixture.detectChanges();
    expect(api.visibilities).toEqual([
      {
        spaceID: GOLDEN_SHOW.spaceID,
        showID: GOLDEN_SHOW.id,
        visibility: 'public',
      },
    ]);
    expect(
      (
        el.querySelector('[data-test=public]') as unknown as {
          checked: boolean;
        }
      ).checked,
    ).toBe(true);
    await cmp.set(true); // no change: no call
    await cmp.set(false);
    expect(api.visibilities.map((v) => v.visibility)).toEqual([
      'public',
      'unlisted',
    ]);
  });

  it('restores the switch and says why when the change is refused', async () => {
    const api = new FakePlanningApi();
    api.shows = [{ ...GOLDEN_SHOW, state: 'live' }];
    const { cmp, fixture, el } = await mount(api, 'live');
    api.failNext.visibility = new Error('down');
    await cmp.set(true);
    fixture.detectChanges();
    expect(cmp.$error()).not.toBe('');
    expect(
      (
        el.querySelector('[data-test=public]') as unknown as {
          checked: boolean;
        }
      ).checked,
    ).toBe(false);
  });

  it('shows nothing to someone who is not the owner or an admin', async () => {
    const api = new FakePlanningApi();
    api.shows = [];
    const { el } = await mount(api);
    expect(el.querySelector('[data-test=visibility-card]')).toBeNull();
  });

  it('hides the switch once the show is cancelled', async () => {
    const api = new FakePlanningApi();
    api.shows = [{ ...GOLDEN_SHOW, state: 'scheduled' }];
    const { el, fixture } = await mount(api);
    fixture.componentRef.setInput('state', 'cancelled');
    fixture.detectChanges();
    expect(el.querySelector('[data-test=visibility-card]')).toBeNull();
  });
});
