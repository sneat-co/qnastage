// Public show page, Future proposal: a simulated player with provider tabs,
// polls, the question queue, people with captions and one stable link.
// Switching streams only rewrites ?stream= (same route, same component), so
// the poll vote and the typed question draft survive.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { AskstageWordmarkComponent } from '../lib-deep';
import {
  captionName,
  frameParams,
  INITIAL_CAPTIONS,
  PEOPLE,
  questions,
  SHOW_LINK,
  SHOW_TITLE,
  STREAMS,
  type StreamID,
  type StreamStatus,
} from '../fixtures';
import { countdown, FRAME_IMPORTS, STARTS_AT, ticking } from './frame-kit';
import { QrPlaceholderComponent } from './qr-placeholder.component';

const PREF_KEY = 'askstage-sd-stream';
const CREATOR_DEFAULT: StreamID = 'youtube';

function readPref(): string | null {
  try {
    return globalThis.localStorage?.getItem(PREF_KEY) ?? null;
  } catch {
    return null;
  }
}

function writePref(id: string): void {
  try {
    globalThis.localStorage?.setItem(PREF_KEY, id);
  } catch {
    // Private mode or blocked storage: the URL still carries the choice.
  }
}

interface PollOption {
  readonly id: string;
  readonly text: string;
  readonly votes: number;
}

@Component({
  selector: 'askstage-sd-public-future',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ...FRAME_IMPORTS,
    IonTextarea,
    IonSelect,
    IonSelectOption,
    AskstageWordmarkComponent,
    QrPlaceholderComponent,
  ],
  templateUrl: './public-future.component.html',
  styleUrl: './public-future.component.scss',
})
export class PublicFutureComponent {
  private readonly router = inject(Router);
  private readonly query = toSignal(inject(ActivatedRoute).queryParamMap);
  protected readonly params = frameParams();
  protected readonly state =
    this.params.state === 'preparing' ? 'scheduled' : this.params.state;
  protected readonly title = SHOW_TITLE;
  protected readonly link = SHOW_LINK;
  private readonly now = ticking();
  protected readonly $countdown = computed(() =>
    countdown(STARTS_AT - this.now()),
  );

  /** The creator's destinations: 1, 2 (tabs) or 3+ (dropdown, ?streams=three). */
  protected readonly streams = STREAMS.slice(
    0,
    this.params.streams === 'youtube'
      ? 1
      : this.params.streams === 'three'
        ? 3
        : 2,
  );
  protected readonly $status = signal<Record<string, StreamStatus>>({
    youtube: 'live',
    twitch: 'live',
    kick: 'live',
  });

  /** Precedence: ?stream= > remembered viewer preference > creator default. */
  protected readonly $choice = computed(() => {
    const known = (id: string | null | undefined) =>
      !!id && this.streams.some((s) => s.id === id);
    const fromURL = this.query()?.get('stream');
    if (known(fromURL))
      return { id: fromURL as StreamID, source: 'address (?stream=)' };
    const pref = readPref();
    if (known(pref))
      return { id: pref as StreamID, source: 'your remembered choice' };
    return { id: CREATOR_DEFAULT, source: 'creator default' };
  });
  protected readonly $stream = computed(
    () =>
      this.streams.find((s) => s.id === this.$choice().id) ?? this.streams[0],
  );
  protected readonly $streamStatus = computed(
    () => this.$status()[this.$stream().id],
  );
  protected readonly $liveAlternative = computed(() =>
    this.streams.find(
      (s) => s.id !== this.$stream().id && this.$status()[s.id] === 'live',
    ),
  );
  protected readonly $address = computed(() => {
    const id = this.query()?.get('stream');
    return id ? `?stream=${id}` : '(no ?stream=)';
  });

  protected readonly people = PEOPLE;
  protected readonly captionName = captionName;
  protected readonly captions = INITIAL_CAPTIONS;

  protected readonly $poll = signal<readonly PollOption[]>([
    { id: 'cast', text: 'Cast iron', votes: 42 },
    { id: 'nonstick', text: 'Non-stick', votes: 35 },
    { id: 'carbon', text: 'Carbon steel', votes: 12 },
  ]);
  protected readonly $myVote = signal<string | undefined>(undefined);
  protected readonly $revealed = signal(false);
  protected readonly $pollTotal = computed(() =>
    this.$poll().reduce((t, o) => t + o.votes, 0),
  );

  protected readonly $questions = signal(questions());
  protected readonly $queue = computed(() =>
    this.$questions()
      .filter((q) => q.status === 'approved' || q.status === 'onair')
      .sort((a, b) => b.boosts * 10 + b.votes - (a.boosts * 10 + a.votes)),
  );
  protected readonly $answered = computed(() =>
    this.$questions().filter((q) => q.status === 'answered'),
  );
  protected readonly $draft = signal('');
  protected readonly $announce = signal('');

  protected pick(id: string): void {
    writePref(id);
    void this.router.navigate([], {
      queryParams: { stream: id },
      replaceUrl: true,
      queryParamsHandling: 'merge',
    });
    this.$announce.set(
      `Watching on ${this.streams.find((s) => s.id === id)?.title}. Your vote and draft are kept.`,
    );
  }

  /** ARIA tabs: arrow keys move between providers (roving tabindex). */
  protected tabKey(event: KeyboardEvent): void {
    const step =
      event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const at = this.streams.findIndex((s) => s.id === this.$stream().id);
    const next =
      this.streams[(at + step + this.streams.length) % this.streams.length];
    this.pick(next.id);
    const tablist = (event.currentTarget as HTMLElement).parentElement;
    setTimeout(() =>
      tablist
        ?.querySelector<HTMLElement>(`[data-test="stream-${next.id}"]`)
        ?.focus(),
    );
  }

  protected setStatus(id: string, status: StreamStatus): void {
    this.$status.update((s) => ({ ...s, [id]: status }));
  }

  protected vote(id: string): void {
    if (this.$myVote()) return;
    this.$myVote.set(id);
    this.$poll.update((opts) =>
      opts.map((o) => (o.id === id ? { ...o, votes: o.votes + 1 } : o)),
    );
    this.$announce.set('Vote counted (simulated). Results below.');
    // Next frame, so the bars animate from zero.
    setTimeout(() => this.$revealed.set(true), 30);
  }

  protected percent(votes: number): number {
    return Math.round((votes / Math.max(1, this.$pollTotal())) * 100);
  }

  protected upvote(id: string): void {
    this.$questions.update((qs) =>
      qs.map((q) => (q.id === id ? { ...q, votes: q.votes + 1 } : q)),
    );
    this.$announce.set('Upvoted (simulated).');
  }

  protected send(): void {
    if (!this.$draft().trim()) return;
    this.$draft.set('');
    this.$announce.set('Question sent for approval (simulated).');
  }

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
