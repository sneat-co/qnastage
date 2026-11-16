const mix = (a, b, p) => a + (b - a) * p;
const clamp = (value) => Math.max(0, Math.min(1, value));
const ease = (p) => p * p * (3 - 2 * p);
const point = (x, y) => ({ x, y });

function movingFoot(from, to, phase, height) {
  const p = clamp(phase);
  const travel = ease(p);
  const arc = Math.sin(Math.PI * p);
  return {
    x: mix(from.x, to.x, travel), y: mix(from.y, to.y, travel) - height * arc * arc,
    pitch: p > 0 && p < 1 ? 14 * Math.sin(2 * Math.PI * p) * arc : 0,
  };
}

export function walkingPose(t, start, stop) {
  const phase = clamp((t - start) / (stop - start));
  const size = mix(1, 0.74, ease(phase));
  const firstLanding = point(506, 481);
  const rear = movingFoot(point(416, 528), point(541, 455), (phase - 0.38) / 0.43, 13);
  // The small closing step begins only once the uphill foot has fully landed.
  const front = phase < 0.83
    ? movingFoot(point(443, 521), firstLanding, phase / 0.36, 12)
    : movingFoot(firstLanding, point(523, 460), (phase - 0.83) / 0.16, 6);
  const weight = 0.5 + Math.sin(phase * Math.PI * 2) * 0.12;
  const bob = Math.sin(2 * Math.PI * phase) ** 2 * 3;
  const extension = 100 + 5 * ease(clamp((phase - 0.8) / 0.2));
  const hip = point(mix(rear.x, front.x, weight) + 5 * size, mix(rear.y, front.y, weight) - (extension - bob) * size);
  const tilt = -4 * Math.sin(2 * Math.PI * phase);
  const theta = tilt * Math.PI / 180;
  const hand = point(hip.x + (49 * Math.cos(theta) + 74 * Math.sin(theta)) * size,
    hip.y + (49 * Math.sin(theta) - 74 * Math.cos(theta)) * size);
  return { hip, feet: [rear, front], size, tilt, hand };
}

export function kneeFor(hip, ankle, upper, lower) {
  const dx = ankle.x - hip.x;
  const dy = ankle.y - hip.y;
  const length = Math.hypot(dx, dy);
  const extension = Math.max(1, length / (upper + lower - 0.5));
  const a = upper * extension;
  const b = lower * extension;
  const along = (a * a - b * b + length * length) / (2 * length);
  const out = Math.sqrt(Math.max(0, a * a - along * along));
  return point(hip.x + (dx * along + dy * out) / length, hip.y + (dy * along - dx * out) / length);
}
