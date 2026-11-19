export const CLIP_MIME = 'video/mp4;codecs=avc1.42E01E,mp4a.40.2';
export function canRecordQuestion(): boolean {
  return (
    !!globalThis.isSecureContext &&
    typeof globalThis.navigator?.mediaDevices?.getUserMedia === 'function' &&
    typeof globalThis.MediaRecorder?.isTypeSupported === 'function' &&
    MediaRecorder.isTypeSupported(CLIP_MIME)
  );
}
export interface RecordedQuestion {
  clip: Blob;
  still: Blob;
}
export class ParticipantRecording {
  private stream?: MediaStream;
  private recorder?: MediaRecorder;
  private timer?: ReturnType<typeof setTimeout>;
  private canceled = false;

  async start(
    video: HTMLVideoElement,
    complete: (take: RecordedQuestion) => void,
    failed: () => void,
    started: () => void,
    current: () => boolean,
  ) {
    const stream = await navigator.mediaDevices.getUserMedia({
      video: {
        facingMode: 'user',
        width: { ideal: 640 },
        height: { ideal: 480 },
        frameRate: { ideal: 24 },
      },
      audio: { channelCount: { ideal: 1 } },
    });
    this.stream = stream;
    if (this.canceled || !current()) {
      this.close();
      return;
    }
    try {
      if (
        stream.getVideoTracks().length !== 1 ||
        stream.getAudioTracks().length !== 1
      )
        throw new Error('Camera and microphone required');
      video.srcObject = stream;
      await video.play();
      if (this.canceled || !current()) {
        this.close();
        return;
      }
      const recorder = new MediaRecorder(stream, {
        mimeType: CLIP_MIME,
        videoBitsPerSecond: 1_500_000,
        audioBitsPerSecond: 96_000,
      });
      this.recorder = recorder;
      const chunks: Blob[] = [];
      let still: Promise<Blob | null> | undefined;
      let bytes = 0;
      const fail = () => {
        if (!this.canceled) {
          this.close();
          failed();
        }
      };
      recorder.onerror = fail;
      recorder.ondataavailable = (e) => {
        bytes += e.data.size;
        if (bytes > 8 * 1024 * 1024) fail();
        else chunks.push(e.data);
      };
      recorder.onstop = async () => {
        clearTimeout(this.timer);
        if (this.canceled) return;
        this.stopTracks();
        const image = await still;
        if (this.canceled) return;
        const clip = new Blob(chunks, { type: 'video/mp4' });
        if (
          !image ||
          !image.size ||
          image.size > 200 * 1024 ||
          !clip.size ||
          performance.now() - begin > 31_000
        ) {
          fail();
          return;
        }
        complete({ clip, still: image });
      };
      const canvas = document.createElement('canvas');
      const ratio = Math.min(
        1,
        640 / Math.max(video.videoWidth, video.videoHeight),
      );
      canvas.width = Math.round(video.videoWidth * ratio);
      canvas.height = Math.round(video.videoHeight * ratio);
      const ctx = canvas.getContext('2d');
      if (!ctx || !canvas.width || !canvas.height)
        throw new Error('Camera preview unavailable');
      ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
      still = new Promise((resolve) =>
        canvas.toBlob(resolve, 'image/jpeg', 0.8),
      );
      const begin = performance.now();
      recorder.start();
      this.timer = setTimeout(() => this.stop(), 30_000);
      started();
    } catch (e) {
      this.close();
      throw e;
    }
  }
  stop() {
    if (this.recorder?.state === 'recording') this.recorder.stop();
  }
  private stopTracks() {
    this.stream?.getTracks().forEach((t) => t.stop());
    this.stream = undefined;
  }
  close() {
    this.canceled = true;
    clearTimeout(this.timer);
    this.stop();
    this.stopTracks();
  }
}
