import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import {
  RenewalInbox,
  RenewalNoticesComponent,
} from './renewal-notices.component';

const subject = 'renewal!20991118T120000Z!space!in_original!';
function row(uid: string, suffix: string, extra = {}) {
  const subjectID = subject + suffix.repeat(64);
  return {
    id: 'amastage%2Erenewal%2E' + subjectID + '%2EpriceChanged',
    data: () => ({
      extension: 'amastage',
      subjectKind: 'renewal',
      eventID: 'priceChanged',
      subjectID,
      userID: uid,
      ...extra,
    }),
  };
}
const snap = (docs: unknown[], fromCache = false) => ({
  docs,
  metadata: { fromCache },
});

describe('buyer renewal notice', () => {
  it('shows only original unread offers and opens the signed plan once for two price revisions', async () => {
    const post = vi.fn(() => of({ ok: true }));
    const unsub = vi.fn();
    let uid: string | undefined;
    const inbox = {
      currentBuyer: () => uid,
      watchBuyer: vi.fn().mockReturnValue(vi.fn()),
      watchUpcoming: vi.fn().mockReturnValue(unsub),
    };
    TestBed.configureTestingModule({
      imports: [RenewalNoticesComponent],
      providers: [
        provideRouter([
          { path: 'purchases', component: RenewalNoticesComponent },
        ]),
        { provide: RenewalInbox, useValue: inbox },
        { provide: SneatApiService, useValue: { post } },
      ],
    });
    const fixture = TestBed.createComponent(RenewalNoticesComponent);
    fixture.detectChanges();
    const auth = inbox.watchBuyer.mock.calls[0][0];
    auth(undefined);
    expect(inbox.watchUpcoming).not.toHaveBeenCalled();
    uid = 'buyer';
    auth(uid);
    expect(inbox.watchUpcoming.mock.calls[0][0]).toBe('buyer');
    const deliver = inbox.watchUpcoming.mock.calls[0][1];
    const owned = [row('buyer', 'a'), row('buyer', 'b')];
    deliver(snap(owned, true));
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('a')).toBeNull();
    deliver(
      snap([
        ...owned,
        row('foreigner', 'c'),
        row('buyer', 'd', { spaceID: 'space' }),
        row('buyer', 'e', { isRead: true }),
        row('buyer', 'f', { subjectID: 'altered' }),
      ]),
    );
    fixture.detectChanges();
    const links = fixture.nativeElement.querySelectorAll('a');
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute('href')).toBe(
      '/purchases?space=space&billing=1#plan-in_original',
    );
    // A normal click acknowledges only these personal inbox rows.
    links[0].click();
    await fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe(
      '/purchases?space=space&billing=1#plan-in_original',
    );
    expect(post.mock.calls).toEqual(
      owned.map((r) => ['notificator/mark_notification_read', { id: r.id }]),
    );
    uid = 'other';
    auth(uid);
    deliver(snap(owned));
    fixture.detectChanges();
    expect(unsub).toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('a')).toBeNull();
    fixture.destroy();
  });
});
