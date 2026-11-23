// amastage.tv/youtube/@{handle}/profile: a YouTube channel's page on AMAStage.
// Entry: the /youtube/@{handle} dispatcher (replaceUrl) when no single show is
// live, or a deep link. Exits: "Open on YouTube" (the channel, new tab);
// unknown handle → "Enter a show code" (app home). The MVP lists no shows:
// the header and "No public shows yet" (A10; the show list comes later).
// Flow map: public-routing.ts.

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
import { Meta, Title } from '@angular/platform-browser';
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
import { AMASTAGE_APP_HOME } from '../app-home';
import { AmastageSiteFooterComponent } from '../brand/amastage-site-footer.component';
import { AmastageWordmarkComponent } from '../brand/amastage-wordmark.component';
import { applyPageMeta, resetPageMeta } from '../brand/page-meta';
import { SHOW_META_SUFFIX } from '../brand/show-meta';
import {
  AMASTAGE_PUBLIC_PAGE_API,
  type ChannelAnswer,
  isNotFound,
} from './public-page-api';
import { ChannelLookup } from './public-routing';

type ProfileState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'missing' }
  | { readonly kind: 'failed' }
  | { readonly kind: 'found'; readonly channel: ChannelAnswer };

/** Two letters for the avatar: "The Creator" → "TC". */
export function channelInitials(title: string): string {
  const words = title.trim().split(/\s+/).filter(Boolean);
  const letters = words.length > 1 ? [words[0], words[1]] : [words[0] ?? '?'];
  return letters
    .map((w) => Array.from(w)[0] ?? '')
    .join('')
    .toUpperCase();
}

@Component({
  selector: 'amastage-channel-profile-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    AmastageSiteFooterComponent,
    AmastageWordmarkComponent,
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
      <ion-toolbar><amastage-wordmark slot="start" /></ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        @let st = $state();
        @switch (st.kind) {
          @case ('loading') {
            <section class="hero" data-test="loading">
              <ion-skeleton-text animated style="width: 40%" />
              <ion-skeleton-text animated style="width: 70%; height: 28px" />
            </section>
          }
          @case ('missing') {
            <ion-card data-test="missing" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>No channel answers to this link</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap"
                    >No AMAStage creator uses
                    <strong>youtube/{{ handle() }}</strong
                    >. Check the link, or enter a show code.</ion-label
                  >
                </ion-item>
                <ion-item>
                  <ion-button [routerLink]="appHome" fill="outline"
                    >Enter a show code</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('failed') {
            <ion-card data-test="failed" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>We could not open this channel</h2></ion-label>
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
            @let c = st.channel;
            <section
              class="hero profile"
              data-test="channel"
              animate.enter="enter"
            >
              <span class="avatar" aria-hidden="true">{{
                initials(c.title)
              }}</span>
              <div>
                <p class="eyebrow">YouTube channel on AMAStage</p>
                <h1 data-test="channel-title">{{ c.title }}</h1>
                <a
                  class="mono"
                  data-test="channel-link"
                  [href]="youtubeUrl(c.handle)"
                  target="_blank"
                  rel="noopener"
                  >{{ c.handle }} on YouTube ↗</a
                >
              </div>
            </section>
            <ion-card data-test="shows">
              <ion-item-divider color="light">
                <ion-label><h2>Shows</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap hint" data-test="no-shows"
                    >No public shows yet</ion-label
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
        }
        <amastage-site-footer />
      </div>
    </ion-content>
  `,
  styleUrl: './public-page.scss',
  styles: `
    .profile {
      display: flex;
      gap: 16px;
      align-items: center;
    }
    .profile > div {
      min-width: 0;
    }
    .profile h1 {
      margin: 4px 0 8px;
    }
    .avatar {
      display: grid;
      flex: none;
      place-content: center;
      width: 72px;
      height: 72px;
      border-radius: 50%;
      background: var(--amastage-accent);
      color: #fff;
      font-size: 22px;
      font-weight: 700;
    }
  `,
})
export class ChannelProfilePageComponent implements OnDestroy {
  /** From the URL: "@TheCreator" (any casing). */
  readonly handle = input.required<string>();

  private readonly api = inject(AMASTAGE_PUBLIC_PAGE_API);
  private readonly lookup = inject(ChannelLookup);
  private readonly headServices = {
    title: inject(Title),
    meta: inject(Meta),
    document: inject(DOCUMENT),
  };
  protected readonly appHome = inject(AMASTAGE_APP_HOME);
  protected readonly $state = signal<ProfileState>({ kind: 'loading' });
  protected readonly initials = channelInitials;
  private readonly $title = computed(() => {
    const st = this.$state();
    return st.kind === 'found'
      ? st.channel.title
      : st.kind === 'missing'
        ? 'Channel not found'
        : this.handle();
  });

  constructor() {
    effect(() => {
      const handle = this.handle();
      untracked(() => void this.load(handle, this.lookup.take(handle)));
    });
    effect(() => {
      const title = this.$title() + SHOW_META_SUFFIX;
      untracked(() =>
        applyPageMeta(this.headServices, {
          title,
          description: `${title.replace(SHOW_META_SUFFIX, '')}: live Ask Me Anything (AMA) video shows on AMAStage.tv.`,
          url: `https://amastage.tv/youtube/${this.handle()}/profile`,
          // MVP: the profile lists no shows yet, so it is not for search
          // engines. Revisit (indexable, canonical in the platform's casing)
          // when it lists public shows.
          noindex: true,
          canonical: false,
        }),
      );
    });
  }

  ngOnDestroy(): void {
    resetPageMeta(this.headServices);
  }

  protected youtubeUrl(handle: string): string {
    return `https://www.youtube.com/${encodeURIComponent(handle).replace(/^%40/, '@')}`;
  }

  protected reload(): void {
    void this.load(this.handle());
  }

  private async load(handle: string, held?: ChannelAnswer): Promise<void> {
    if (held) {
      this.$state.set({ kind: 'found', channel: held });
      return;
    }
    this.$state.set({ kind: 'loading' });
    try {
      const channel = await this.api.channel('youtube', handle);
      if (handle === this.handle()) this.$state.set({ kind: 'found', channel });
    } catch (err) {
      if (handle === this.handle())
        this.$state.set({ kind: isNotFound(err) ? 'missing' : 'failed' });
    }
  }
}
