// The side panels of the drawing editor: the layers (new, rename, visibility, lock, freeze, color,
// linetype, lineweight, current, delete, purge) and the properties of the selection (layer, color,
// linetype and lineweight, with the values that differ shown as mixed; the text of a TEXT or MTEXT).
// They only show what the engine reported and call back for every change; the view runs the ops.
import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { CadModel } from '../app/api';
import { Icon } from '../shell/icons';
import { CadIcon } from './CadIcon';
import { TextField } from './CadFields';
import { formatNum } from './geometry';
import { HatchEditor, type HatchValues } from './HatchPanel';

type LayerInfo = CadModel.LayerInfo;
type EntityInfo = CadModel.EntityInfo;

const hex = (n: number): string => '#' + (n & 0xffffff).toString(16).padStart(6, '0');

/** The lineweights of a DXF in hundredths of a millimetre, the standard series. */
export const LINEWEIGHTS = [
  0, 5, 9, 13, 15, 18, 20, 25, 30, 35, 40, 50, 53, 60, 70, 80, 90, 100, 106, 120, 140, 158, 200,
  211,
] as const;

/** The value of the option that stands for properties that differ among the selected objects. */
const MIXED = '__mixed__';

/** What a double click on an object asks the properties to show: its attributes, its text or its hatch. */
export interface FocusRequest {
  kind: 'attrs' | 'dimText' | 'hatch';
}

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
          linetypes={p.linetypes}
          readOnly={p.readOnly}
          error={p.error}
          onOp={p.onOp}
          {...(p.viewport !== undefined ? { viewport: p.viewport } : {})}
          {...(p.onViewportFreeze ? { onViewportFreeze: p.onViewportFreeze } : {})}
        />
      )}
      {p.propsOpen && (
        <PropertiesPanel
          total={p.total}
          infos={p.infos}
          layers={p.layers}
          linetypes={p.linetypes}
          readOnly={p.readOnly}
          onLayer={p.onMoveToLayer}
          onSetProps={p.onSetProps}
          onEditText={p.onEditText}
          hatchPatterns={p.hatchPatterns}
          dimStyles={p.dimStyles}
          onSetHatch={p.onSetHatch}
          onSetDimText={p.onSetDimText}
          onSetDimStyle={p.onSetDimStyle}
          onSetAttribute={p.onSetAttribute}
          focus={p.focus}
          onFocused={p.onFocused}
        />
      )}
    </>
  );
}

interface LayerProps {
  layers: LayerInfo[];
  linetypes: string[];
  readOnly: boolean;
  /** The message of the last layer change that failed (translated), shown in the panel. */
  error: string;
  /** One layer op: the LayerOp of the engine (action, name...). */
  onOp: (layer: Record<string, unknown>) => void;
  /**
   * The viewport selected on a layout (ADR-0084): its layers frozen are shown in a column "In the viewport",
   * where each layer is shown or frozen for that viewport alone. Null or absent: no column.
   */
  viewport?: { id: string; number: number; frozen: readonly string[]; locked: boolean } | null;
  onViewportFreeze?: (name: string, freeze: boolean) => void;
}

const weightName = (t: TFunction, w: number): string => {
  if (w === -1) return t('office.cad.byLayer');
  if (w === -2) return t('office.cad.byBlock');
  if (w === -3) return t('office.cad.defaultWeight');
  return `${formatNum(w / 100)} mm`;
};

