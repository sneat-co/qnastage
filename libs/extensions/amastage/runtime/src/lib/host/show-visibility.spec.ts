import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { Subject, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  ShowVisibilityComponent,
  type Visibility,
} from './show-visibility.component';

afterEach(() => TestBed.resetTestingModule());

function mount(
  post: (...a: unknown[]) => unknown,
  visibility: Visibility | undefined = 'unlisted',
  state = 'ended',
) {
  TestBed.configureTestingModule({
    imports: [ShowVisibilityComponent],
    providers: [{ provide: SneatApiService, useValue: { post } }],
  });
  const fixture = TestBed.createComponent(ShowVisibilityComponent);
  fixture.componentRef.setInput('code', 'bcdf23');
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput('visibility', visibility);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const cmp = fixture.componentInstance as unknown as {
    set(on: boolean): Promise<void>;
    $error(): string;
    $value(): Visibility;
  };
  return { fixture, el, cmp };
}

describe('ShowVisibilityComponent (AP-6d in Studio, any state but cancelled)', () => {
  it('makes an ended show public by code, then follows the board', async () => {
    const post = vi.fn(() => of({ visibility: 'public' }));
    const { el, cmp, fixture } = mount(post);
    expect(el.querySelector('[data-test=visibility-card]')).not.toBeNull();
    expect(el.textContent).toContain('listed on your channel profile');
    await cmp.set(true);
    expect(post).toHaveBeenCalledWith('amastage/set_show_visibility_by_code', {
      code: 'bcdf23',
      visibility: 'public',
    });
    expect(cmp.$value()).toBe('public');
    await cmp.set(true); // no change: no call
    expect(post).toHaveBeenCalledTimes(1);
    fixture.componentRef.setInput('visibility', 'public');
    fixture.detectChanges();
    expect(cmp.$value()).toBe('public');
  });

  it('says only the owner or an admin may change it, and restores the switch', async () => {
    const post = vi.fn(() =>
      throwError(() => new HttpErrorResponse({ status: 404, error: {} })),
    );
    const { cmp } = mount(post);
    await cmp.set(true);
    expect(cmp.$value()).toBe('unlisted');
    expect(cmp.$error()).toContain('owner or an admin');
  });

  it('explains any other refusal', async () => {
    const post = vi.fn(() =>
      throwError(() => new HttpErrorResponse({ status: 503, error: {} })),
    );
    const { cmp } = mount(post, 'public');
    await cmp.set(false);
    expect(cmp.$value()).toBe('public');
    expect(cmp.$error()).not.toBe('');
  });

  it('drops a change still in flight when another show opens', async () => {
    const answer = new Subject<{ visibility: Visibility }>();
    const post = vi.fn(() => answer);
    const { cmp, fixture } = mount(post);
    const pending = cmp.set(true);
    expect(cmp.$value()).toBe('public');
    fixture.componentRef.setInput('code', 'ghjk45');
    fixture.detectChanges();
    expect(cmp.$value()).toBe('unlisted');
    answer.next({ visibility: 'public' });
    answer.complete();
    await pending;
    expect(cmp.$value()).toBe('unlisted');
  });

  it('follows a later read even when it repeats the old value', async () => {
    const post = vi.fn(() => of({ visibility: 'public' }));
    const { cmp, fixture } = mount(post);
    await cmp.set(true);
    expect(cmp.$value()).toBe('public');
    // A read that left before the save does not flip it back…
    fixture.componentRef.setInput('read', { visibility: 'unlisted' });
    fixture.detectChanges();
    expect(cmp.$value()).toBe('public');
    // …but the next one rules: a co-admin set it back before this tab saw it.
    fixture.componentRef.setInput('read', { visibility: 'unlisted' });
    fixture.detectChanges();
    expect(cmp.$value()).toBe('unlisted');
  });

  it('keeps a refusal on screen through unchanged board reads', async () => {
    const post = vi.fn(() =>
      throwError(() => new HttpErrorResponse({ status: 403, error: {} })),
    );
    const { cmp, fixture } = mount(post);
    await cmp.set(true);
    for (let i = 0; i < 3; i++) {
      fixture.componentRef.setInput('read', { poll: i });
      fixture.detectChanges();
    }
    expect(cmp.$error()).toContain('owner or an admin');
    expect(cmp.$value()).toBe('unlisted');
  });

  it('drops a save that settles after a switch away and back', async () => {
    const answer = new Subject<{ visibility: Visibility }>();
    const post = vi.fn(() => answer);
    const { cmp, fixture } = mount(post);
    const pending = cmp.set(true);
    fixture.componentRef.setInput('code', 'ghjk45');
    fixture.detectChanges();
    fixture.componentRef.setInput('code', 'bcdf23');
    fixture.detectChanges();
    answer.next({ visibility: 'public' });
    answer.complete();
    await pending;
    expect(cmp.$value()).toBe('unlisted');
  });

  it('keeps a refusal when the board catches up with an earlier save', async () => {
    let fail = false;
    const post = vi.fn(() =>
      fail
        ? throwError(() => new HttpErrorResponse({ status: 503, error: {} }))
        : of({ visibility: 'public' }),
    );
    const { cmp, fixture } = mount(post);
    await cmp.set(true);
    fail = true;
    await cmp.set(false);
    expect(cmp.$error()).not.toBe('');
    fixture.componentRef.setInput('visibility', 'public');
    fixture.detectChanges();
    expect(cmp.$error()).not.toBe('');
    expect(cmp.$value()).toBe('public');
  });

  it('has no switch for a cancelled show', () => {
    const { el } = mount(vi.fn(), 'unlisted', 'cancelled');
    expect(el.querySelector('[data-test=visibility-card]')).toBeNull();
  });
});
