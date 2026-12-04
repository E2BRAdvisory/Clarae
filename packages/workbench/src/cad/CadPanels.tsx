// The side panels of the drawing editor: layers (visibility, lock, color, current) and the properties
// of the selection. They only show what the engine reported and call back for changes.
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { CadModel } from '../app/api';
import { Icon } from '../shell/icons';
import { formatNum } from './geometry';

type LayerInfo = CadModel.LayerInfo;
type EntityInfo = CadModel.EntityInfo;

const hex = (n: number): string => '#' + (n & 0xffffff).toString(16).padStart(6, '0');

interface PanelsProps extends LayerProps, Omit<PropsProps, 'onLayer'> {
  layersOpen: boolean;
  propsOpen: boolean;
  onMoveToLayer: (name: string) => void;
}

/** Both panels, as the editor shows them side by side. */
export function CadPanels(p: PanelsProps) {
  return (
    <>
      {p.layersOpen && (
        <LayerPanel
          layers={p.layers}
          readOnly={p.readOnly}
          onVisible={p.onVisible}
          onLocked={p.onLocked}
          onCurrent={p.onCurrent}
        />
      )}
      {p.propsOpen && (
        <PropertiesPanel
          total={p.total}
          infos={p.infos}
          layers={p.layers}
          readOnly={p.readOnly}
          onLayer={p.onMoveToLayer}
        />
      )}
    </>
  );
}

interface LayerProps {
  layers: LayerInfo[];
  readOnly: boolean;
  onVisible: (name: string, visible: boolean) => void;
  onLocked: (name: string, locked: boolean) => void;
  onCurrent: (name: string) => void;
}

export function LayerPanel({ layers, readOnly, onVisible, onLocked, onCurrent }: LayerProps) {
  const { t } = useTranslation();
  return (
    <aside className="cad-panel" aria-label={t('office.cad.layers')}>
      <h3>{t('office.cad.layers')}</h3>
      <ul className="cad-layers">
        {layers.map((l) => (
          <li key={l.name} className={l.current ? 'current' : ''}>
            <button
              className="cad-icon-btn"
              aria-pressed={l.visible}
              aria-label={t(l.visible ? 'office.cad.hideLayer' : 'office.cad.showLayer', {
                name: l.name,
              })}
              title={t(l.visible ? 'office.cad.hideLayer' : 'office.cad.showLayer', {
                name: l.name,
              })}
              disabled={readOnly}
              onClick={() => onVisible(l.name, !l.visible)}
            >
              <Icon name={l.visible ? 'visible' : 'hidden'} size={14} />
            </button>
            <button
              className="cad-icon-btn"
              aria-pressed={l.locked}
              aria-label={t(l.locked ? 'office.cad.unlockLayer' : 'office.cad.lockLayer', {
                name: l.name,
              })}
              title={t(l.locked ? 'office.cad.unlockLayer' : 'office.cad.lockLayer', {
                name: l.name,
              })}
              disabled={readOnly}
              onClick={() => onLocked(l.name, !l.locked)}
            >
              <Icon name={l.locked ? 'lock' : 'unlock'} size={14} />
            </button>
            <span
              className="cad-swatch"
              role="img"
              aria-label={t('office.cad.layerColor', { name: l.name })}
              data-color={hex(l.rgb)}
              ref={(el) => {
                // a data color goes through the DOM style object: the CSP forbids a style attribute in markup
                if (el) el.style.backgroundColor = hex(l.rgb);
              }}
            />
            <button
              className="cad-layer-name"
              aria-current={l.current}
              title={t('office.cad.makeCurrent', { name: l.name })}
              disabled={readOnly}
              onClick={() => onCurrent(l.name)}
            >
              {l.name}
              {l.frozen ? ` (${t('office.cad.frozen')})` : ''}
            </button>
          </li>
        ))}
      </ul>
    </aside>
  );
}