export function LayerPanel({
  layers,
  linetypes,
  readOnly,
  error,
  onOp,
  viewport,
  onViewportFreeze,
}: LayerProps) {
  const { t } = useTranslation();
  const [picked, setPicked] = useState('');
  const [naming, setNaming] = useState('');
  const [adding, setAdding] = useState(false);
  const [rename, setRename] = useState<string | null>(null);
  const layer = layers.find((l) => l.name === picked);
  // a layer renamed, deleted or purged is simply not found any more: the detail closes with it
  const toggle = (
    l: LayerInfo,
    on: boolean,
    onKey: string,
    offKey: string,
    iconOn: 'visible' | 'lock',
    iconOff: 'hidden' | 'unlock',
    run: () => void,
  ) => (
    <button
      className="cad-icon-btn"
      aria-pressed={on}
      aria-label={t(on ? offKey : onKey, { name: l.name })}
      title={t(on ? offKey : onKey, { name: l.name })}
      disabled={readOnly}
      onClick={run}
    >
      <Icon name={on ? iconOn : iconOff} size={14} />
    </button>
  );
  const commitNew = (): void => {
    const name = naming.trim();
    setNaming('');
    setAdding(false);
    if (name) onOp({ action: 'new', name });
  };
  const commitRename = (): void => {
    const next = (rename ?? '').trim();
    setRename(null);
    if (layer && next && next !== layer.name)
      onOp({ action: 'rename', name: layer.name, newName: next });
  };
  return (
    <aside className="cad-panel" aria-label={t('office.cad.layers')} data-testid="cad-layers">
      <h3>{t('office.cad.layers')}</h3>
      <div className="cad-panel-actions">
        <button
          type="button"
          className="cad-icon-btn"
          aria-label={t('office.cad.layerNew')}
          title={t('office.cad.layerNew')}
          aria-pressed={adding}
          disabled={readOnly}
          onClick={() => setAdding((v) => !v)}
        >
          <CadIcon name="layerNew" />
        </button>
        <button
          type="button"
          className="cad-icon-btn"
          aria-label={t('office.cad.layerPurge')}
          title={t('office.cad.layerPurge') + ' — ' + t('office.cad.layerPurgeHint')}
          disabled={readOnly}
          onClick={() => onOp({ action: 'purge' })}
        >
          <CadIcon name="layerPurge" />
        </button>
      </div>
      {adding && (
        <label className="cad-field">
          <span>{t('office.cad.layerName')}</span>
          <input
            autoFocus
            value={naming}
            spellCheck={false}
            onChange={(e) => setNaming(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') commitNew();
              else if (e.key === 'Escape') {
                e.stopPropagation();
                setAdding(false);
                setNaming('');
              }
            }}
          />
        </label>
      )}
      {error && (
        <p className="cad-locked-note" role="alert">
          {error}
        </p>
      )}
      {viewport && onViewportFreeze && (
        <p className="cad-hint muted" data-testid="cad-layers-viewport">
          {t('office.cad.viewport.layersFor', { number: viewport.number })}
        </p>
      )}
      <ul className="cad-layers">
        {layers.map((l) => (
          <li
            key={l.name}
            className={(l.current ? 'current ' : '') + (l.name === picked ? 'picked' : '')}
          >
            {toggle(
              l,
              l.visible,
              'office.cad.showLayer',
              'office.cad.hideLayer',
              'visible',
              'hidden',
              () => onOp({ action: 'visible', name: l.name, visible: !l.visible }),
            )}
            {toggle(
              l,
              l.locked,
              'office.cad.lockLayer',
              'office.cad.unlockLayer',
              'lock',
              'unlock',
              () => onOp({ action: 'lock', name: l.name, locked: !l.locked }),
            )}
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
            {viewport && onViewportFreeze && (
              <input
                type="checkbox"
                className="cad-vp-layer"
                checked={!viewport.frozen.some((n) => n.toLowerCase() === l.name.toLowerCase())}
                disabled={readOnly || viewport.locked}
                aria-label={t('office.cad.viewport.layerShown', { name: l.name })}
                title={t('office.cad.viewport.layerShown', { name: l.name })}
                onChange={(e) => onViewportFreeze(l.name, !e.target.checked)}
              />
            )}
            <button
              className="cad-layer-name"
              aria-current={l.current}
              aria-pressed={l.name === picked}
              title={t('office.cad.layerPick', { name: l.name })}
              onClick={() => setPicked(l.name === picked ? '' : l.name)}
              onDoubleClick={() => !readOnly && onOp({ action: 'current', name: l.name })}
            >
              {l.name}
              {l.frozen ? ` (${t('office.cad.frozen')})` : ''}
            </button>
          </li>
        ))}
      </ul>
      {layer && (
        <div
          className="cad-layer-detail"
          role="group"
          aria-label={t('office.cad.layerDetail', { name: layer.name })}
        >
          {rename === null ? (
            <button
              className="cad-small-btn"
              disabled={readOnly}
              onClick={() => setRename(layer.name)}
            >
              {t('office.cad.layerRename')}
            </button>
          ) : (
            <label className="cad-field">
              <span>{t('office.cad.layerName')}</span>
              <input
                autoFocus
                value={rename}
                spellCheck={false}
                onChange={(e) => setRename(e.target.value)}
                onBlur={commitRename}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') commitRename();
                  else if (e.key === 'Escape') {
                    e.stopPropagation();
                    setRename(null);
                  }
                }}
              />
            </label>
          )}
          <label className="cad-field">
            <span>{t('office.cad.aciColor')}</span>
            <AciInput
              value={layer.color}
              disabled={readOnly}
              onCommit={(n) => onOp({ action: 'color', name: layer.name, color: n })}
            />
          </label>
          <label className="cad-field">
            <span>{t('office.cad.linetype')}</span>
            <select
              value={layer.linetype}
              disabled={readOnly}
              onChange={(e) =>
                onOp({ action: 'linetype', name: layer.name, linetype: e.target.value })
              }
            >
              {[...new Set([layer.linetype, ...linetypes])].map((lt) => (
                <option key={lt} value={lt}>
                  {lt}
                </option>
              ))}
            </select>
          </label>
          <label className="cad-field">
            <span>{t('office.cad.lineweight')}</span>
            <select
              value={layer.lineweight}
              disabled={readOnly}
              onChange={(e) =>
                onOp({ action: 'lineweight', name: layer.name, lineweight: Number(e.target.value) })
              }
            >
              {[...new Set([-3, layer.lineweight, ...LINEWEIGHTS])].map((w) => (
                <option key={w} value={w}>
                  {weightName(t, w)}
                </option>
              ))}
            </select>
          </label>
          <div className="cad-panel-actions">
            <button
              className="cad-small-btn"
              disabled={readOnly || layer.current}
              onClick={() => onOp({ action: 'current', name: layer.name })}
            >
              {t('office.cad.layerCurrent')}
            </button>
            <button
              className="cad-small-btn"
              disabled={readOnly}
              onClick={() => onOp({ action: layer.frozen ? 'thaw' : 'freeze', name: layer.name })}
            >
              {t(layer.frozen ? 'office.cad.layerThaw' : 'office.cad.layerFreeze')}
            </button>
            <button
              className="cad-small-btn danger"
              disabled={readOnly}
              onClick={() => onOp({ action: 'delete', name: layer.name })}
            >
              {t('office.cad.layerDelete')}
            </button>
          </div>
        </div>
      )}
    </aside>
  );
}

