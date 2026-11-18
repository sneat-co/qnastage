import { DOCUMENT } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  FollowUpSource,
  defaultThanks,
  hasFollowUpControls,
  type FollowUpStatus,
} from './follow-up-source';

export function callerClosing(status: FollowUpStatus) {
  if (status.leavingRoomID) return { leaving: true };
  if (status.invitation)
    return {
      invitation: status.invitation.name,
      message: status.thankYouMessage.trim() || defaultThanks,
    };
  if (status.callerTurnEnded === true && status.ownOnAir === false)
    return { message: status.thankYouMessage.trim() || defaultThanks };
  return undefined;
}

/** Mounted only for a personally confirmed past/current caller and one viewer generation. */
@Component({
  selector: 'askstage-caller-follow-up',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (closing(); as result) {
      <section aria-live="polite">
        @if (result.leaving) {
          <h2>Finishing your departure</h2>
          <a [routerLink]="['/follow-up', code()]"
            >Check private room departure</a
          >
        } @else if (result.invitation) {
          <p>{{ result.message }}</p>
          <h2>Your follow-up invitation</h2>
          <p>The host invited you to {{ result.invitation }}.</p>
          <a [routerLink]="['/follow-up', code()]">Open private follow-up</a>
        } @else if (result.message) {
          <p>{{ result.message }}</p>
        }
      </section>
    } @else if (problem()) {
      <p role="status">
        Your follow-up status is unavailable.
        <button (click)="refresh()">Check again</button>
      </p>
    }
    @if (showStaffLink()) {
      <a [routerLink]="['/follow-up', code()]">Private follow-up</a>
    }
  `,
  styles: [
    'section{margin:1rem 0;padding:1rem;border-inline-start:3px solid var(--ion-color-primary);background:var(--ion-background-color,#fff)}section p{white-space:pre-line;overflow-wrap:anywhere}',
  ],
})
export class CallerFollowUpComponent implements OnInit {
  readonly code = input.required<string>();
  private readonly api = inject(FollowUpSource);
  private readonly doc = inject(DOCUMENT);
  private readonly destroy = inject(DestroyRef);
  private active?: AbortController;
  private timer?: ReturnType<typeof setTimeout>;
  private disposed = false;
  private nextIdleDelay = 8000;
  protected readonly problem = signal(false);
  protected readonly showStaffLink = signal(false);
  protected readonly closing =
    signal<ReturnType<typeof callerClosing>>(undefined);
  ngOnInit() {
    const visibility = () => {
      clearTimeout(this.timer);
      if (this.doc.visibilityState === 'visible') {
        this.nextIdleDelay = 8000;
        void this.refresh();
      } else {
        this.active?.abort();
        this.active = undefined;
        this.closing.set(undefined);
        this.showStaffLink.set(false);
      }
    };
    this.doc.addEventListener('visibilitychange', visibility);
    this.destroy.onDestroy(() => {
      this.disposed = true;
      this.active?.abort();
      clearTimeout(this.timer);
      this.doc.removeEventListener('visibilitychange', visibility);
    });
    void this.refresh();
  }
  async refresh() {
    if (this.disposed || this.active || this.doc.visibilityState === 'hidden')
      return;
    clearTimeout(this.timer);
    const op = new AbortController();
    this.active = op;
    let live = false;
    let received = false;
    try {
      const status = await this.api.status(this.code(), op.signal);
      if (op.signal.aborted) return;
      live = status.liveFollowUp === true;
      received = true;
      this.problem.set(false);
      this.closing.set(callerClosing(status));
      this.showStaffLink.set(
        hasFollowUpControls(status) &&
          !status.invitation &&
          !status.leavingRoomID,
      );
    } catch {
      if (!op.signal.aborted) {
        this.closing.set(undefined);
        this.showStaffLink.set(false);
        this.problem.set(true);
      }
    } finally {
      if (this.active === op) {
        this.active = undefined;
        if (
          !this.disposed &&
          (!received ||
            live ||
            !!this.closing()?.invitation ||
            this.closing()?.leaving === true) &&
          !this.doc.hidden
        ) {
          const delay = live || this.closing() ? 8000 : this.nextIdleDelay;
          this.nextIdleDelay = this.closing()
            ? 8000
            : Math.min(delay * 2, 60000);
          this.timer = setTimeout(() => void this.refresh(), delay);
        }
      }
    }
  }
}