interface PropsProps {
  /** How many are selected (the infos may be fewer: only the first ones are described). */
  total: number;
  infos: EntityInfo[];
  layers: LayerInfo[];
  readOnly: boolean;
  onLayer: (name: string) => void;
}

function colorLabel(t: TFunction, i: EntityInfo): string {
  if (i.trueColor >= 0) return hex(i.trueColor);
  if (i.color === 256) return t('office.cad.byLayer');
  if (i.color === 0) return t('office.cad.byBlock');
  return t('office.cad.aci', { n: i.color });
}

function weightLabel(t: TFunction, w: number): string {
  if (w === -1) return t('office.cad.byLayer');
  if (w === -2) return t('office.cad.byBlock');
  if (w === -3) return t('office.cad.defaultWeight');
  return `${formatNum(w / 100)} mm`;
}

function countByType(infos: EntityInfo[]): [string, number][] {
  const m = new Map<string, number>();
  for (const i of infos) m.set(i.type, (m.get(i.type) ?? 0) + 1);
  return [...m];
}

export function PropertiesPanel({ total, infos, layers, readOnly, onLayer }: PropsProps) {
  const { t } = useTranslation();
  const one = total === 1 ? infos[0] : undefined;
  const editable = infos.filter((i) => i.editable);
  return (
    <aside
      className="cad-panel"
      aria-label={t('office.cad.properties')}
      data-testid="cad-properties"
    >
      <h3>{t('office.cad.properties')}</h3>
      {total === 0 && <p className="muted">{t('office.cad.nothingSelected')}</p>}
      {total > 1 && (
        <>
          <p>{t('office.cad.objectsSelected', { count: total })}</p>
          <ul className="cad-types">
            {countByType(infos).map(([type, n]) => (
              <li key={type}>
                {type}: {n}
              </li>
            ))}
          </ul>
        </>
      )}
      {one && (
        <dl className="cad-props">
          <dt>{t('office.cad.type')}</dt>
          <dd>{one.type}</dd>
          <dt>{t('office.cad.layer')}</dt>
          <dd>{one.layer}</dd>
          <dt>{t('office.cad.color')}</dt>
          <dd>{colorLabel(t, one)}</dd>
          <dt>{t('office.cad.linetype')}</dt>
          <dd>{one.linetype}</dd>
          <dt>{t('office.cad.lineweight')}</dt>
          <dd>{weightLabel(t, one.lineweight)}</dd>
          {one.text && (
            <>
              <dt>{t('office.cad.textValue')}</dt>
              <dd>{one.text}</dd>
            </>
          )}
          {one.block && (
            <>
              <dt>{t('office.cad.block')}</dt>
              <dd>{one.block}</dd>
            </>
          )}
          {one.pts && one.pts.length > 0 && (
            <>
              <dt>{t('office.cad.points')}</dt>
              <dd>{one.pts.slice(0, 12).map(formatNum).join(', ')}</dd>
            </>
          )}
          {one.bounds.valid && (
            <>
              <dt>{t('office.cad.bounds')}</dt>
              <dd>
                {formatNum(one.bounds.minX)}, {formatNum(one.bounds.minY)} →{' '}
                {formatNum(one.bounds.maxX)}, {formatNum(one.bounds.maxY)}
              </dd>
            </>
          )}
        </dl>
      )}
      {infos.some((i) => !i.editable) && (
        <p className="cad-locked-note" role="note">
          {t('office.cad.notEditable', {
            reason: t(
              `office.cad.entityReason.${infos.find((i) => !i.editable)?.reason || 'other'}`,
            ),
          })}
        </p>
      )}
      {editable.length > 0 && (
        <label className="cad-field">
          <span>{t('office.cad.moveToLayer')}</span>
          <select
            value=""
            disabled={readOnly}
            onChange={(e) => e.target.value && onLayer(e.target.value)}
          >
            <option value="">{t('office.cad.chooseLayer')}</option>
            {layers.map((l) => (
              <option key={l.name} value={l.name}>
                {l.name}
              </option>
            ))}
          </select>
        </label>
      )}
    </aside>
  );
}
