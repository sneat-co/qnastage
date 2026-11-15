// /shows/new?space=: plan a show. Title, agenda, the level (Text · free /
// Video · paid, Sheet 1c P1) and the expected audience (small by default,
// P3). No date yet: the dating routes are not built.
// Entry: /shows "Plan a show". Exits: Create → /{code} (replaceUrl);
// Cancel → /shows?space=. A refusal stays here with its text.

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { AUDIENCE_TEXT, LEVEL_TEXT } from './plan-labels';
import {
  AGENDA_MAX_BYTES,
  newPlanRequestID,
  planProblems,
  TITLE_MAX_BYTES,
} from './plan-form';
import {
  ASKSTAGE_PLAN_PUBLISHING,
  DEFAULT_LEVEL,
  type ShowLevelKind,
} from './plan-publishing';
import { ASKSTAGE_PLANNER } from './planner';
import {
  ASKSTAGE_PLANNING_API,
  type AudienceSize,
  COUNTERS_OF,
  DEFAULT_CALLER_SECONDS,
  DEFAULT_VISIBILITY,
} from './planning-api';
import { planningErrorText } from './planning-errors';
import { PlanLookup } from './planning-routes';

@Component({
  selector: 'askstage-new-show-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    RouterLink,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSegment,
    IonSegmentButton,
    IonSpinner,
    IonTextarea,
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
        <header class="head"><h1>Plan a show</h1></header>
        @let spaces = $spaces();
        @if (spaces && !$spaceID()) {
          <ion-card data-test="no-space">
            <ion-item-divider color="light">
              <ion-label><h2>No space to plan in</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap">
                  Shows are planned in a space where you are an owner or an
                  admin.
                </ion-label>
              </ion-item>
              <ion-item>
                <ion-button routerLink="/shows" fill="outline"
                  >My shows</ion-button
                >
              </ion-item>
            </ion-list>
          </ion-card>
        } @else {
          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>The show</h2></ion-label>
            </ion-item-divider>
            <ion-list>
              <ion-item>
                <ion-input
                  data-test="title"
                  label="Title"
                  labelPlacement="stacked"
                  placeholder="AMA: home studios"
                  [value]="$title()"
                  [disabled]="$sending()"
                  (ionInput)="$title.set($any($event).detail.value ?? '')"
                />
              </ion-item>
              <ion-item>
                <ion-textarea
                  data-test="agenda"
                  label="Agenda"
                  labelPlacement="stacked"
                  placeholder="What the show is about (optional)"
                  [autoGrow]="true"
                  [rows]="3"
                  [value]="$agenda()"
                  [disabled]="$sending()"
                  (ionInput)="$agenda.set($any($event).detail.value ?? '')"
                />
              </ion-item>
              <ion-item lines="none">
                <ion-note class="hint"
                  >Title up to {{ titleMax }} bytes, agenda up to
                  {{ agendaMax }}.</ion-note
                >
              </ion-item>
            </ion-list>
          </ion-card>

          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>Level</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-segment
                  data-test="level"
                  [value]="$level()"
                  [disabled]="$sending()"
                  (ionChange)="$level.set($any($event).detail.value)"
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
                <ion-note class="ion-text-wrap hint">
                  @if ($level() === 'text') {
                    Text questions and votes. Publishing is free.
                  } @else {
                    Video questions and streaming, paid at Publish. Paid video
                    shows are not available yet; you can still plan one.
                  }
                  You can change the level until you publish.
                </ion-note>
              </ion-item>
            </ion-list>
          </ion-card>

          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>Expected audience</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-segment
                  data-test="audience"
                  [value]="$audience()"
                  [disabled]="$sending()"
                  (ionChange)="$audience.set($any($event).detail.value)"
                >
                  <ion-segment-button value="small"
                    ><ion-label>{{
                      audienceText.small.label
                    }}</ion-label></ion-segment-button
                  >
                  <ion-segment-button value="large"
                    ><ion-label>{{
                      audienceText.large.label
                    }}</ion-label></ion-segment-button
                  >
                </ion-segment>
              </ion-item>
              <ion-item>
                <ion-note class="ion-text-wrap hint">{{
                  audienceText[$audience()].hint
                }}</ion-note>
              </ion-item>
            </ion-list>
          </ion-card>

          @if ($shownProblems().length || $error()) {
            <ion-list lines="none" data-test="problems">
              @for (p of $shownProblems(); track p) {
                <ion-item
                  ><ion-label class="ion-text-wrap problem">{{
                    p
                  }}</ion-label></ion-item
                >
              }
              @if ($error(); as e) {
                <ion-item
                  ><ion-label class="ion-text-wrap problem" data-test="error">{{
                    e
                  }}</ion-label></ion-item
                >
              }
            </ion-list>
          }
          <div class="actions">
            <ion-button
              data-test="create"
              [disabled]="$sending() || !$spaceID()"
              (click)="create()"
            >
              @if ($sending()) {
                <ion-spinner name="dots" />
              } @else {
                Create the plan
              }
            </ion-button>
            <ion-button
              fill="clear"
              data-test="cancel"
              [disabled]="$sending()"
              [routerLink]="['/shows']"
              [queryParams]="{ space: $spaceID() }"
              >Cancel</ion-button
            >
          </div>
        }
      </div>
    </ion-content>
  `,
})
export class NewShowPageComponent {
  private readonly api = inject(ASKSTAGE_PLANNING_API);
  private readonly publishing = inject(ASKSTAGE_PLAN_PUBLISHING);
  private readonly lookup = inject(PlanLookup);
  private readonly router = inject(Router);
  private readonly planner = inject(ASKSTAGE_PLANNER);

  /** `?space=`: the Space to plan in. */
  readonly space = input<string | undefined>(undefined);

  protected readonly titleMax = TITLE_MAX_BYTES;
  protected readonly agendaMax = AGENDA_MAX_BYTES;
  protected readonly levelText = LEVEL_TEXT;
  protected readonly audienceText = AUDIENCE_TEXT;

  protected readonly $spaces = toSignal(this.planner.spaces, {
    initialValue: undefined,
  });
  protected readonly $spaceID = computed(() => {
    const spaces = this.$spaces();
    if (!spaces?.length) return undefined;
    const asked = this.space();
    return spaces.some((s) => s.id === asked) ? asked : spaces[0].id;
  });

  protected readonly $title = signal('');
  protected readonly $agenda = signal('');
  protected readonly $level = signal<ShowLevelKind>(DEFAULT_LEVEL);
  protected readonly $audience = signal<AudienceSize>('small');
  protected readonly $sending = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  private readonly $tried = signal(false);
  protected readonly $shownProblems = computed(() =>
    this.$tried()
      ? planProblems({ title: this.$title(), description: this.$agenda() })
      : [],
  );

  /**
   * Drawn once for this form. A retry after a lost answer sends the same one,
   * and the server answers the plan it already made (create_show_repeat.json).
   */
  private readonly requestID = newPlanRequestID();

  protected async create(): Promise<void> {
    const spaceID = this.$spaceID();
    if (!spaceID || this.$sending()) return;
    this.$tried.set(true);
    this.$error.set(undefined);
    const draft = { title: this.$title(), description: this.$agenda() };
    if (planProblems(draft).length) return;
    this.$sending.set(true);
    try {
      const description = draft.description.trim();
      const show = await this.api.createShow({
        spaceID,
        requestID: this.requestID,
        title: draft.title.trim(),
        ...(description ? { description } : {}),
        settings: {
          visibility: DEFAULT_VISIBILITY,
          callerSeconds: DEFAULT_CALLER_SECONDS,
          counters: COUNTERS_OF[this.$audience()],
        },
      });
      // The level has no route on create yet (plan-publishing.ts). A failure
      // here leaves the plan at the default level, which its page shows and
      // lets the owner change.
      await this.publishing
        .setLevel(show.spaceID, show.id, this.$level())
        .catch(console.error);
      this.lookup.hold(show);
      await this.router.navigate(['/', show.code], { replaceUrl: true });
    } catch (err) {
      this.$error.set(
        planningErrorText(
          err,
          'We could not tell whether the plan was made. Send it again: it will not be made twice.',
        ),
      );
    } finally {
      this.$sending.set(false);
    }
  }
}
