import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CopyLinkComponent } from './copy-link.component';
import { settle } from './planning-fakes.testing';

const URL1 = 'https://amastage.tv/studio?voucher=V7K2QX9MPA';

function mount(inputs: Record<string, unknown>) {
  TestBed.configureTestingModule({ imports: [CopyLinkComponent] });
  const fixture = TestBed.createComponent(CopyLinkComponent);
  for (const [k, v] of Object.entries(inputs))
    fixture.componentRef.setInput(k, v);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const button = () =>
    el.querySelector('[data-test="copy-link"]') as HTMLElement & {
      disabled: boolean;
    };
  const status = () => el.querySelector('[role="status"]')?.textContent?.trim();
  return { fixture, el, button, status };
}

function clipboard(writeText: (s: string) => Promise<void>) {
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText },
  });
}

afterEach(() => {
  TestBed.resetTestingModule();
  vi.restoreAllMocks();
});

describe('CopyLinkComponent', () => {
  it('shows the link and copies it', async () => {
    const write = vi.fn(async () => undefined);
    clipboard(write);
    const { el, fixture, button, status } = mount({
      url: URL1,
      label: 'Voucher link',
    });
    const input = el.querySelector('input') as HTMLInputElement;
    expect(el.querySelector('label')?.textContent).toContain('Voucher link');
    expect(input.value).toBe(URL1);
    const select = vi.spyOn(input, 'select');
    input.dispatchEvent(new Event('focus'));
    expect(select).toHaveBeenCalled();
    button().click();
    await settle(fixture);
    expect(write).toHaveBeenCalledWith(URL1);
    expect(status()).toBe('Link copied.');
    // A new link clears the message.
    fixture.componentRef.setInput('url', URL1 + 'X');
    await settle(fixture);
    expect(status()).toBeUndefined();
  });

  it('asks to copy by hand when the clipboard refuses', async () => {
    clipboard(async () => {
      throw new Error('denied');
    });
    const { fixture, button, status } = mount({
      url: URL1,
      manual: 'Select the referral link and copy it manually.',
    });
    button().click();
    await settle(fixture);
    expect(status()).toBe('Select the referral link and copy it manually.');
  });

  it('compact: only a button, and a refused copy shows the link', async () => {
    clipboard(async () => {
      throw new Error('denied');
    });
    const { el, fixture, button, status } = mount({ url: URL1, compact: true });
    expect(el.querySelector('input')).toBeNull();
    button().click();
    await settle(fixture);
    expect(status()).toBe(URL1);
  });

  it('ignores a copy without a link or while copying', async () => {
    let release!: () => void;
    const write = vi.fn(() => new Promise<void>((r) => (release = r)));
    clipboard(write);
    const { fixture, button, status } = mount({ url: '' });
    expect(button().disabled).toBe(true);
    const component = fixture.componentInstance as unknown as {
      copy(): Promise<void>;
    };
    await component.copy();
    expect(write).not.toHaveBeenCalled();
    fixture.componentRef.setInput('url', URL1);
    await settle(fixture);
    const first = component.copy();
    await component.copy(); // busy: ignored
    expect(write).toHaveBeenCalledTimes(1);
    fixture.componentRef.setInput('url', URL1 + 'X'); // changed while copying
    release();
    await first;
    await settle(fixture);
    expect(status()).toBeUndefined();
  });
});
