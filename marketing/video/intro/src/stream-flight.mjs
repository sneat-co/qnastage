const hand = [818, 467];
const heldWidth = 117;
const heldAngle = -12;
const halfHeight = (size) => size * 24 / 66;
const radians = (angle) => angle * Math.PI / 180;
const held = radians(heldAngle);

// Convert the held card's bottom anchor to its center once. The entire
// flight uses that same center origin, including the first rendered frame.
const center = [
  hand[0] + halfHeight(heldWidth) * Math.sin(held),
  hand[1] - halfHeight(heldWidth) * Math.cos(held),
];
const route = [center, [995, 260], [885, 128], [610, 215]];
export const streamTrail = `M${center.join(' ')} C${route.slice(1).map((point) => point.join(' ')).join(' ')}`;

export function streamCardPose(raw) {
  const p = Math.min(1, Math.max(0, raw));
  const progress = p * p * (3 - 2 * p);
  const q = 1 - progress;
  const weights = [q ** 3, 3 * q * q * progress, 3 * q * progress * progress, progress ** 3];
  const [x, y] = [0, 1].map((axis) => route.reduce((sum, point, index) => sum + point[axis] * weights[index], 0));
  const size = heldWidth + (55 - heldWidth) * progress;
  const turn = heldAngle + (8 - heldAngle) * progress;
  const angle = radians(turn);
  const bottom = y + size / 2 * Math.abs(Math.sin(angle)) + halfHeight(size) * Math.cos(angle);
  return { x, y, size, turn, bottom, progress };
}

// In screen coordinates the raised hand is entirely below its fingertip.
// Leave a gap beyond the rotated card bounds, then hold the clear pose.
const clearanceProgress = Array.from({ length: 1001 }, (_, i) => i / 1000)
  .find((p) => streamCardPose(p).bottom <= hand[1] - 24);
export const streamHandLowerTime = (start, end) => start + (end - start) * clearanceProgress + 0.24;