/** The index of an AutoCAD color, 1 to 255, committed on Enter or when the field is left. */
function AciInput({
  value,
  disabled,
  onCommit,
}: {
  value: number;
  disabled: boolean;
  onCommit: (n: number) => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState(String(value));
  // the value changed from outside (another layer, an undo): show it, as the field was not being typed in
  const [seen, setSeen] = useState(value);
  if (seen !== value) {
    setSeen(value);
    setText(String(value));
  }
  const commit = (): void => {
    const n = Math.round(Number(text));
    if (Number.isInteger(n) && n >= 1 && n <= 255) {
      if (n !== value) onCommit(n);
    } else setText(String(value));
  };
  return (
    <input
      type="number"
      min={1}
      max={255}
      value={text}
      disabled={disabled}
      aria-label={t('office.cad.aciIndex')}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === 'Enter' && commit()}
    />
  );
}

interface PropsProps {
  /** How many are selected (the infos may be fewer: only the first ones are described). */
  total: number;
  infos: EntityInfo[];
  layers: LayerInfo[];
  linetypes: string[];
  readOnly: boolean;
  onLayer: (name: string) => void;
  /** Sets properties of the editable selection: the Props of the setProps op. */
  onSetProps: (props: Record<string, unknown>) => void;
  /** Opens the editor of the text of the selected TEXT or MTEXT. */
  onEditText: () => void;
  /** The patterns of the engine, for the hatch section. */
  hatchPatterns: string[];
  /** The dimension styles of the drawing (the current one marked). */
  dimStyles: CadModel.DimStyleInfo[];
  onSetHatch: (values: HatchValues) => void;
  /** The replacement text of the selected dimension; empty shows the measurement again. */
  onSetDimText: (text: string) => void;
  /** The style of the selected dimension. */
  onSetDimStyle: (name: string) => void;
  /** The value of the attribute `tag` of the selected insert. */
  onSetAttribute: (tag: string, value: string) => void;
  /** A double click asked for a section: it takes the focus once it is shown, then says so. */
  focus: FocusRequest | null;
  onFocused: () => void;
}

