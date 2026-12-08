// askstage.tv/show/{code}/q/{questionId}[/{slug}]: one aired question of a
// public show, with the part of the recording that answers it (A11).
// Entry: search results, shares, the edge's server-rendered links. Exits:
// "Back to the show" → /show/{code}; not public → "Open the show". The slug
// is never checked and never redirected: the canonical link names the
// server's path. Flow map: public-routing.ts.

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  OnDestroy,
  signal,
  untracked,
} from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { DomSanitizer, Meta, Title } from '@angular/platform-browser';
import type { SafeResourceUrl } from '@angular/platform-browser';
import { RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { QnastageSiteFooterComponent } from '../brand/qnastage-site-footer.component';
import { QnastageWordmarkComponent } from '../brand/qnastage-wordmark.component';
import { applyPageMeta, resetPageMeta } from '../brand/page-meta';
import { questionMeta } from '../brand/show-meta';
import {
  QNASTAGE_PUBLIC_PAGE_API,
  isNotFound,
  type PublicQuestionAnswer,
  type QuestionClip,
} from './public-page-api';

type QuestionState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'missing' }
  | { readonly kind: 'failed' }
  | { readonly kind: 'found'; readonly answer: PublicQuestionAnswer };

const YOUTUBE_VIDEO_ID = /^[A-Za-z0-9_-]{11}$/;

/**
 * The privacy-enhanced YouTube embed of a clip, or undefined when the clip
 * is not a YouTube video this page can embed. `end` is left out when absent.
 */
export function clipEmbedUrl(
  clip: QuestionClip | undefined,
): string | undefined {
  if (!clip || clip.platform !== 'youtube') return undefined;
  if (!YOUTUBE_VIDEO_ID.test(clip.videoID)) return undefined;
  const start = Math.max(0, Math.floor(clip.start));
  const params = [`start=${start}`];
  if (clip.end !== undefined && clip.end > start)
    params.push(`end=${Math.ceil(clip.end)}`);
  return `https://www.youtube-nocookie.com/embed/${clip.videoID}?${params.join('&')}`;
}

@Component({
  selector: 'qnastage-question-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './public-page.scss',
  imports: [
    RouterLink,
    QnastageSiteFooterComponent,
    QnastageWordmarkComponent,
    IonButton,
    IonCard,
    IonContent,
    IonHeader,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonSkeletonText,
    IonToolbar,
  ],
  template: `
    <ion-header class="brand-header ion-no-border">
      <ion-toolbar><qnastage-wordmark slot="start" /></ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        @let st = $state();
        @switch (st.kind) {
          @case ('loading') {
            <section class="hero" data-test="loading">
              <ion-skeleton-text animated style="width: 40%" />
              <ion-skeleton-text animated style="width: 80%; height: 28px" />
            </section>
          }
          @case ('missing') {
            <ion-card data-test="missing" class="enter">
              <ion-item-divider color="light">
                <ion-label><h2>This question is not public</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap"
                    >It may not have been answered on air yet, or the show is
                    not public.</ion-label
                  >
                </ion-item>
                <ion-item>
                  <ion-button
                    fill="outline"
                    data-test="open-show"
                    [routerLink]="['/ask', handle(), slug()]"
                    >Open the show</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('failed') {
            <ion-card data-test="failed" class="enter">
              <ion-item-divider color="light">
                <ion-label><h2>We could not open this question</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap problem"
                    >The connection is down. Try again in a moment.</ion-label
                  >
                  <ion-button slot="end" fill="outline" (click)="reload()"
                    >Retry</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('found') {
            @let a = st.answer;
            <section class="hero enter" data-test="question">
              <p class="eyebrow">
                <a
                  [routerLink]="['/ask', handle(), slug()]"
                  data-test="show-title"
                  >{{ a.show.title || 'AskStage.TV show' }}</a
                >
                @if (a.question.number) {
                  · Question {{ a.question.number }}
                }
              </p>
              <h1 data-test="question-text">{{ a.question.text }}</h1>
            </section>
            @if ($embed(); as src) {
              <div class="player enter" data-test="clip">
                <iframe
                  [src]="src"
                  title="The answer, from the show's recording"
                  loading="lazy"
                  allow="encrypted-media; picture-in-picture; fullscreen"
                  referrerpolicy="strict-origin-when-cross-origin"
                  allowfullscreen
                ></iframe>
              </div>
            } @else {
              <p class="no-clip hint" data-test="no-clip">No recording yet.</p>
            }
            <p class="back">
              <ion-button
                fill="outline"
                data-test="back"
                [routerLink]="['/ask', handle(), slug()]"
                >Back to the show</ion-button
              >
            </p>
          }
        }
        <qnastage-site-footer />
      </div>
    </ion-content>
  `,
  styles: `
    .player {
      position: relative;
      margin: 10px;
      aspect-ratio: 16 / 9;
      border-radius: var(--qnastage-radius);
      overflow: hidden;
      background: var(--qnastage-ink, #2d1b45);
    }
    .player iframe {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      border: 0;
    }
    .no-clip,
    .back {
      margin: 12px 16px;
    }
  `,
})
export class QuestionPageComponent implements OnDestroy {
  /** Lowercased by the matcher (/ask/{handle}/{slug}/q/{questionId}). */
  readonly handle = input.required<string>();
  readonly slug = input.required<string>();
  /** Exactly as in the URL: case-sensitive. */
  readonly questionId = input.required<string>();

