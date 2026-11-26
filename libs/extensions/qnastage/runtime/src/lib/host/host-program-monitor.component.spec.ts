import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it } from 'vitest';
import { HostProgramMonitorComponent } from './host-program-monitor.component';

afterEach(() => TestBed.resetTestingModule());

describe('Show Desk program monitor', () => {
  it('opens a muted destination player only after the host expands it', () => {
    TestBed.configureTestingModule({
      imports: [HostProgramMonitorComponent],
      providers: [provideRouter([])],
    });
    const fixture = TestBed.createComponent(HostProgramMonitorComponent);
    const el = fixture.nativeElement as HTMLElement;
    fixture.componentRef.setInput('watch', [
      { platform: 'youtube', videoID: 'invalid' },
    ]);
    fixture.detectChanges();
    expect(el.querySelector('summary')).toBeNull();
    fixture.componentRef.setInput('watch', [
      { platform: 'youtube', videoID: 'abc123_DEF-' },
    ]);
    fixture.detectChanges();
    const monitor = el.querySelector('details') as HTMLDetailsElement;
    expect(monitor.textContent).toContain('Watch broadcast');
    expect(el.querySelector('iframe')).toBeNull();

    monitor.open = true;
    monitor.dispatchEvent(new Event('toggle'));
    fixture.detectChanges();
    const frame = el.querySelector('iframe');
    expect(frame?.getAttribute('src')).toContain(
      'youtube.com/embed/abc123_DEF-',
    );
    expect(frame?.getAttribute('src')).toContain('mute=1');

    monitor.open = false;
    monitor.dispatchEvent(new Event('toggle'));
    fixture.detectChanges();
    expect(el.querySelector('iframe')).toBeNull();
  });
});