/** A section of the properties that takes the focus when a double click asked for it (and then clears the ask). */
function Section({
  kind,
  title,
  focus,
  onFocused,
  children,
}: {
  kind: FocusRequest['kind'];
  title: string;
  focus: FocusRequest | null;
  onFocused: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLElement>(null);
  const wanted = focus?.kind === kind;
  useEffect(() => {
    if (!wanted) return;
    ref.current?.querySelector<HTMLElement>('input:not(:disabled),button:not(:disabled)')?.focus();
    onFocused();
  }, [wanted, onFocused]);
  return (
    <section ref={ref} className="cad-prop-section" aria-label={title}>
      <h4>{title}</h4>
      {children}
    </section>
  );
}

function colorLabel(t: TFunction, i: EntityInfo): string {
  if (i.trueColor >= 0) return hex(i.trueColor);
  if (i.color === 256) return t('office.cad.byLayer');
  if (i.color === 0) return t('office.cad.byBlock');
  return t('office.cad.aci', { n: i.color });
}

function countByType(infos: EntityInfo[]): [string, number][] {
  const m = new Map<string, number>();
  for (const i of infos) m.set(i.type, (m.get(i.type) ?? 0) + 1);
  return [...m];
}

/** The value all agree on, or the marker of mixed values. */
function common<T>(list: EntityInfo[], pick: (i: EntityInfo) => T): T | typeof MIXED {
  const first = list[0];
  if (!first) return MIXED;
  const v = pick(first);
  return list.every((i) => pick(i) === v) ? v : MIXED;
}

/** The color of an entity as one value of the selector: "layer", "block", "aci:N" or "true:RRGGBB". */
const colorKey = (i: EntityInfo): string =>
  i.trueColor >= 0
    ? 'true:' + (i.trueColor & 0xffffff).toString(16).padStart(6, '0')
    : i.color === 256
      ? 'layer'
      : i.color === 0
        ? 'block'
        : 'aci:' + i.color;

export function PropertiesPanel({
  total,
  infos,
  layers,
  linetypes,
  readOnly,
  onLayer,
  onSetProps,
  onEditText,
  hatchPatterns,
  dimStyles,
  onSetHatch,
  onSetDimText,
  onSetDimStyle,
  onSetAttribute,
  focus,
  onFocused,
}: PropsProps) {
  const { t } = useTranslation();
  const one = total === 1 ? infos[0] : undefined;
  const editable = infos.filter((i) => i.editable);
  const can = !readOnly && editable.length > 0;
  const color = common(editable, colorKey);
  const colorKind = color === MIXED ? MIXED : (color.split(':')[0] ?? 'layer');
  const isText = !!one && one.editable && (one.type === 'TEXT' || one.type === 'MTEXT');
  const aci = color.startsWith('aci:') ? color.slice(4) : '7';
  const layerValue = common(editable, (i) => i.layer);
  const typeValue = common(editable, (i) => i.linetype);
  const weightValue = common(editable, (i) => i.lineweight);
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
          <dd>{weightName(t, one.lineweight)}</dd>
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
      {isText && (
        <button className="cad-small-btn" disabled={readOnly} onClick={onEditText}>
          {t('office.cad.editText')}
        </button>
      )}
      {one?.hatch && (
        <Section
          kind="hatch"
          title={t('office.cad.hatchEditor')}
          focus={focus}
          onFocused={onFocused}
        >
          <HatchEditor
            values={{ pattern: one.hatch.pattern, scale: one.hatch.scale, angle: one.hatch.angle }}
            patterns={hatchPatterns}
            disabled={!can}
            onChange={onSetHatch}
          />
          {one.hatch.gradient && <p className="muted">{t('office.cad.hatchGradient')}</p>}
        </Section>
      )}
      {one?.dim && (
        <Section
          kind="dimText"
          title={t('office.cad.dimSection')}
          focus={focus}
          onFocused={onFocused}
        >
          <dl className="cad-props">
            <dt>{t('office.cad.dimKind')}</dt>
            <dd>{t(`office.cad.dimKinds.${one.dim.kind}`, { defaultValue: one.dim.kind })}</dd>
            <dt>{t('office.cad.dimMeasurement')}</dt>
            <dd>{formatNum(one.dim.measurement)}</dd>
          </dl>
          <label className="cad-field">
            <span>{t('office.cad.dimText')}</span>
            <TextField
              value={one.dim.text ?? ''}
              label={t('office.cad.dimText')}
              placeholder="<>"
              disabled={!can}
              onCommit={onSetDimText}
              testId="cad-dim-text"
            />
          </label>
          {one.dim.text && (
            <button className="cad-small-btn" disabled={!can} onClick={() => onSetDimText('')}>
              {t('office.cad.dimTextReset')}
            </button>
          )}
          {dimStyles.length > 0 && (
            <label className="cad-field">
              <span>{t('office.cad.dimStyle')}</span>
              <select
                value={one.dim.style}
                disabled={!can}
                onChange={(e) => onSetDimStyle(e.target.value)}
              >
                {!dimStyles.some((s) => s.name === one.dim?.style) && (
                  <option value={one.dim.style}>{one.dim.style}</option>
                )}
                {dimStyles.map((s) => (
                  <option key={s.name} value={s.name}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
          )}
        </Section>
      )}
      {one?.attributes && one.attributes.length > 0 && (
        <Section
          kind="attrs"
          title={t('office.cad.attributes')}
          focus={focus}
          onFocused={onFocused}
        >
          {one.attributes.map((a) => (
            <label key={a.tag} className="cad-field">
              <span>{a.prompt || a.tag}</span>
              <TextField
                value={a.value}
                label={t('office.cad.attributeValue', { tag: a.tag })}
                disabled={!can || !!a.constant}
                onCommit={(v) => onSetAttribute(a.tag, v)}
                testId={'cad-attr-' + a.tag}
              />
            </label>
          ))}
        </Section>
      )}
      {editable.length > 0 && (
        <div className="cad-prop-edit" role="group" aria-label={t('office.cad.editProps')}>
          <label className="cad-field">
            <span>{t('office.cad.layer')}</span>
            <select
              value={layerValue}
              disabled={!can}
              onChange={(e) => e.target.value !== MIXED && onLayer(e.target.value)}
            >
              {layerValue === MIXED && <option value={MIXED}>{t('office.cad.mixed')}</option>}
              {layers.map((l) => (
                <option key={l.name} value={l.name}>
                  {l.name}
                </option>
              ))}
            </select>
          </label>
          <label className="cad-field">
            <span>{t('office.cad.color')}</span>
            <select
              value={colorKind}
              disabled={!can}
              onChange={(e) => {
                const k = e.target.value;
                if (k === 'layer') onSetProps({ color: 256, trueColor: -1 });
                else if (k === 'block') onSetProps({ color: 0, trueColor: -1 });
                else if (k === 'aci') onSetProps({ color: Number(aci) || 7, trueColor: -1 });
                else if (k === 'true') onSetProps({ trueColor: 0xffffff });
              }}
            >
              {color === MIXED && <option value={MIXED}>{t('office.cad.mixed')}</option>}
              <option value="layer">{t('office.cad.byLayer')}</option>
              <option value="block">{t('office.cad.byBlock')}</option>
              <option value="aci">{t('office.cad.aciColor')}</option>
              <option value="true">{t('office.cad.trueColor')}</option>
            </select>
          </label>
          {colorKind === 'aci' && (
            <label className="cad-field">
              <span>{t('office.cad.aciIndex')}</span>
              <AciInput
                value={Number(aci) || 7}
                disabled={!can}
                onCommit={(n) => onSetProps({ color: n, trueColor: -1 })}
              />
            </label>
          )}
          {colorKind === 'true' && (
            <label className="cad-field">
              <span>{t('office.cad.trueColor')}</span>
              <input
                type="color"
                disabled={!can}
                value={'#' + color.slice(5)}
                aria-label={t('office.cad.trueColor')}
                onChange={(e) =>
                  onSetProps({ trueColor: parseInt(e.target.value.slice(1), 16), color: 256 })
                }
              />
            </label>
          )}
          <label className="cad-field">
            <span>{t('office.cad.linetype')}</span>
            <select
              value={typeValue}
              disabled={!can}
              onChange={(e) => e.target.value !== MIXED && onSetProps({ linetype: e.target.value })}
            >
              {typeValue === MIXED && <option value={MIXED}>{t('office.cad.mixed')}</option>}
              {[
                ...new Set([
                  'BYLAYER',
                  'BYBLOCK',
                  ...linetypes,
                  ...editable.map((i) => i.linetype),
                ]),
              ].map((lt) => (
                <option key={lt} value={lt}>
                  {lt === 'BYLAYER'
                    ? t('office.cad.byLayer')
                    : lt === 'BYBLOCK'
                      ? t('office.cad.byBlock')
                      : lt}
                </option>
              ))}
            </select>
          </label>
          <label className="cad-field">
            <span>{t('office.cad.lineweight')}</span>
            <select
              value={weightValue}
              disabled={!can}
              onChange={(e) =>
                e.target.value !== MIXED && onSetProps({ lineweight: Number(e.target.value) })
              }
            >
              {weightValue === MIXED && <option value={MIXED}>{t('office.cad.mixed')}</option>}
              {[...new Set([-1, -2, -3, ...LINEWEIGHTS, ...editable.map((i) => i.lineweight)])].map(
                (w) => (
                  <option key={w} value={w}>
                    {weightName(t, w)}
                  </option>
                ),
              )}
            </select>
          </label>
        </div>
      )}
    </aside>
  );
}
