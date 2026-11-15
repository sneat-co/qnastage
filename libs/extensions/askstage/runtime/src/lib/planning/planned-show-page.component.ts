// askstage.tv/{code} for a plan, as its Space's owner and admins see it
// (show_by_code; Sheet 1a Q4, R5). Everyone else never reaches this page: the
// route falls through to the audience page, which says "no such show".
// Entry: create (replaceUrl), the /shows list, a deep link, Save or Cancel
// on the edit page. Exits: Edit → /{code}/edit; Delete (confirmed) →
// /shows?space= (replaceUrl); "My shows" → /shows?space=.
// Stays here: the level (edit_show), Publish (publish_show: the badge turns
// "Published") and, once published, Cancel (cancel_show, confirmed: the
// badge turns "Cancelled").
//
// show_by_code answers plans only, so a published show is on this page only
// in the visit that published it; reloaded, its address is the public page.

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { LEVEL_TEXT, startText, STATE_TEXT } from './plan-labels';
import {
  ASKSTAGE_PLANNING_API,
  type PlannedShow,
  type ShowLevelKind,
} from './planning-api';
import {
  CANCEL_CONFIRM,
  DELETE_CONFIRM,
  cancelErrorText,
} from './planning-actions';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { isNoSuchShow, planningErrorText } from './planning-errors';
import { PlanLookup } from './planning-routes';

type PageState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'missing' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'deleted' }
  | { readonly kind: 'show'; readonly show: PlannedShow };

type Busy = 'level' | 'publish' | 'delete' | 'cancel' | undefined;

