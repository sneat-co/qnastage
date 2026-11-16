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

export function ImageMesh({ imageId, xs, ys, move, border }) {
  const id = useId();
  const nodes = ys.map((y, row) => xs.map((x, column) => {
    const seam = row === 0 || column === 0 || row === ys.length - 1 || column === xs.length - 1;
    return { from: { x, y }, to: seam ? border?.(x, y) ?? { x, y } : move(x, y, row, column) };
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

function mouthPoint(shape, x, y) {
  const row = mouthYs.indexOf(y);
  if (row < 0 || x <= mouthXs[0] || x >= mouthXs.at(-1)) return { x, y };
  const influence = Math.min(1, (x - mouthXs[0]) / 37, (mouthXs.at(-1) - x) / 37);
  const horizontal = [0, 0.27, 0.9, 1, 0.8, 0.37, 0][row];
  return {
    x: x + (x - 803) * (shape.spread - 1) * horizontal,
    y: y + shape.drop * openRows[row] * influence,
  };
}

const callerXs = [253, 414, 541, 629, 680, ...mouthXs, 920, 975, 1074, 1216, 1407];
const callerYs = [0, 90, 186, 261, 292, 327, 374, 419, ...mouthYs, 604, 656, 724, 804, 881, 941];

function weight(value, near, far, falloff) {
  const p = Math.max(0, Math.min(1, (value - near) / falloff, (far - value) / falloff));
  return p * p * (3 - 2 * p);
}

function CallerPatches({ imageId, shape }) {
  const { lean = 0, tilt = 0, brow = 0 } = shape;
  if (lean < 0.001 && tilt < 0.001 && brow < 0.001) {
    return <ImageMesh imageId={imageId} xs={mouthXs} ys={mouthYs} move={(x, y) => mouthPoint(shape, x, y)} />;
  }
  const radians = tilt * 1.7 * Math.PI / 180;
  return <ImageMesh imageId={imageId} xs={callerXs} ys={callerYs} move={(x, y) => {
    const local = mouthPoint(shape, x, y);
    const head = weight(x, 306, 1322, 224) * weight(y, 0, 715, 160);
    const body = weight(x, 286, 1370, 235) * weight(y, 430, 921, 147);
    const brows = weight(x, 636, 938, 49) * weight(y, 263, 326, 21);
    const jaw = weight(x, 657, 964, 90) * weight(y, 532, 633, 38);
    const dx = x - 800;
    const dy = y - 639;
    return {
      x: local.x + head * (10.5 * lean + dx * (Math.cos(radians) - 1) - dy * Math.sin(radians)),
      y: local.y + head * (7.5 * lean + dx * Math.sin(radians) + dy * (Math.cos(radians) - 1))
        - 3.8 * brow * brows - 4.5 * body * lean + 4.3 * Math.max(shape.drop, 0) * jaw,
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

const listenerXs = [433, 548, 673, 799, 919, 1019, 1129];
const listenerYs = [42, 159, 279, 409, 525, 637, 761, 894];

function gridPhase(value, values) {
  const index = Math.min(values.findLastIndex((entry) => entry <= value), values.length - 2);
  return (index + (value - values[index]) / (values[index + 1] - values[index])) / (values.length - 1);
}

function listenerPoint(x, y, gesture) {
  const { nod, breath, smile = 0 } = gesture;
  const point = Math.sin(gridPhase(y, listenerYs) * Math.PI) * Math.sin(gridPhase(x, listenerXs) * Math.PI);
  const shift = y < 575 ? nod * (11 + (x - 800) * 0.014) - 9 * smile : -2.8 * breath;
  return { x: x + nod * (350 - y) * 0.012 * point, y: y + shift * point };
}

function ListenerPatches({ imageId, gesture }) {
  const { blink, nod, breath, smile = 0 } = gesture;
  return <>
    {(nod > 0.002 || smile > 0.002 || (blink < 0.002 && breath > 0.08))
      && <ImageMesh imageId={imageId} xs={listenerXs} ys={listenerYs} move={(x, y) => listenerPoint(x, y, gesture)} />}
    <BlinkPatch imageId={imageId} blink={blink} center={736} offset={0} />
    <BlinkPatch imageId={imageId} blink={blink} center={857} offset={-3} />
    {smile > 0.002 && <ImageMesh imageId={imageId}
      xs={[655, 700, 731, 751, 775, 801, 826, 852, 882, 916, 945]}
      ys={[291, 314, 335, 367, 399, 421, 432, 452, 475, 491, 513]}
      border={(x, y) => listenerPoint(x, y, gesture)}
      move={(x, y) => {
        const rim = weight(x, 655, 945, 42) * weight(y, 291, 513, 39);
        const mouth = weight(x, 707, 893, 50) * weight(y, 406, 479, 24);
        const corner = Math.min(1, Math.abs(x - 802) / 46);
        const cheek = weight(x, 677, 923, 46) * weight(y, 349, 450, 35) * corner;
        const eye = weight(y, 302, 354, 15) * corner;
        return listenerPoint(
          x + smile * (x - 802) * mouth * 0.18 * rim,
          y - smile * (12.5 * mouth * corner + 5 * cheek + 3.4 * eye) * rim, gesture,
        );
      }} />}
  </>;
}

export function PaintedPortrait({ asset, mouth, listener, style, layoutProgress = 0 }) {
  const imageId = useId();
  const artworkId = useId();
  const shift = layoutProgress * 150;
  const regions = [[0, 410, 0, 410 - shift], [410, 1200, 410 - shift, 1200 - shift],
    [1200, dimensions.width, 1200 - shift, dimensions.width]];
  const artwork = <>
    <image id={imageId} href={staticFile(asset)} width={dimensions.width} height={dimensions.height} />
    {mouth && <CallerPatches imageId={imageId} shape={mouth} />}
    {listener && <ListenerPatches imageId={imageId} gesture={listener} />}
  </>;

  return <svg viewBox={`0 0 ${dimensions.width} ${dimensions.height}`} role="presentation" style={style}>
    {shift === 0 ? artwork : <>
      <defs>
        <g id={artworkId}>{artwork}</g>
        {regions.map(([start, stop], index) => <clipPath key={start} id={`${artworkId}-section-${index}`}>
          <rect x={start - 0.4} y="0" width={stop - start + 0.8} height={dimensions.height} />
        </clipPath>)}
      </defs>
      {regions.map(([start, stop, left, right], index) => {
        const scaleX = (right - left) / (stop - start);
        return <g key={start} transform={`translate(${left - start * scaleX} 0) scale(${scaleX} 1)`}>
          <g clipPath={`url(#${artworkId}-section-${index})`}><use href={`#${artworkId}`} /></g>
        </g>;
      })}
    </>}
  </svg>;
}
