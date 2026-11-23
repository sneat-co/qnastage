// Studio Future: the control room. A simulated program monitor (16:9 and
// 9:16), backstage vs on-stage lanes, destinations, polls, questions, layout
// presets, background and two-line captions. Nothing is sent anywhere.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  signal,
} from '@angular/core';
import { IonTitle } from '@ionic/angular/ion-title';
import {
  type Caption,
  CAPTION_RENDER_NOTE,
  captionName,
  frameParams,
  type FixturePerson,
  INITIAL_CAPTIONS,
  LOCAL_PRESETS,
  PEOPLE,
  presetGradient,
  questions,
  SHOW_TITLE,
} from '../fixtures';
import { CaptionEditorComponent } from './caption-editor.component';
import { clock, FRAME_IMPORTS, LIVE_SINCE, ticking } from './frame-kit';

type PollPhase = 'draft' | 'open' | 'closed';

@Component({
  selector: 'amastage-sd-studio-future',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, IonTitle, CaptionEditorComponent],
  templateUrl: './studio-future.component.html',
  styleUrl: './studio-future.component.scss',
})
export class StudioFutureComponent {
  protected readonly title = SHOW_TITLE;
  protected readonly state = frameParams().state;
  protected readonly renderNote = CAPTION_RENDER_NOTE;
  private readonly now = ticking();
  protected readonly $clock = computed(() => clock(this.now() - LIVE_SINCE));

  protected readonly $orientation = signal<'landscape' | 'portrait'>(
    'landscape',
  );
  protected readonly presets = LOCAL_PRESETS;
  protected readonly $background = signal('sunrise-soft');
  protected readonly $backdrop = computed(() =>
    presetGradient(this.$background()),
  );
  protected readonly layouts = [
    'Side by side',
    'Speaker focus',
    'Question focus',
  ] as const;
  protected readonly $layout = signal<string>('Side by side');

  protected readonly people = PEOPLE;
  protected readonly $stage = signal<readonly string[]>(
    this.state === 'live' ? ['u_alex', 'u_mira'] : ['u_alex'],
  );
  protected readonly $onStage = computed(() =>
    this.$stage().map(
      (id) => PEOPLE.find((p) => p.userID === id) as FixturePerson,
    ),
  );
  protected readonly $backstage = computed(() =>
    PEOPLE.filter((p) => !this.$stage().includes(p.userID)),
  );
  protected readonly $captions = signal<Record<string, Caption>>({
    ...INITIAL_CAPTIONS,
  });
  protected readonly $preview = signal<
    { id: string; caption: Caption } | undefined
  >(undefined);
  protected readonly $editing = signal<string | undefined>(undefined);

  protected readonly $poll = signal<PollPhase>('draft');
  protected readonly pollOptions = [
    { text: 'Cast iron', pct: 47 },
    { text: 'Non-stick', pct: 39 },
    { text: 'Carbon steel', pct: 14 },
  ];
  protected readonly $questions = signal(
    questions().filter((q) => q.status === 'approved' || q.status === 'onair'),
  );
  protected readonly $card = signal(false);
  protected readonly $announce = signal('');

  protected readonly destinations = [
    {
      name: 'YouTube · Alex Live',
      orientation: 'Landscape 16:9',
      status: 'LIVE',
      color: 'danger',
    },
    {
      name: 'Twitch · alexlive',
      orientation: 'Landscape 16:9',
      status: 'LIVE',
      color: 'danger',
    },
    {
      name: 'YouTube Shorts · Alex Live',
      orientation: 'Portrait 9:16',
      status: 'WARNING',
      color: 'warning',
      note: 'Ingest unstable: 2 reconnects in 5 min (example)',
    },
  ];

  protected name(p: FixturePerson): string {
    const preview = this.$preview();
    return captionName(
      p,
      preview?.id === p.userID ? preview.caption : this.$captions()[p.userID],
    );
  }

  protected note(p: FixturePerson): string {
    const preview = this.$preview();
    const c =
      preview?.id === p.userID ? preview.caption : this.$captions()[p.userID];
    return c?.note.trim() ?? '';
  }

  protected toStage(p: FixturePerson): void {
    this.$stage.update((s) => [...s, p.userID]);
    this.$announce.set(
      `${p.fullName || p.userID} moved to stage: in the picture and on air (simulated).`,
    );
  }

  protected toBackstage(p: FixturePerson): void {
    this.$stage.update((s) => s.filter((id) => id !== p.userID));
    this.$announce.set(
      `${p.fullName || p.userID} back to backstage: out of the picture and the broadcast audio (simulated).`,
    );
  }

  protected pickBackground(id: string, title: string): void {
    this.$background.set(id);
    this.$announce.set(`Background: ${title} (simulated).`);
  }

  protected saveCaption(p: FixturePerson, c: Caption): void {
    this.$captions.update((all) => ({ ...all, [p.userID]: c }));
    this.$preview.set(undefined);
    this.$editing.set(undefined);
    this.$announce.set('Caption saved (simulated).');
  }

  protected nextQuestion(): void {
    this.$card.set(true);
    this.$announce.set(
      '"Next question" card shown on the program (simulated).',
    );
    setTimeout(() => this.$card.set(false), 4000);
  }

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
