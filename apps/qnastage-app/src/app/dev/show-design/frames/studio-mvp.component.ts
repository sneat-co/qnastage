// Studio MVP: /studio/show/{code} = today's host dashboard functions at the
// new address (R2: route move only), plus the approved one-line caption with
// its agreement states (R4c/R4d). The go-live panel is the REAL
// VideoStartPanelComponent on a fixture VideoStartSource.
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  signal,
  viewChild,
} from '@angular/core';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonTitle } from '@ionic/angular/ion-title';
import { VideoStartPanelComponent } from '../lib-deep';
import {
  type Caption,
  frameParams,
  type FrameState,
  type FixturePerson,
  MVP_CAPTION_NOTE,
  oneLineCaption,
  PEOPLE,
  questions,
  type FixtureQuestion,
  SHOW_CODE,
  SHOW_LINK,
  SHOW_TITLE,
} from '../fixtures';
import { CaptionEditorComponent } from './caption-editor.component';
import {
  clock,
  FRAME_IMPORTS,
  LIVE_SINCE,
  STARTS_AT,
  ticking,
} from './frame-kit';

export type Agreement = 'agreed' | 'pending' | 'rejected';

/** R4d: the moderator's line overwrites the user's, unless the user rejects it. */
export interface CaptionAgreement {
  readonly user: Caption;
  readonly moderator?: Caption;
  readonly status: Agreement;
}

const INITIAL: Record<string, CaptionAgreement> = {
  u_alex: {
    user: { name: '', note: 'Founder of AskStage.TV' },
    status: 'agreed',
  },
  u_mira: {
    user: { name: '', note: '' },
    moderator: { name: 'Mira K', note: 'Co-host, indie dev' },
    status: 'pending',
  },
  u_jon: {
    user: { name: '', note: 'Marathon coach' },
    moderator: { name: 'Jon P', note: '' },
    status: 'rejected',
  },
  u_8f3k2q: { user: { name: '', note: '' }, status: 'agreed' },
};

type View = 'show' | 'list';
type Queue = 'waiting' | 'approved' | 'onair';

@Component({
  selector: 'qnastage-sd-studio-mvp',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ...FRAME_IMPORTS,
    IonTitle,
    IonSegment,
    IonSegmentButton,
    VideoStartPanelComponent,
    CaptionEditorComponent,
  ],
  templateUrl: './studio-mvp.component.html',
  styles: `
    .strip {
      display: flex;
      flex-wrap: wrap;
      gap: 8px 14px;
      align-items: center;
      padding: 10px 16px 14px;
    }
    .kicker {
      font: 600 11px/1.4 var(--qnastage-mono);
      letter-spacing: 0.12em;
      text-transform: uppercase;
      color: var(--qnastage-muted);
    }
    .mini {
      width: 168px;
      flex: none;
    }
    .people-row {
      display: flex;
      gap: 12px;
      align-items: flex-start;
      flex-wrap: wrap;
      padding: 10px 16px;
      border-bottom: 1px solid var(--qnastage-line);
    }
    .people-row .info {
      flex: 1;
      min-width: 180px;
    }
    .lines {
      margin: 4px 0;
      font-size: 13px;
    }
    .clockv {
      font: 700 28px/1.2 var(--qnastage-mono);
    }
    .tabs {
      padding: 8px 12px 0;
    }
  `,
})
export class StudioMvpComponent {
  protected readonly code = SHOW_CODE;
  protected readonly title = SHOW_TITLE;
  protected readonly link = SHOW_LINK;
  protected readonly captionNote = MVP_CAPTION_NOTE;
  protected readonly $state = signal<FrameState>(frameParams().state);
  protected readonly $view = signal<View>('show');
  protected readonly $submissions = signal<'open' | 'paused' | 'closed'>(
    'open',
  );
  protected readonly $queue = signal<Queue>('waiting');
  protected readonly $questions = signal<FixtureQuestion[]>(questions());
  protected readonly $waiting = computed(() =>
    this.$questions().filter((q) => q.status === 'waiting'),
  );
  protected readonly $approved = computed(() =>
    this.$questions()
      .filter((q) => q.status === 'approved')
      .sort((a, b) => b.votes - a.votes),
  );
  protected readonly $onAir = computed(() =>
    this.$questions().filter((q) => q.status === 'onair'),
  );
  protected readonly $answered = computed(() =>
    this.$questions().filter((q) => q.status === 'answered'),
  );
  private readonly now = ticking();
  protected readonly $clock = computed(() => clock(this.now() - LIVE_SINCE));
  protected readonly startText = new Date(STARTS_AT).toLocaleString(undefined, {
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });

  protected readonly people = PEOPLE;
  protected readonly $onStage = signal<ReadonlySet<string>>(
    new Set(['u_alex', 'u_mira']),
  );
  protected readonly $captions =
    signal<Record<string, CaptionAgreement>>(INITIAL);
  protected readonly $editing = signal<string | undefined>(undefined);
  protected readonly $announce = signal('');

  protected readonly videoContext = { code: SHOW_CODE, current: () => true };
  private readonly panel = viewChild(VideoStartPanelComponent);

  protected readonly shows = [
    { code: SHOW_CODE, title: SHOW_TITLE, state: 'Live' },
    {
      code: 'b8nv2t',
      title: 'Running your first marathon',
      state: 'Scheduled',
    },
    {
      code: 'q2mw7z',
      title: 'Draft: spring menu',
      state: 'Planning (private)',
    },
  ];

  constructor() {
    // Open the go-live form on the fixture channel so the picker is visible.
    afterNextRender(() => {
      if (this.$state() === 'preparing') void this.panel()?.prepare();
    });
  }

  protected line(p: FixturePerson): string {
    const c = this.$captions()[p.userID];
    const shown =
      c?.status === 'pending' || (c?.status === 'agreed' && c.moderator)
        ? c.moderator
        : c?.user;
    return oneLineCaption(p, shown);
  }

  protected userLine(p: FixturePerson): string {
    return oneLineCaption(p, this.$captions()[p.userID]?.user);
  }

  protected modLine(p: FixturePerson): string | undefined {
    const m = this.$captions()[p.userID]?.moderator;
    return m ? oneLineCaption(p, m) : undefined;
  }

  protected status(p: FixturePerson): Agreement {
    return this.$captions()[p.userID]?.status ?? 'agreed';
  }

  protected moderatorEdit(p: FixturePerson, caption: Caption): void {
    this.$captions.update((all) => ({
      ...all,
      [p.userID]: {
        user: all[p.userID]?.user ?? { name: '', note: '' },
        moderator: caption,
        status: 'pending',
      },
    }));
    this.$editing.set(undefined);
    this.$announce.set(
      `Moderator line sent to ${p.fullName || p.userID}; waiting for them to accept (simulated).`,
    );
  }

  protected acceptUser(p: FixturePerson): void {
    this.$captions.update((all) => ({
      ...all,
      [p.userID]: { user: all[p.userID].user, status: 'agreed' },
    }));
    this.$announce.set(
      `Agreed on the user's line for ${p.fullName || p.userID} (simulated).`,
    );
  }

  protected toggleStage(p: FixturePerson): void {
    const s = new Set(this.$onStage());
    if (s.has(p.userID)) s.delete(p.userID);
    else s.add(p.userID);
    this.$onStage.set(s);
    this.$announce.set(
      `${p.fullName || p.userID} ${s.has(p.userID) ? 'is on air' : 'is off air, still in the room'} (simulated).`,
    );
  }

  protected move(q: FixtureQuestion, status: FixtureQuestion['status']): void {
    this.$questions.update((qs) =>
      qs.map((x) => {
        if (x.id === q.id) return { ...x, status };
        if (status === 'onair' && x.status === 'onair')
          return { ...x, status: 'answered' };
        return x;
      }),
    );
    this.$announce.set(
      status === 'onair'
        ? 'Question taken on air (simulated).'
        : status === 'approved'
          ? 'Question approved (simulated).'
          : 'Updated (simulated).',
    );
  }

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