  private readonly api = inject(QNASTAGE_PUBLIC_PAGE_API);
  private readonly sanitizer = inject(DomSanitizer);
  private readonly headServices = {
    title: inject(Title),
    meta: inject(Meta),
    document: inject(DOCUMENT),
  };
  protected readonly $state = signal<QuestionState>({ kind: 'loading' });
  protected readonly $embed = computed<SafeResourceUrl | undefined>(() => {
    const st = this.$state();
    const url =
      st.kind === 'found' ? clipEmbedUrl(st.answer.question.clip) : undefined;
    // Safe: built from a fixed origin and a video ID checked against YouTube's alphabet.
    return url ? this.sanitizer.bypassSecurityTrustResourceUrl(url) : undefined;
  });

  constructor() {
    effect(() => {
      const handle = this.handle();
      const slug = this.slug();
      const id = this.questionId();
      untracked(() => void this.load(handle, slug, id));
    });
    effect(() => {
      const st = this.$state();
      // While loading, keep the head the edge rendered (title, canonical,
      // indexable): writing "not found" now would show crawlers that run
      // JavaScript a noindex page until the read answers.
      if (st.kind === 'loading') return;
      const m = questionMeta({
        handle: this.handle(),
        slug: this.slug(),
        questionID: this.questionId(),
        found:
          st.kind === 'found'
            ? {
                showTitle: st.answer.show.title,
                text: st.answer.question.text,
                number: st.answer.question.number,
                path: st.answer.question.path,
                hasClip: !!clipEmbedUrl(st.answer.question.clip),
              }
            : undefined,
      });
      untracked(() => applyPageMeta(this.headServices, m));
    });
  }

  ngOnDestroy(): void {
    resetPageMeta(this.headServices);
  }

  protected reload(): void {
    void this.load(this.handle(), this.slug(), this.questionId());
  }

  private async load(handle: string, slug: string, id: string): Promise<void> {
    this.$state.set({ kind: 'loading' });
    const current = () =>
      handle === this.handle() &&
      slug === this.slug() &&
      id === this.questionId();
    try {
      const read = this.api.askQuestion
        ? this.api.askQuestion(handle, slug, id)
        : this.api.question(slug, id);
      const answer = await read;
      if (current()) this.$state.set({ kind: 'found', answer });
    } catch (err) {
      if (current())
        this.$state.set({ kind: isNotFound(err) ? 'missing' : 'failed' });
    }
  }
}
