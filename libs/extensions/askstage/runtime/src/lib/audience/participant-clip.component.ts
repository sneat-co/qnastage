import {
  Component,
  DestroyRef,
  ElementRef,
  HostListener,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import {
  ASKSTAGE_PARTICIPANT_CLIPS,
  ParticipantClipApi,
} from './participant-clip-api';
import {
  canRecordQuestion,
  ParticipantRecording,
  type RecordedQuestion,
} from './participant-recording';
import { questionProblems } from './question-form';

export interface ClipVisit {
  code: string;
  current(): boolean;
}
type Stage =
  'ready' | 'starting' | 'recording' | 'stopping' | 'preview' | 'review';
@Component({
  selector: 'askstage-participant-clip',
  imports: [IonButton],
  templateUrl: './participant-clip.component.html',
  styles:
    'section {padding: 12px 16px} video,textarea,input:not([type=checkbox]) {display:block; width:100%; box-sizing:border-box} video{max-height:35vh}video[hidden]{display:none} label{display:block;margin:.5rem 0} input,textarea{font:inherit}',
})
export class ParticipantClipComponent {
  readonly visit = input.required<ClipVisit>();
  readonly initialName = input('');
  readonly exit = output<void>();
  readonly submitted = output<void>();
  protected readonly config = inject(ASKSTAGE_PARTICIPANT_CLIPS);
  private readonly api = inject(ParticipantClipApi);
  protected readonly supported = canRecordQuestion();
  protected readonly consent = signal(false);
  protected readonly stage = signal<Stage>('ready');
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly preview = signal('');
  protected readonly text = signal('');
  protected readonly name = signal('');
  protected readonly suggestion = signal('');
  protected readonly locked = signal(false);
  protected readonly admitted = signal(false);
  protected readonly problems = questionProblems;
  private readonly liveVideo =
    viewChild.required<ElementRef<HTMLVideoElement>>('camera');
  private readonly abort = new AbortController();
  private capture?: ParticipantRecording;
  private take?: RecordedQuestion;
  private chooseID = '';
  private uploadID = '';
  private checkID = '';
  private sendID = '';
  private uploaded = false;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.abort.abort();
      this.clearMedia();
    });
  }
  private current() {
    return !this.abort.signal.aborted && this.visit().current();
  }
  private clearMedia() {
    this.capture?.close();
    this.capture = undefined;
    if (this.preview()) URL.revokeObjectURL(this.preview());
    this.preview.set('');
    this.take = undefined;
  }
  @HostListener('document:visibilitychange')
  protected hidden() {
    if (
      document.hidden &&
      ['starting', 'recording', 'stopping'].includes(this.stage())
    ) {
      this.clearMedia();
      this.stage.set('ready');
      this.error.set('Recording stopped when you left the page.');
    }
  }
  protected async record() {
    if (
      !this.current() ||
      this.stage() !== 'ready' ||
      !this.consent() ||
      !this.supported
    )
      return;
    this.error.set('');
    this.stage.set('starting');
    const capture = new ParticipantRecording();
    this.capture = capture;
    const current = () => this.capture === capture && this.current();
    const failed = () => {
      if (current()) {
        this.clearMedia();
        this.stage.set('ready');
        this.error.set(
          'Recording failed. Check camera and microphone access or type your question.',
        );
      }
    };
    try {
      await capture.start(
        this.liveVideo().nativeElement,
        (take) => {
          if (!current()) return;
          this.take = take;
          this.preview.set(URL.createObjectURL(take.clip));
          this.chooseID = crypto.randomUUID();
          this.stage.set('preview');
        },
        failed,
        () => {
          if (current()) this.stage.set('recording');
        },
        current,
      );
    } catch {
      failed();
    }
  }
  protected stop() {
    if (this.stage() === 'recording') {
      this.stage.set('stopping');
      this.capture?.stop();
    }
  }
  protected async use() {
    if (
      !this.current() ||
      this.busy() ||
      this.stage() !== 'preview' ||
      !this.take
    )
      return;
    const take = this.take,
      code = this.visit().code;
    this.busy.set(true);
    this.error.set('');
    try {
      if (!this.uploaded) {
        // A lost response may already have created a draft. Reissue only the same choice.
        this.admitted.set(true);
        const links = await this.api.choose(code, this.chooseID);
        if (!this.current()) return;
        if (
          !/^up_[a-zA-Z0-9]{20}$/.test(links.uploadID) ||
          (this.uploadID && this.uploadID !== links.uploadID)
        )
          throw Error();
        this.uploadID = links.uploadID;
        await this.api.upload(links.clip, take.clip, this.abort.signal);
        if (!this.current()) return;
        await this.api.upload(links.still, take.still, this.abort.signal);
        if (!this.current()) return;
        this.uploaded = true;
      }
      const check = await this.api.check(code, this.uploadID);
      if (!this.current()) return;
      if (
        check.state !== 'checked' ||
        check.uploadID !== this.uploadID ||
        !/^at_[a-zA-Z0-9]{20}$/.test(check.checkID) ||
        !Number.isInteger(check.seconds) ||
        check.seconds < 1 ||
        check.seconds > 31 ||
        (check.aiText != null &&
          (typeof check.aiText !== 'string' || !this.config.aiSuggestions))
      )
        throw Error();
      this.checkID = check.checkID;
      this.suggestion.set(check.aiText ?? '');
      this.text.set(check.aiText ?? '');
      this.name.set(this.initialName());
      this.stage.set('review');
    } catch {
      if (this.current())
        this.error.set(
          'Your clip could not be verified. Retry or return to a typed question.',
        );
    } finally {
      if (this.current()) this.busy.set(false);
    }
  }
  protected async discard() {
    if (this.busy() || this.locked() || !this.current()) return;
    this.error.set('');
    this.busy.set(true);
    try {
      if (this.admitted()) {
        // Resolve an ambiguous choose for this exact take before discarding it.
        if (!this.uploadID) {
          const original = await this.api.choose(
            this.visit().code,
            this.chooseID,
          );
          if (!this.current()) return;
          if (!/^up_[a-zA-Z0-9]{20}$/.test(original.uploadID)) throw Error();
          this.uploadID = original.uploadID;
        }
        const result = await this.api.discard(this.visit().code, this.uploadID);
        if (!this.current()) return;
        if (result.done !== true) throw Error();
      }
      this.clearMedia();
      this.stage.set('ready');
      this.uploadID = '';
      this.checkID = '';
      this.uploaded = false;
      this.admitted.set(false);
    } catch {
      if (this.current())
        this.error.set(
          'Discard was not confirmed. Retry to remove this draft.',
        );
    } finally {
      if (this.current()) this.busy.set(false);
    }
  }
  protected async send() {
    if (
      !this.current() ||
      this.busy() ||
      this.stage() !== 'review' ||
      this.problems(this.text(), this.name()).length
    )
      return;
    this.sendID ||= crypto.randomUUID();
    this.locked.set(true);
    this.busy.set(true);
    this.error.set('');
    try {
      const result = await this.api.send(
        this.visit().code,
        this.uploadID,
        this.checkID,
        this.sendID,
        this.text().trim(),
        this.name().trim(),
      );
      if (!this.current()) return;
      if (!result?.id) throw Error();
      this.submitted.emit();
    } catch {
      if (this.current())
        this.error.set(
          'Sending was not confirmed. Retry the same question or check My questions.',
        );
    } finally {
      if (this.current()) this.busy.set(false);
    }
  }
}
