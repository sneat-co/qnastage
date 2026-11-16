import React, { useId } from 'react';
import { staticFile } from 'remotion';

const dimensions = { width: 1672, height: 941 };
const mouthXs = [717, 742, 768, 793, 815, 841, 864, 890];
const mouthYs = [456, 475, 493, 510, 526, 544, 565];
const openRows = [0, -3, -8, 8, 18, 14, 0];

function mapTriangle(from, to) {
  const [p, q, r] = from;
  const [a, b, c] = to;
  const u = { x: q.x - p.x, y: q.y - p.y };
  const v = { x: r.x - p.x, y: r.y - p.y };
  const dx = { x: b.x - a.x, y: c.x - a.x };
  const dy = { x: b.y - a.y, y: c.y - a.y };
  const det = u.x * v.y - u.y * v.x;
  const xx = (dx.x * v.y - dx.y * u.y) / det;
  const yx = (dy.x * v.y - dy.y * u.y) / det;
  const xy = (dx.y * u.x - dx.x * v.x) / det;
  const yy = (dy.y * u.x - dy.x * v.x) / det;
  return `matrix(${xx} ${yx} ${xy} ${yy} ${a.x - xx * p.x - xy * p.y} ${a.y - yx * p.x - yy * p.y})`;
}

function expandTriangle(points) {
  const center = points.reduce((sum, { x, y }) => ({ x: sum.x + x / 3, y: sum.y + y / 3 }), { x: 0, y: 0 });
  return points.map(({ x, y }) => {
    const dx = x - center.x;
    const dy = y - center.y;
    const grow = 0.62 / Math.max(1, Math.hypot(dx, dy));
    return `${x + grow * dx},${y + grow * dy}`;
  }).join(' ');
}

export function ImageMesh({ imageId, xs, ys, move }) {
  const id = useId();
  const nodes = ys.map((y, row) => xs.map((x, column) => {
    const seam = row === 0 || column === 0 || row === ys.length - 1 || column === xs.length - 1;
    return { from: { x, y }, to: seam ? { x, y } : move(x, y, row, column) };
  }));
  const triangles = [];
  for (let row = 0; row < ys.length - 1; row += 1) {
    for (let column = 0; column < xs.length - 1; column += 1) {
      const upper = nodes[row];
      const lower = nodes[row + 1];
      triangles.push(
        [upper[column], upper[column + 1], lower[column + 1]],
        [upper[column], lower[column + 1], lower[column]],
      );
    }
  }

  return <g>
    <defs>
      {triangles.map((triangle, index) => <clipPath key={index} id={`${id}-${index}`}>
        <polygon points={expandTriangle(triangle.map(({ to }) => to))} />
      </clipPath>)}
    </defs>
    {triangles.map((triangle, index) => <g key={index} clipPath={`url(#${id}-${index})`}>
      <use href={`#${imageId}`}
        transform={mapTriangle(triangle.map(({ from }) => from), triangle.map(({ to }) => to))} />
    </g>)}
  </g>;
}

function MouthPatch({ imageId, shape }) {
  return <ImageMesh imageId={imageId} xs={mouthXs} ys={mouthYs} move={(x, y, row) => {
    const influence = Math.min(1, (x - mouthXs[0]) / 37, (mouthXs.at(-1) - x) / 37);
    const horizontal = [0, 0.27, 0.9, 1, 0.8, 0.37, 0][row];
    return {
      x: x + (x - 803) * (shape.spread - 1) * horizontal,
      y: y + shape.drop * openRows[row] * influence,
    };
  }} />;
}

function BlinkPatch({ imageId, blink, center, offset }) {
  if (blink < 0.001) return null;
  return <ImageMesh imageId={imageId}
    xs={[center - 51, center - 30, center, center + 30, center + 51]}
    ys={[292, 301, 311, 322, 333, 345].map((value) => value + offset)}
    move={(x, y) => ({
      x, y: y + blink * (317 + offset - y) * (Math.abs(x - center) > 5 ? 0.69 : 0.94),
    })} />;
}

function ListenerPatches({ imageId, gesture }) {
  const { blink, nod, breath } = gesture;
  const bodyXs = [433, 548, 673, 799, 919, 1019, 1129];
  const bodyYs = [42, 159, 279, 409, 525, 637, 761, 894];
  return <>
    {(nod > 0.002 || (blink < 0.002 && breath > 0.08)) && <ImageMesh imageId={imageId} xs={bodyXs} ys={bodyYs} move={(x, y, row, column) => {
      const point = Math.sin((row / (bodyYs.length - 1)) * Math.PI)
        * Math.sin((column / (bodyXs.length - 1)) * Math.PI);
      const shift = y < 575 ? nod * (11 + (x - 800) * 0.014) : -2.8 * breath;
      return { x: x + nod * (350 - y) * 0.012 * point, y: y + shift * point };
    }} />}
    <BlinkPatch imageId={imageId} blink={blink} center={736} offset={0} />
    <BlinkPatch imageId={imageId} blink={blink} center={857} offset={-3} />
  </>;
}

export function PaintedPortrait({ asset, mouth, listener, style }) {
  const imageId = useId();
  return <svg viewBox={`0 0 ${dimensions.width} ${dimensions.height}`} role="presentation" style={style}>
    <image id={imageId} href={staticFile(asset)} width={dimensions.width} height={dimensions.height} />
    {mouth && <MouthPatch imageId={imageId} shape={mouth} />}
    {listener && <ListenerPatches imageId={imageId} gesture={listener} />}
  </svg>;
}
