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
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { combineLatest, distinctUntilChanged, map } from 'rxjs';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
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

@Component({
  selector: 'askstage-follow-up-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `@if (label(); as text) {
    <a [routerLink]="['/follow-up', code()]">{{ text }}</a>
  }`,
  styles:
    ':host:empty { display: none } a { display: inline-block; padding: .6rem; }',
})
export class FollowUpLinkComponent {
  readonly code = input.required<string>();
  readonly phase = input.required<string>();
  readonly callerIdentified = output<{ code: string; user: string }>();
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);
  private readonly injector = inject(Injector);
  private readonly doc = inject(DOCUMENT);
  private readonly actor = toSignal(
    combineLatest([this.viewer.signedIn, this.viewer.userID]).pipe(
      map(([signed, uid]) => (signed ? uid : undefined)),
      distinctUntilChanged(),
      map((uid) => (uid ? { uid } : undefined)),
    ),
  );
  private readonly scope = computed(() => {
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

  constructor() {
    effect((onCleanup) => {
      const scope = this.scope();
      this.phase();
      if (!scope) {
        this.last.set(undefined);
        return;
      }
      const op = new AbortController();
      let delay = 2000;
      let timer: ReturnType<typeof setTimeout> | undefined;
      let pending = true;
      const read = async () => {
        if (!pending || this.doc.hidden || op.signal.aborted) return;
        pending = false;
        try {
          const status = await this.injector
            .get(FollowUpSource)
            .status(scope.code, op.signal);
          if (op.signal.aborted || this.scope() !== scope) return;
          this.last.set({ scope, label: linkLabel(status) });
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
        }
      };
      const visible = () => {
        clearTimeout(timer);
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
