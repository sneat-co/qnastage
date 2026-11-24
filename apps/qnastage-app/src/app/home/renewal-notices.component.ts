import { Component, effect, inject, Injectable, signal } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { RouterLink } from '@angular/router';
import { getAuth, onAuthStateChanged } from 'firebase/auth';
import {
  collection,
  Firestore,
  onSnapshot,
  query,
  where,
} from 'firebase/firestore';

const prefix = 'renewal!';
const noticeSubject =
  /^renewal!(\d{8}T\d{6}Z)!([a-z0-9_~]{1,30})!([A-Za-z0-9_-]{1,128})![a-f0-9]{64}$/;

interface Notice {
  space: string;
  purchase: string;
  ends: number;
  ids: string[];
}

// Firestore document IDs are opaque. The shared Go inbox may escape dots in
// its IDs, so range by the stored subject and use the actual ID for mark-read.
function renewalNotice(
  id: string,
  data: Record<string, unknown>,
  uid: string,
  now: number,
): Notice | undefined {
  const subject = data['subjectID'];
  const m = typeof subject === 'string' && noticeSubject.exec(subject);
  if (
    !m ||
    data['userID'] !== uid ||
    data['spaceID'] ||
    data['extension'] !== 'qnastage' ||
    data['subjectKind'] !== 'renewal' ||
    data['eventID'] !== 'priceChanged' ||
    data['isRead']
  )
    return;
  const ends = Date.parse(
    m[1].replace(/^(....)(..)(..)T(..)(..)(..)Z$/, '$1-$2-$3T$4:$5:$6Z'),
  );
  if (!(ends > now)) return;
  return { ids: [id], ends, space: m[2], purchase: m[3] };
}

type InboxSnapshot = {
  docs: readonly { id: string; data(): Record<string, unknown> }[];
  metadata: { fromCache: boolean; hasPendingWrites: boolean };
};

@Injectable({ providedIn: 'root' })
export class RenewalInbox {
  private readonly db = inject(Firestore, { optional: true });
  private readonly auth = this.db && getAuth(this.db.app);

  currentBuyer() {
    return this.auth?.currentUser?.uid;
  }

  watchBuyer(visit: (uid?: string) => void) {
    return (
      this.auth &&
      onAuthStateChanged(this.auth, (user) =>
        visit(user && !user.isAnonymous ? user.uid : undefined),
      )
    );
  }

  watchUpcoming(
    uid: string,
    receive: (s: InboxSnapshot) => void,
    failed: () => void,
  ) {
    if (!this.db) return;
    const start =
      new Date().toISOString().slice(0, 19).replace(/[-:]/g, '') + 'Z';
    const feed = query(
      collection(this.db, 'users', uid, 'notifications'),
      where('subjectID', '>=', prefix + start),
      where('subjectID', '<', prefix + '\uf8ff'),
    );
    return onSnapshot(feed, { includeMetadataChanges: true }, receive, failed);
  }
}

@Component({
  selector: 'qnastage-renewal-notices',
  imports: [RouterLink],
  template: `
    @for (n of notices(); track n.space + '/' + n.purchase) {
      <p>
        A renewal price changed.
        <a
          routerLink="/purchases"
          [queryParams]="{ space: n.space, billing: '1' }"
          [fragment]="'plan-' + n.purchase"
          (click)="open(n)"
          >Review this plan in Purchases</a
        >
      </p>
    }
  `,
})
export class RenewalNoticesComponent {
  protected readonly notices = signal<readonly Notice[]>([]);
  private readonly api = inject(SneatApiService);
  private readonly inbox = inject(RenewalInbox);

  protected open(n: Notice) {
    for (const id of n.ids) {
      // Navigation remains usable if the signed mark-read fails and the notice
      // stays unread. The endpoint always derives the recipient from auth.
      this.api
        .post('notificator/mark_notification_read', { id })
        .subscribe({ error: () => undefined });
    }
  }

  constructor() {
    effect((cleanup) => {
      let unsubscribe: (() => void) | undefined;
      let expiry: ReturnType<typeof setTimeout> | undefined;
      let generation = 0;
      const reset = () => {
        generation++;
        unsubscribe?.();
        clearTimeout(expiry);
        this.notices.set([]);
      };
      const stopAuth = this.inbox.watchBuyer((uid) => {
        reset();
        if (!uid) return;
        const visit = generation;
        unsubscribe = this.inbox.watchUpcoming(
          uid,
          (snapshot) => {
            if (visit !== generation || this.inbox.currentBuyer() !== uid)
              return;
            clearTimeout(expiry);
            const render = () => {
              if (visit !== generation || this.inbox.currentBuyer() !== uid)
                return;
              const rows = new Map<string, Notice>();
              const now = Date.now();
              for (const doc of snapshot.docs) {
                const n = renewalNotice(doc.id, doc.data(), uid, now);
                if (!n) continue;
                const key = n.space + '/' + n.purchase;
                const existing = rows.get(key);
                if (existing) existing.ids.push(doc.id);
                else rows.set(key, n);
              }
              const notices = [...rows.values()];
              this.notices.set(notices);
              if (notices.length) {
                const earliest = Math.min(...notices.map((n) => n.ends));
                expiry = setTimeout(
                  render,
                  Math.min(earliest - now, 2147483647),
                );
              }
            };
            if (
              snapshot.metadata.fromCache ||
              snapshot.metadata.hasPendingWrites
            )
              this.notices.set([]);
            else render();
          },
          () => {
            if (visit === generation) reset();
          },
        );
      });
      cleanup(() => {
        stopAuth?.();
        reset();
      });
    });
  }
}
