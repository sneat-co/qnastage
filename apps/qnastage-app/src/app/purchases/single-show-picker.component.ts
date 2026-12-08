import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  resource,
} from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import {
  QNASTAGE_PLANNING_API,
  type PlannedShow,
} from '@sneat/extension-qnastage';

@Component({
  selector: 'qnastage-single-show-picker',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  styles: `
    label,
    select {
      display: block;
    }
    select {
      box-sizing: border-box;
      width: 100%;
      max-width: 100%;
      min-height: 44px;
      margin-block: 0.35rem 1rem;
      font: inherit;
    }
    a,
    button {
      display: inline-flex;
      min-height: 44px;
      align-items: center;
    }
  `,
  template: `
    <p>
      {{ audience() }} subscribers or followers · €{{ price() }} for one video
      show
    </p>
    @if (drafts.error()) {
      <p role="alert">Your shows could not be loaded.</p>
      <button (click)="drafts.reload()">Retry</button>
    } @else if (drafts.hasValue()) {
      @if (drafts.value().shows.length) {
        <label
          >Show
          <select [value]="selected()?.id ?? ''" (change)="choose($event)">
            <option value="">Choose a draft show</option>
            @for (show of drafts.value().shows; track show.id) {
              <option [value]="show.id">
                {{ show.title }} · {{ show.code }}
              </option>
            }
          </select>
        </label>
      } @else {
        <p>This team has no draft shows.</p>
      }
      @if (requestedShow() && !selected()) {
        <p role="alert">This show is unavailable for checkout in this team.</p>
      }
      @if (selected(); as show) {
        @if (askHandle(); as handle) {
          <a
            [routerLink]="['/studio/p', handle, show.code]"
            [queryParams]="{
              singleTier: tier(),
              space: organizer().spaceID,
              show: show.id,
            }"
            >Open {{ show.title }} for single-show checkout</a
          >
        } @else {
          <a routerLink="/studio"
            >Open {{ show.title }} for single-show checkout</a
          >
        }
      }
      <p>
        @if (askHandle(); as handle) {
          <a
            [routerLink]="['/studio/p', handle, 'new-show']"
            [queryParams]="{ singleTier: tier() }"
            >Plan a new video show</a
          >
        } @else {
          <a routerLink="/studio">Plan a new video show</a>
        }
      </p>
    } @else {
      <p role="status">Loading draft shows…</p>
    }
  `,
})
export class SingleShowPickerComponent {
  readonly organizer = input.required<{ userID: string; spaceID: string }>();
  readonly requestedShow = input<string | null>(null);
  readonly tier = input.required<string>();
  readonly audience = input.required<string>();
  readonly price = input.required<number>();
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  protected readonly drafts = resource({
    params: () => this.organizer(),
    loader: async ({ params }) => {
      const [shows, askPage] = await Promise.all([
        this.api.planningShows(params.spaceID),
        this.api.getAskPage?.(params.spaceID).catch(() => null) ??
          Promise.resolve(null),
      ]);
      return {
        handle: askPage?.handle ?? null,
        shows: shows.filter(
          (s) => s.spaceID === params.spaceID && s.state === 'planning',
        ),
      };
    },
  });
  protected readonly askHandle = computed(() =>
    this.drafts.hasValue() ? this.drafts.value().handle : null,
  );
  protected readonly selected = computed<PlannedShow | undefined>(() =>
    this.drafts.hasValue()
      ? this.drafts.value().shows.find((s) => s.id === this.requestedShow())
      : undefined,
  );
  protected choose(event: Event): void {
    const id = (event.target as HTMLSelectElement).value;
    if (
      id &&
      (!this.drafts.hasValue() ||
        !this.drafts.value().shows.some((s) => s.id === id))
    )
      return;
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { space: this.organizer().spaceID, show: id || null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }
}
