import { DOCUMENT } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  Injector,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { combineLatest, distinctUntilChanged, map } from 'rxjs';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpBoardComponent } from './follow-up-board.component';
import {
  FollowUpSource,
  hasFollowUpControls,
  isTemporaryFollowUpFailure,
  type FollowUpStatus,
} from './follow-up-source';

function linkLabel(s: FollowUpStatus) {
  if (s.demo) return undefined;
  if (s.leavingRoomID) return 'Check private room departure';
  if (s.invitation) return 'Open your private follow-up invitation';
  if (hasFollowUpControls(s)) return 'Private follow-up';
  return undefined;
}

// The private follow-up lives inside the show page (R1, A2): a participant
// stays on /ask/{handle}/{slug}, and a refresh opens it again wherever they are
// assigned, because the status is read again. With `embed`, the room itself
// renders here (the show page); without it (Studio, the planned page) this is
// a link to the show page.
@Component({
  selector: 'qnastage-follow-up-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, FollowUpBoardComponent],
  template: `@if (embed()) {
      @if (embedded(); as s) {
        <section
          class="follow-up"
          aria-label="Private follow-up"
          data-test="follow-up-embed"
        >
          <qnastage-follow-up-board [code]="s.code" [sameActor]="sameActor()" />
        </section>
      }
    } @else if (label(); as text) {
      <a [routerLink]="publicPath() ?? ['/shows']">{{ text }}</a>
    }`,
  styles:
    ':host:empty { display: none } a { display: inline-block; padding: .6rem; } .follow-up { display: block; margin: 1rem 0; }',
})
export class FollowUpLinkComponent {
  readonly code = input.required<string>();
  readonly phase = input.required<string>();
  /** Public show link segments (e.g. `['/ask', handle, slug]`) when not embedded. */
  readonly publicPath = input<readonly string[] | undefined>(undefined);
  /** Render the follow-up room in place (the show page) instead of a link to it. */
  readonly embed = input(false);
  /**
   * Embedded, not open yet, and a confirmed caller (who may be invited any
   * moment): ask again every 8 s, so the invitation opens the room without a
   * reload. Anyone else is asked again on a phase change or when the tab
   * becomes visible, which keeps the audience's load flat.
   */
  readonly eager = input(false);
  readonly callerIdentified = output<{ code: string; user: string }>();
  private readonly viewer = inject(QNASTAGE_AUDIENCE_VIEWER);
  private readonly injector = inject(Injector);
  private readonly doc = inject(DOCUMENT);
  private readonly actor = toSignal(
    combineLatest([this.viewer.signedIn, this.viewer.userID]).pipe(
      map(([signed, uid]) => (signed ? uid : undefined)),
      distinctUntilChanged(),
      map((uid) => (uid ? { uid } : undefined)),
    ),
  );
  protected readonly scope = computed(() => {
    const actor = this.actor();
    return actor ? { actor, code: this.code() } : undefined;
  });
  private readonly last = signal<
    | { scope: { actor: { uid: string }; code: string }; label?: string }
    | undefined
  >(undefined);
  protected readonly label = computed(() => {
    const last = this.last();
    return last && last.scope === this.scope() ? last.label : undefined;
  });

  /**
   * The scope whose room is open here. It stays open once shown, for the
   * same viewer and code, so a status between states never closes the room
   * under the participant; the board itself says when it is over.
   */
  private readonly opened = signal<
    { actor: { uid: string }; code: string } | undefined
  >(undefined);
  protected readonly embedded = computed(() => {
    const scope = this.scope();
    return scope && (this.opened() === scope || this.label())
      ? scope
      : undefined;
  });

  /** The board acts only while the same signed-in viewer is on the same code. */
  protected readonly sameActor = computed(() => {
    const scope = this.embedded();
    return () => !!scope && this.scope() === scope;
  });

  constructor() {
    effect((onCleanup) => {
      const scope = this.scope();
      this.phase();
      // Tracked here, not after an await: a caller confirmed later
      // (eager false → true) restarts the reads.
      const embed = this.embed();
      const eager = this.eager();
      if (!scope) {
        this.last.set(undefined);
        return;
      }
      const op = new AbortController();
      let delay = 2000;
      let timer: ReturnType<typeof setTimeout> | undefined;
      let pending = true;
      let inFlight = false;
      const read = async () => {
        if (!pending || this.doc.hidden || op.signal.aborted) return;
        pending = false;
        inFlight = true;
        try {
          const status = await this.injector
            .get(FollowUpSource)
            .status(scope.code, op.signal);
          if (op.signal.aborted || this.scope() !== scope) return;
          const label = linkLabel(status);
          this.last.set({ scope, label });
          if (label && embed) this.opened.set(scope);
          else if (embed && eager) {
            // A confirmed caller, not invited yet: ask again (the board polls
            // once it is open).
            pending = true;
            timer = setTimeout(read, 8000);
          }
          if (
            (status.callerTurnEnded && status.ownOnAir === false) ||
            (status.invitation && !status.invitation.entryRequestID)
          ) {
            this.callerIdentified.emit({
              code: scope.code,
              user: scope.actor.uid,
            });
          }
        } catch (err) {
          if (op.signal.aborted) return;
          if (!isTemporaryFollowUpFailure(err)) {
            this.last.set(undefined);
            return;
          }
          pending = true;
          timer = setTimeout(read, delay);
          delay = Math.min(60000, delay * 2);
        } finally {
          inFlight = false;
        }
      };
      const visible = () => {
        clearTimeout(timer);
        // The board, once open here, reads for itself.
        if (embed && untracked(this.opened) === scope) return;
        // Back on the tab: ask again unless a read is under way.
        if (!inFlight) pending = true;
        void read();
      };
      this.doc.addEventListener('visibilitychange', visible);
      onCleanup(() => {
        op.abort();
        clearTimeout(timer);
        this.doc.removeEventListener('visibilitychange', visible);
      });
      void read();
    });
  }
}
