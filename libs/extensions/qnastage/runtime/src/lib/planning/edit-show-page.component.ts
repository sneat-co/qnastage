// askstage.tv/show/{code}/edit: change a plan's title and agenda (edit_show).
// Entry: the planned page's Edit. Exits: Save → /{code} (replaceUrl), with
// the saved plan; Cancel → /{code}. A refusal stays here with its text.

import { QNASTAGE_APP_HOME } from '../app-home';
import {
  defaultShowSlug,
  normalizeShowSlug,
  validateShowSlug,
} from '../show-urls';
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
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { ShowChannelFieldsComponent } from './show-channel-fields.component';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  AGENDA_MAX_BYTES,
  leftText,
  planProblems,
  TITLE_MAX_BYTES,
} from './plan-form';
import {
  QNASTAGE_PLANNING_API,
  type EditShowBody,
  type PlannedShow,
} from './planning-api';
import { isNoSuchShow, planningErrorText } from './planning-errors';
import { PlanLookup } from './planning-routes';

type PageState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'missing' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'ready'; readonly show: PlannedShow };

@Component({
  selector: 'qnastage-edit-show-page',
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
    ShowChannelFieldsComponent,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonSkeletonText,
    IonSpinner,
    IonTextarea,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title
          ><a [routerLink]="appHome" class="brand">AskStage.TV</a></ion-title
        >
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        <header class="head"><h1>Edit the plan</h1></header>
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
                    >No plan answers to the code <strong>{{ code() }}</strong
                    >.</ion-label
                  >
                </ion-item>
                <ion-item>
                  <ion-button routerLink="/studio" fill="outline"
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
          @case ('ready') {
            <ion-card>
              <ion-item-divider color="light">
                <ion-label><h2>The show</h2></ion-label>
              </ion-item-divider>
              <ion-list>
                <ion-item>
                  <ion-input
                    data-test="title"
                    label="Title"
                    [helperText]="$titleLeft()"
                    labelPlacement="stacked"
                    [value]="$title()"
                    [disabled]="$sending()"
                    (ionInput)="$title.set($any($event).detail.value ?? '')"
                  />
                </ion-item>
                <ion-item>
                  <ion-input
                    data-test="show-slug"
                    [label]="
                      'Show URL (askstage.tv/ask/' +
                      (handle() || 'your-page') +
                      '/)'
                    "
                    helperText="Letters, numbers, and hyphens (e.g. 2026-12-20 or friday-qa)."
                    labelPlacement="stacked"
                    [value]="$slug()"
                    [disabled]="$sending()"
                    (ionInput)="$slug.set($any($event).detail.value ?? '')"
                  />
                </ion-item>
                <ion-item>
                  <ion-textarea
                    data-test="agenda"
                    label="Agenda"
                    [helperText]="$agendaLeft()"
                    labelPlacement="stacked"
                    [autoGrow]="true"
                    [rows]="3"
                    [value]="$agenda()"
                    [disabled]="$sending()"
                    (ionInput)="$agenda.set($any($event).detail.value ?? '')"
                  />
                </ion-item>
                @if (st.show.level.kind === 'video') {
                  <qnastage-show-channel-fields
                    [(platform)]="$platform"
                    [(handle)]="$handle"
                    [disabled]="$sending()"
                  />
                }
              </ion-list>
            </ion-card>
            @if ($shownProblems().length || $error()) {
              <ion-list
                lines="none"
                data-test="problems"
                animate.enter="enter"
                animate.leave="leave"
              >
                @for (p of $shownProblems(); track p) {
                  <ion-item
                    ><ion-label class="ion-text-wrap problem">{{
                      p
                    }}</ion-label></ion-item
                  >
                }
                @if ($error(); as e) {
                  <ion-item
                    ><ion-label
                      class="ion-text-wrap problem"
                      data-test="error"
                      >{{ e }}</ion-label
                    ></ion-item
                  >
                }
              </ion-list>
            }
            <div class="actions">
              <ion-button
                data-test="save"
                [disabled]="$sending()"
                (click)="save(st.show)"
              >
                @if ($sending()) {
                  <ion-spinner name="dots" />
                } @else {
                  Save
                }
              </ion-button>
              <ion-button
                fill="clear"
                data-test="cancel"
                [disabled]="$sending()"
                [routerLink]="
                  handle()
                    ? ['/studio/p', handle(), st.show.code]
                    : ['/studio']
                "
                [queryParams]="checkoutQuery()"
                >Cancel</ion-button
              >
            </div>
          }
        }
      </div>
    </ion-content>
  `,
})
export class EditShowPageComponent {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly lookup = inject(PlanLookup);
  private readonly router = inject(Router);

  readonly handle = input<string>();
  readonly code = input.required<string>();
  readonly singleTier = input<string>();
  readonly space = input<string>();
  readonly show = input<string>();
  protected readonly checkoutQuery = computed(() =>
    this.singleTier() === undefined
      ? null
      : {
          singleTier: this.singleTier(),
          space: this.space(),
          show: this.show(),
        },
  );

  protected readonly $state = signal<PageState>({ kind: 'loading' });
  protected readonly $title = signal('');
  protected readonly $slug = signal(defaultShowSlug());
  protected readonly $platform = signal('youtube');
  protected readonly $handle = signal('');
  protected readonly $agenda = signal('');
  protected readonly $sending = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  private readonly $tried = signal(false);
  protected readonly $titleLeft = computed(() =>
    leftText(this.$title(), TITLE_MAX_BYTES),
  );
  protected readonly $agendaLeft = computed(() =>
    leftText(this.$agenda(), AGENDA_MAX_BYTES),
  );
  protected readonly $shownProblems = computed(() => {
    if (!this.$tried()) return [];
    const base = planProblems({
      title: this.$title(),
      description: this.$agenda(),
    });
    const slugErr = validateShowSlug(this.$slug());
    return slugErr ? [...base, slugErr] : base;
  });

  constructor() {
    effect(() => {
      const code = this.code();
      untracked(() => this.load(code));
    });
  }

  protected reload(): void {
    this.load(this.code());
  }

  private async load(code: string): Promise<void> {
    this.$state.set({ kind: 'loading' });
    try {
      const show = this.lookup.take(code) ?? (await this.api.showByCode(code));
      if (show.state !== 'planning') {
        this.$state.set({ kind: 'missing' });
        return;
      }
      this.$platform.set(show.channel?.platform ?? 'youtube');
      this.$handle.set(show.channel?.handle ?? '');
      this.$title.set(show.title);
      this.$slug.set(show.slug || defaultShowSlug());
      this.$agenda.set(show.description ?? '');
      this.$state.set({ kind: 'ready', show });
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
    }
  }

  protected async save(show: PlannedShow): Promise<void> {
    if (this.$sending()) return;
    this.$tried.set(true);
    this.$error.set(undefined);
    const title = this.$title().trim();
    const description = this.$agenda().trim();
    const slugErr = validateShowSlug(this.$slug());
    if (planProblems({ title, description }).length || slugErr) return;
    const normalizedSlug = normalizeShowSlug(this.$slug());
    // A field left out is kept (EditShowBody): send only what changed.
    const platform = this.$platform().trim().toLowerCase();
    const handle = this.$handle().trim();
    const changeChannel =
      show.level.kind === 'video' &&
      !!(show.channel || handle) &&
      (handle !== show.channel?.handle || platform !== show.channel?.platform);
    if (changeChannel && (!platform || !handle)) {
      this.$error.set('Enter the platform and channel handle or ID.');
      return;
    }
    const body: EditShowBody = {
      ...(changeChannel ? { channel: { platform, handle } } : {}),
      spaceID: show.spaceID,
      showID: show.id,
      ...(title !== show.title ? { title } : {}),
      ...(description !== (show.description ?? '') ? { description } : {}),
      ...(normalizedSlug !== (show.slug ?? '') ? { slug: normalizedSlug } : {}),
    };
    this.$sending.set(true);
    try {
      const saved =
        'title' in body ||
        'description' in body ||
        'channel' in body ||
        'slug' in body
          ? await this.api.editShow(body)
          : show;
      this.lookup.hold(saved);
      const targetHandle = this.handle() || saved.askHandle;
      await this.router.navigate(
        targetHandle ? ['/studio/p', targetHandle, saved.code] : ['/studio'],
        {
          replaceUrl: true,
          ...(this.checkoutQuery()
            ? { queryParams: this.checkoutQuery() }
            : {}),
        },
      );
    } catch (err) {
      this.$error.set(
        planningErrorText(
          err,
          'We could not tell whether the changes were saved. Save again.',
        ),
      );
    } finally {
      this.$sending.set(false);
    }
  }
}
