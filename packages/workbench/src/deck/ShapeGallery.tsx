// The shape gallery (ADR-0080): the presets of the standard the editor draws, by category, as small
// drawings. Picking one adds it to the slide in front.
import { useTranslation } from 'react-i18next';
import { ToolPopover, usePopoverClose } from '../office/ui/OfficeToolbar';
import { presetGeometry, SHAPE_CATEGORIES } from './presets';
import { presetPath } from './geometry';
import { isLineGeom } from './model';

const W = 28;
const H = 20;

function Preview({ geom }: { geom: string }) {
  const g = presetGeometry(geom, W, H);
  const paths = g?.paths ?? [{ d: presetPath(geom, W, H), fill: true, stroke: true }];
  const line = isLineGeom(geom);
  return (
    <svg
      width={W + 4}
      height={H + 4}
      viewBox={`-2 -2 ${W + 4} ${H + 4}`}
      aria-hidden="true"
      focusable="false"
    >
      {paths.map((p, i) => (
        <path
          key={i}
          d={p.d}
          className={p.fill && !line ? 'pp-gallery-fill' : 'pp-gallery-open'}
          strokeWidth={1.2}
        />
      ))}
    </svg>
  );
}

function Panel({ onPick }: { onPick: (geom: string) => void }) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  return (
    <div className="pp-gallery" data-testid="deck-shape-gallery">
      {SHAPE_CATEGORIES.map((c) => (
        <div key={c.id} role="group" aria-label={t(`office.deck.category.${c.id}`)}>
          <h4>{t(`office.deck.category.${c.id}`)}</h4>
          <div className="pp-gallery-grid">
            {c.shapes.map((g) => (
              <button
                key={g}
                type="button"
                className="pp-gallery-item"
                title={t(`office.deck.geom.${g}`, { defaultValue: g })}
                aria-label={t(`office.deck.geom.${g}`, { defaultValue: g })}
                onClick={() => {
                  onPick(g);
                  close();
                }}
              >
                <Preview geom={g} />
              </button>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

export function ShapeGallery({
  disabled,
  onPick,
}: {
  disabled: boolean;
  onPick: (geom: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <ToolPopover
      label={t('office.deck.addShape')}
      disabled={disabled}
      className="pp-tool"
      testId="deck-shape-gallery-button"
      button={<>{t('office.deck.shapeShort')}</>}
      panel={<Panel onPick={onPick} />}
    />
  );
}
