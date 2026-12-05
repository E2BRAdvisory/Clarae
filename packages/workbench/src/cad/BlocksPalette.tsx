// The palette of blocks (ADR-0078, M45): the definitions of the drawing (Info.blocks) with a preview of the box of
// each one and its base point, the scale and the rotation to insert it with, and the button that starts INSERT.
// The attribute values are asked at the command line, one by one, as INSERT does when typed.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { NumberField, Swatch } from './CadFields';
import { insertParamsOk } from './toolsBlock';
import type { BlockRef } from './tools';

/** A block of Info.blocks as the palette lists it. */
export interface PaletteBlock extends BlockRef {
  entities?: number;
}

export interface InsertRequest {
  name: string;
  scale: number;
  rotation: number;
}

/** The box of a block fitted in a square of `size` pixels, with the base point, for the preview (y goes up). */
export function blockOutline(
  b: BlockRef,
  size: number,
  pad = 6,
): { rect: { x: number; y: number; w: number; h: number }; base: { x: number; y: number } } | null {
  const { minX, minY, maxX, maxY, valid } = b.bounds;
  if (!valid) return null;
  const w = maxX - minX;
  const h = maxY - minY;
  const k = (size - 2 * pad) / Math.max(w, h, 1e-9);
  const rw = w * k;
  const rh = h * k;
  const x = (size - rw) / 2;
  const y = (size - rh) / 2;
  return {
    rect: { x, y, w: rw, h: rh },
    // a base point outside the box (it can be) is kept in the square so the cross is still seen
    base: {
      x: Math.min(size - 2, Math.max(2, x + (b.baseX - minX) * k)),
      y: Math.min(size - 2, Math.max(2, y + rh - (b.baseY - minY) * k)),
    },
  };
}

export function BlocksPalette({
  blocks,
  readOnly,
  defaults,
  onInsert,
}: {
  blocks: PaletteBlock[];
  readOnly: boolean;
  /** What the last insert used: the scale and the rotation the fields start from. */
  defaults: { scale: number; rotation: number };
  onInsert: (req: InsertRequest) => void;
}) {
  const { t } = useTranslation();
  const [picked, setPicked] = useState('');
  const [scale, setScale] = useState(defaults.scale);
  const [rotation, setRotation] = useState(defaults.rotation);
  // a block that is gone (an undo took the definition away) is simply not picked any more
  const current = blocks.find((b) => b.name === picked);
  const ok = !readOnly && !!current && insertParamsOk(scale, rotation);
  return (
    <aside className="cad-panel" aria-label={t('office.cad.blocksPanel')} data-testid="cad-blocks">
      <h3>{t('office.cad.blocksPanel')}</h3>
      {blocks.length === 0 && <p className="muted">{t('office.cad.noBlocks')}</p>}
      <ul className="cad-blocks" role="listbox" aria-label={t('office.cad.blocksPanel')}>
        {blocks.map((b) => {
          const o = blockOutline(b, 44);
          const attrs = (b.attributes ?? []).length;
          return (
            <li key={b.name} role="presentation">
              <button
                type="button"
                role="option"
                aria-selected={b.name === picked}
                className={'cad-block' + (b.name === picked ? ' on' : '')}
                onClick={() => setPicked(b.name)}
                onDoubleClick={() => {
                  setPicked(b.name);
                  if (!readOnly && insertParamsOk(scale, rotation))
                    onInsert({ name: b.name, scale, rotation });
                }}
              >
                <Swatch
                  deps={[
                    b.bounds.minX,
                    b.bounds.minY,
                    b.bounds.maxX,
                    b.bounds.maxY,
                    b.baseX,
                    b.baseY,
                  ]}
                  draw={(ctx, theme, size) => {
                    const out = blockOutline(b, size);
                    if (!out) return;
                    ctx.strokeStyle = theme.fg;
                    ctx.lineWidth = 1;
                    ctx.strokeRect(out.rect.x + 0.5, out.rect.y + 0.5, out.rect.w, out.rect.h);
                    ctx.strokeStyle = theme.accent;
                    ctx.beginPath();
                    ctx.moveTo(out.base.x - 3, out.base.y);
                    ctx.lineTo(out.base.x + 3, out.base.y);
                    ctx.moveTo(out.base.x, out.base.y - 3);
                    ctx.lineTo(out.base.x, out.base.y + 3);
                    ctx.stroke();
                  }}
                />
                <span className="cad-block-name">{b.name}</span>
                <span className="cad-block-meta muted">
                  {t('office.cad.blockMeta', { count: b.entities ?? 0 })}
                  {attrs > 0 ? ' · ' + t('office.cad.blockAttrs', { count: attrs }) : ''}
                  {o ? '' : ' · ' + t('office.cad.blockEmpty')}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
      <label className="cad-field">
        <span>{t('office.cad.insertScale')}</span>
        <NumberField
          value={scale}
          label={t('office.cad.insertScale')}
          accept={(n) => n > 0}
          disabled={readOnly}
          onCommit={setScale}
          testId="cad-insert-scale"
        />
      </label>
      <label className="cad-field">
        <span>{t('office.cad.insertRotation')}</span>
        <NumberField
          value={rotation}
          label={t('office.cad.insertRotation')}
          accept={() => true}
          disabled={readOnly}
          onCommit={setRotation}
          testId="cad-insert-rotation"
        />
      </label>
      <div className="cad-panel-actions">
        <button
          type="button"
          className="cad-small-btn"
          disabled={!ok}
          onClick={() => current && onInsert({ name: current.name, scale, rotation })}
        >
          {t('office.cad.insertBlock')}
        </button>
      </div>
    </aside>
  );
}
