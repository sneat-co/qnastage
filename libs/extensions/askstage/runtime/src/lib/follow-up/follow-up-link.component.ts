import {
  ChangeDetectionStrategy,
  Component,
  Injector,
  inject,
  input,
  resource,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpSource } from './follow-up-source';

@Component({
  selector: 'askstage-follow-up-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `@if (access.hasValue()) {
    @let s = access.value();
    @if (
      s.invitation ||
      s.leavingRoomID ||
      s.canTransfer ||
      s.canFollowUp ||
      s.canEditThanks ||
      s.canGrantFollowUpper
    ) {
      <a [routerLink]="['/follow-up', code()]">
        {{
          s.invitation
            ? 'Open your private follow-up invitation'
            : s.leavingRoomID
              ? 'Check private room departure'
              : 'Private follow-up'
        }}
      </a>
    }
  }`,
  styles:
    ':host:empty { display: none } a { display: inline-block; padding: .6rem; }',
})
export class FollowUpLinkComponent {
  readonly code = input.required<string>();
  readonly phase = input.required<string>();
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);
  private readonly uid = toSignal(this.viewer.userID);
  private readonly signed = toSignal(this.viewer.signedIn);
  private readonly injector = inject(Injector);
  protected readonly access = resource({
    params: () =>
      this.signed() && this.uid()
        ? { code: this.code(), uid: this.uid(), phase: this.phase() }
        : undefined,
    loader: ({ params, abortSignal }) =>
      this.injector.get(FollowUpSource).status(params.code, abortSignal),
  });
}
