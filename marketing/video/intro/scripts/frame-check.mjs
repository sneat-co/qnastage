import { execFileSync } from 'node:child_process';

export function scanFrames(file, expectedFrames) {
  const width = 64;
  const height = 36;
  const frameBytes = width * height;
  const frames = execFileSync('ffmpeg', [
    '-nostdin', '-v', 'error', '-i', file, '-map', '0:v:0', '-an',
    '-vf', `scale=${width}:${height}:flags=area,format=gray`,
    '-fps_mode', 'passthrough', '-f', 'rawvideo', 'pipe:1',
  ], { maxBuffer: frameBytes * (expectedFrames + 60) });
  if (frames.length !== expectedFrames * frameBytes) {
    throw new Error(`Expected ${expectedFrames} decoded frames in ${file}, got ${frames.length / frameBytes}`);
  }

  const flat = [];
  for (let index = 0; index < expectedFrames; index++) {
    const offset = index * frameBytes;
    let low = 255;
    let high = 0;
    for (const value of frames.subarray(offset, offset + frameBytes)) {
      low = Math.min(low, value);
      high = Math.max(high, value);
    }
    if (high - low < 3) flat.push(index);
  }
  return flat;
}
