// Public show page, MVP proposal: today's approved MVP only, at /show/{code}.
// Drawn before AP-4: the embedded player (A12, now MVP) is shown in the Future frame.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { AmastageWordmarkComponent } from '../lib-deep';
import {
  frameParams,
  PEOPLE,
  questions,
  SHOW_LINK,
  SHOW_TITLE,
} from '../fixtures';
import { countdown, FRAME_IMPORTS, STARTS_AT, ticking } from './frame-kit';

@Component({
  selector: 'amastage-sd-public-mvp',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, IonTextarea, AmastageWordmarkComponent],
  templateUrl: './public-mvp.component.html',
  styles: `
    .boost {
      margin: 0 16px 12px;
      padding: 12px;
      border-radius: 14px;
      background: var(--amastage-vote-bg);
    }
    .vote {
      min-width: 64px;
    }
    .links {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      padding: 8px 16px 14px;
    }
  `,
})
export class PublicMvpComponent {
  // From the route, not window.location: the channel link reaches this frame by an in-app redirect.
  private readonly query = inject(ActivatedRoute).snapshot.queryParamMap;
  protected readonly params = frameParams(
    `?state=${this.query.get('state') ?? ''}&low=${this.query.get('low') ?? ''}`,
  );
  protected readonly state =
    this.params.state === 'preparing' ? 'scheduled' : this.params.state;
  protected readonly low = this.params.low;
  /** Arrived through the channel link's one-live redirect (R6b). */
  protected readonly fromChannel = this.query.get('from') === 'channel';
  protected readonly title = SHOW_TITLE;
  protected readonly link = SHOW_LINK;
  protected readonly people = PEOPLE.slice(0, 2);
  private readonly now = ticking();
  protected readonly $countdown = computed(() =>
    countdown(STARTS_AT - this.now()),
  );
  protected readonly startText = new Date(STARTS_AT).toLocaleString(undefined, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    hour: '2-digit',
    minute: '2-digit',
  });

  protected readonly $questions = signal(questions());
  protected readonly $onAir = computed(() =>
    this.$questions().find((q) => q.status === 'onair'),
  );
  protected readonly $upNext = computed(() =>
    this.$questions()
      .filter((q) => q.status === 'approved')
      .sort((a, b) => b.boosts * 10 + b.votes - (a.boosts * 10 + a.votes)),
  );
  protected readonly $answered = computed(() =>
    this.$questions().filter((q) => q.status === 'answered'),
  );
  protected readonly $voted = signal<ReadonlySet<string>>(new Set());
  protected readonly $boosting = signal<string | undefined>(undefined);
  protected readonly $credits = signal(3);
  protected readonly $draft = signal('');
  protected readonly $mine = signal<string[]>([]);
  protected readonly $announce = signal('');

  protected vote(id: string): void {
    const voted = new Set(this.$voted());
    const had = voted.has(id);
    if (had) voted.delete(id);
    else voted.add(id);
    this.$voted.set(voted);
    this.$questions.update((qs) =>
      qs.map((q) =>
        q.id === id ? { ...q, votes: q.votes + (had ? -1 : 1) } : q,
      ),
    );
    this.$announce.set(
      had ? 'Vote removed (simulated).' : 'Voted (simulated, local only).',
    );
  }

  protected reserveBoost(id: string): void {
    if (this.$credits() < 1) return;
    this.$credits.update((c) => c - 1);
    this.$questions.update((qs) =>
      qs.map((q) => (q.id === id ? { ...q, boosts: q.boosts + 1 } : q)),
    );
    this.$boosting.set(undefined);
    this.$announce.set(
      '1 credit reserved (simulated). Charged only if the host takes the question live; otherwise released. No real charge.',
    );
  }

  protected send(): void {
    const text = this.$draft().trim();
    if (!text) return;
    this.$mine.update((m) => [...m, text]);
    this.$draft.set('');
    this.$announce.set('Question sent for approval (simulated).');
  }

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
