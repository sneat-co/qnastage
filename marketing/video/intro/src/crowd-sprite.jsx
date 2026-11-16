import React, { useEffect, useId, useState } from 'react';
import { cancelRender, continueRender, delayRender, staticFile } from 'remotion';
import { QuestionToken } from './motion.jsx';

function Layer({ layer, image }) {
  const id = useId();
  if (!layer) return null;
  if (!layer.clip && !layer.path) return image(layer.asset);
  return <>
    <defs><clipPath id={id}>
      {layer.path
        ? <path d={layer.path} transform={layer.transform} />
        : <polygon points={layer.clip.map((point) => point.join(',')).join(' ')} />}
    </clipPath></defs>
    <g clipPath={`url(#${id})`}>{image(layer.asset)}</g>
  </>;
}

const rotateAt = (angle, [x, y]) => `rotate(${angle} ${x} ${y})`;

export function CrowdSpriteRig({ t, actor, shoulderAngle, elbowAngle }) {
  const edge = useId();
  const sprite = useId();
  const { asset, frame, body, head, upperArm, forearm, shoulder, elbow, spine, neck, card, cardLayer } = actor;
  const [ready] = useState(() => delayRender('Load the layered crowd sprite'));
  useEffect(() => {
    const sources = new Set([asset, body?.asset, head?.asset, upperArm?.asset, forearm?.asset, cardLayer?.asset].filter(Boolean));
    Promise.all([...sources].map(async (source) => {
      const image = new window.Image();
      image.src = staticFile(source);
      await image.decode();
    })).then(() => continueRender(ready)).catch(cancelRender);
  }, [asset, body, head, upperArm, forearm, cardLayer, ready]);

  const phase = t * Math.PI * 2 * (actor.frequency ?? 0.53) + (actor.phase ?? 0);
  const amplitude = actor.amplitude ?? 1;
  const bodyTurn = amplitude * 0.4 * Math.sin(phase * 0.7 + 0.24);
  const shoulderTurn = shoulderAngle ?? amplitude * 2 * Math.sin(phase + 0.34);
  const elbowTurn = elbowAngle ?? amplitude * 5 * Math.sin(phase - 0.3);
  const headTurn = -amplitude * 0.5 * Math.sin(phase * 0.69 + 0.36);
  const image = (override) => override
    ? <image href={staticFile(override)} x={frame.x} y={frame.y} width={frame.w} height={frame.h} />
    : <use href={`#${sprite}`} />;

  return <g transform={rotateAt(bodyTurn, spine)}>
    <defs>
      <filter id={edge} x="-14%" y="-14%" width="128%" height="128%">
        <feComponentTransfer><feFuncA type="linear" slope="1.2" intercept="-0.14" /></feComponentTransfer>
      </filter>
      <image id={sprite} href={staticFile(asset)} filter={`url(#${edge})`}
        x={frame.x} y={frame.y} width={frame.w} height={frame.h} />
    </defs>
    <g transform={rotateAt(shoulderTurn, shoulder)}>
      <Layer layer={upperArm} image={image} />
      <g transform={rotateAt(elbowTurn, elbow)}>
        <Layer layer={cardLayer} image={image} />
        {card && <g transform={`translate(${card.x} ${card.y}) rotate(${card.angle})`}>
          <g transform={`translate(${-card.width / 2} ${-card.width * 48 / 66})`}>
            <QuestionToken size={card.width} />
          </g>
        </g>}
        <Layer layer={forearm} image={image} />
      </g>
    </g>
    <Layer layer={body} image={image} />
    {head && <g transform={rotateAt(headTurn, neck)}><Layer layer={head} image={image} /></g>}
  </g>;
}