@Component({
  selector: 'askstage-planned-show-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    RouterLink,
    IonBadge,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSegment,
    IonSegmentButton,
    IonSkeletonText,
    IonSpinner,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title><a routerLink="/" class="brand">AskStage.tv</a></ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        @let st = $state();
        @switch (st.kind) {
          @case ('loading') {
            <ion-card data-test="loading">
              <ion-item-divider color="light">
                <ion-label><h2>Loading the plan</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item
                  ><ion-skeleton-text animated style="width: 60%"
                /></ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('missing') {
            <ion-card data-test="missing" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>No such show</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap"
                    >No show answers to the code <strong>{{ code() }}</strong
                    >.</ion-label
                  >
                </ion-item>
                <ion-item>
                  <ion-button routerLink="/shows" fill="outline"
                    >My shows</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('failed') {
            <ion-card data-test="failed" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>We could not load the plan</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap problem">{{
                    st.text
                  }}</ion-label>
                  <ion-button slot="end" fill="outline" (click)="reload()"
                    >Retry</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('deleted') {
            <ion-card data-test="deleted" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>Deleted</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item><ion-label>The plan is deleted.</ion-label></ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('show') {
            @let show = st.show;
            @let planning = show.state === 'planning';
            <header class="head">
              <h1 data-test="title">{{ show.title }}</h1>
              <div class="meta">
                @for (s of [show.state]; track s) {
                  <ion-badge
                    class="badge-swap"
                    data-test="state"
                    [color]="stateText[s].color"
                    >{{ stateText[s].label }}</ion-badge
                  >
                }
                <ion-note>askstage.tv/{{ show.code }}</ion-note>
                @if (startOf(show); as when) {
                  <ion-note data-test="start">{{ when }}</ion-note>
                }
              </div>
            </header>

            @if (show.state === 'scheduled') {
              <ion-card data-test="published" animate.enter="enter">
                <ion-item-divider color="light">
                  <ion-label><h2>Published</h2></ion-label>
                </ion-item-divider>
                <ion-list lines="none">
                  <ion-item>
                    <ion-label class="ion-text-wrap">
                      The show is public. Its page at askstage.tv/{{
                        show.code
                      }}
                      opens to everyone within about a minute.
                    </ion-label>
                  </ion-item>
                </ion-list>
              </ion-card>
            }
            @if (show.state === 'cancelled') {
              <ion-card data-test="cancelled" animate.enter="enter">
                <ion-item-divider color="light">
                  <ion-label><h2>Cancelled</h2></ion-label>
                </ion-item-divider>
                <ion-list lines="none">
                  <ion-item>
                    <ion-label class="ion-text-wrap">
                      The show page says Cancelled. Questions are no longer
                      shown.
                    </ion-label>
                  </ion-item>
                </ion-list>
              </ion-card>
            }

            <ion-card>
              <ion-item-divider color="light">
                <ion-label><h2>Agenda</h2></ion-label>
                @if (planning) {
                  <ion-button
                    slot="end"
                    fill="clear"
                    size="small"
                    data-test="edit"
                    [disabled]="!!$busy()"
                    [routerLink]="['/', show.code, 'edit']"
                    >Edit</ion-button
                  >
                }
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <!-- Not ion-text-wrap: its white-space: normal !important
                       would drop the agenda's line breaks. -->
                  <ion-label class="agenda" data-test="agenda">
                    @if (show.description) {
                      {{ show.description }}
                    } @else {
                      <span class="hint">No agenda yet.</span>
                    }
                  </ion-label>
                </ion-item>
                @if (planning) {
                  <ion-item>
                    <ion-note class="ion-text-wrap hint"
                      >Only you and your team's admins can see this page until
                      you publish. Everyone else sees "no such show".</ion-note
                    >
                  </ion-item>
                }
              </ion-list>
            </ion-card>

            @if (planning) {
              <ion-card>
                <ion-item-divider color="light">
                  <ion-label><h2>Level</h2></ion-label>
                </ion-item-divider>
                <ion-list lines="none">
                  <ion-item>
                    <ion-segment
                      data-test="level"
                      [value]="show.level.kind"
                      [disabled]="!!$busy()"
                      (ionChange)="setLevel($any($event).detail.value)"
                    >
                      <ion-segment-button value="text"
                        ><ion-label>{{
                          levelText.text
                        }}</ion-label></ion-segment-button
                      >
                      <ion-segment-button value="video"
                        ><ion-label>{{
                          levelText.video
                        }}</ion-label></ion-segment-button
                      >
                    </ion-segment>
                  </ion-item>
                  <ion-item>
                    <ion-note class="ion-text-wrap hint"
                      >You can change the level until you publish. It is fixed
                      from then on.</ion-note
                    >
                  </ion-item>
                </ion-list>
              </ion-card>
            }

            @if ($error(); as e) {
              <ion-list
                lines="none"
                animate.enter="enter"
                animate.leave="leave"
              >
                <ion-item>
                  <ion-label class="ion-text-wrap problem" data-test="error">{{
                    e
                  }}</ion-label>
                  @if ($offerDelete()) {
                    <ion-button
                      slot="end"
                      fill="outline"
                      color="danger"
                      data-test="offer-delete"
                      (click)="deletePlan(show)"
                      >Delete</ion-button
                    >
                  }
                </ion-item>
              </ion-list>
            }

            <div class="actions">
              @if (planning) {
                <ion-button
                  data-test="publish"
                  [disabled]="!!$busy() || !show.start"
                  (click)="publish(show)"
                >
                  @if ($busy() === 'publish') {
                    <ion-spinner name="dots" />
                  } @else if (show.level.kind === 'video') {
                    Publish
                  } @else {
                    Publish for free
                  }
                </ion-button>
                <ion-button
                  fill="outline"
                  color="danger"
                  data-test="delete"
                  [disabled]="!!$busy()"
                  (click)="deletePlan(show)"
                >
                  @if ($busy() === 'delete') {
                    <ion-spinner name="dots" />
                  } @else {
                    Delete
                  }
                </ion-button>
              }
              @if (show.state === 'scheduled') {
                <ion-button
                  fill="outline"
                  color="danger"
                  data-test="cancel-show"
                  [disabled]="!!$busy()"
                  (click)="cancelShow(show)"
                >
                  @if ($busy() === 'cancel') {
                    <ion-spinner name="dots" />
                  } @else {
                    Cancel show
                  }
                </ion-button>
              }
              <ion-button
                fill="clear"
                [routerLink]="['/shows']"
                [queryParams]="{ space: show.spaceID }"
                >My shows</ion-button
              >
            </div>
            @if (planning && !show.start) {
              <ion-note class="ion-text-wrap hint no-date" data-test="no-date"
                >Publishing needs a date and time for the show. Setting one here
                is coming soon.</ion-note
              >
            }
          }
        }
      </div>
    </ion-content>
  `,
})
export class PlannedShowPageComponent {
  private readonly api = inject(ASKSTAGE_PLANNING_API);
  private readonly dialogs = inject(ASKSTAGE_PLANNING_DIALOGS);
  private readonly lookup = inject(PlanLookup);
  private readonly router = inject(Router);

  /** The show code from the address. */
  readonly code = input.required<string>();

  protected readonly levelText = LEVEL_TEXT;
  protected readonly stateText = STATE_TEXT;
  protected readonly startOf = startText;
  protected readonly $state = signal<PageState>({ kind: 'loading' });
  protected readonly $busy = signal<Busy>(undefined);
  protected readonly $error = signal<string | undefined>(undefined);
  /** cancel_show answered that the show is still a plan: offer Delete. */
  protected readonly $offerDelete = signal(false);
  protected readonly $show = computed(() => {
    const st = this.$state();
    return st.kind === 'show' ? st.show : undefined;
  });

  constructor() {
    effect(() => {
      const code = this.code();
      untracked(() => this.load(code, this.lookup.take(code)));
    });
  }

  protected reload(): void {
    this.load(this.code());
  }

  private setError(text: string | undefined, offerDelete = false): void {
    this.$error.set(text);
    this.$offerDelete.set(offerDelete);
  }

  private async load(code: string, held?: PlannedShow): Promise<void> {
    this.$state.set({ kind: 'loading' });
    this.setError(undefined);
    let show: PlannedShow;
    try {
      show = held ?? (await this.api.showByCode(code));
    } catch (err) {
      this.$state.set(
        isNoSuchShow(err)
          ? { kind: 'missing' }
          : {
              kind: 'failed',
              text: planningErrorText(
                err,
                'We could not load the plan. Check the connection and retry.',
              ),
            },
      );
      return;
    }
    this.$state.set(
      show.state === 'planning' ? { kind: 'show', show } : { kind: 'missing' },
    );
  }

  protected async setLevel(kind: ShowLevelKind): Promise<void> {
    const show = this.$show();
    if (!show || this.$busy() || kind === show.level.kind) return;
    this.$busy.set('level');
    this.setError(undefined);
    this.$state.set({ kind: 'show', show: { ...show, level: { kind } } });
    try {
      const saved = await this.api.editShow({
        spaceID: show.spaceID,
        showID: show.id,
        level: { kind },
      });
      this.$state.set({ kind: 'show', show: saved });
    } catch (err) {
      this.$state.set({ kind: 'show', show });
      this.setError(
        planningErrorText(err, 'The level was not changed. Try again.'),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async publish(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set('publish');
    this.setError(undefined);
    try {
      const published = await this.api.publishShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$state.set({ kind: 'show', show: published });
    } catch (err) {
      this.setError(
        planningErrorText(
          err,
          'We could not tell whether the show was published. Reload the page to check.',
          'publish',
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async cancelShow(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.setError(undefined);
    if (!(await this.dialogs.confirm(CANCEL_CONFIRM))) return;
    this.$busy.set('cancel');
    try {
      const cancelled = await this.api.cancelShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$state.set({ kind: 'show', show: cancelled });
    } catch (err) {
      const e = cancelErrorText(err, show);
      this.setError(e.text, e.offerDelete);
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async deletePlan(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.setError(undefined);
    if (!(await this.dialogs.confirm(DELETE_CONFIRM(show.code)))) return;
    this.$busy.set('delete');
    try {
      // Success also when the plan is already gone (delete_show.json).
      await this.api.deleteShow({ spaceID: show.spaceID, showID: show.id });
      this.$state.set({ kind: 'deleted' });
      await this.router.navigate(['/shows'], {
        queryParams: { space: show.spaceID },
        replaceUrl: true,
      });
    } catch (err) {
      this.setError(
        planningErrorText(
          err,
          'We could not tell whether the plan was deleted. Try again.',
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }
}
