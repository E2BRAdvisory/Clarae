// The Fields pane of a pivot table (ADR-0082): the four zones (filters, columns, rows, values) with the fields
// in them, the settings of each (the function and format of a value, the sort and the hidden items of a
// field, the item of a page filter), the totals, and the refresh. It is a form with selects and buttons, so
// it is all reachable by keyboard: a field goes to a zone from its own select, not by dragging. Every change is
// one setPivot command; the engine recomputes the table in the same step.
import { useTranslation } from 'react-i18next';
import type { PivotInfo, PivotOp } from '../app/sheetModel';
import { PaneFrame } from './ChartPane';
import {
  PIVOT_FUNCTIONS,
  PIVOT_ZONES,
  changeData,
  changePage,
  moveWithin,
  placeField,
  removeData,
  toggleItem,
  zoneOf,
  type PivotZone,
} from './objects';
import { useState } from 'react';

const ITEMS_MAX = 200;

function CommitText({
  label,
  value,
  disabled,
  onCommit,
}: {
  label: string;
  value: string;
  disabled: boolean;
  onCommit: (v: string) => void;
}) {
  const [v, setV] = useState(value);
  // what the engine says now replaces a draft the user has left
  const [seen, setSeen] = useState(value);
  if (seen !== value) {
    setSeen(value);
    setV(value);
  }
  const send = (): void => {
    if (v !== value) onCommit(v);
  };
  return (
    <label className="sheet-field">
      <span>{label}</span>
      <input
        type="text"
        value={v}
        disabled={disabled}
        spellCheck={false}
        onChange={(e) => setV(e.target.value)}
        onBlur={send}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            send();
          }
        }}
      />
    </label>
  );
}

export function PivotPane({
  pivot: p,
  readOnly,
  apply,
  onRefresh,
  onRefreshAll,
  onDelete,
  onClose,
}: {
  pivot: PivotInfo;
  readOnly: boolean;
  apply: (change: PivotOp) => void;
  onRefresh: () => void;
  onRefreshAll: () => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const locked = readOnly || !!p.readOnlyReason;
  const nameOf = (f: number): string => p.fields[f]?.name ?? '#' + (f + 1);
  const move = (zone: PivotZone, i: number, d: -1 | 1): void => {
    const op = moveWithin(p, zone, i, d);
    if (op) apply(op);
  };
  const rowButtons = (zone: PivotZone, i: number, n: number, label: string, remove: () => void) => (
    <span className="sheet-zone-buttons">
      <button
        type="button"
        className="icon-button"
        aria-label={t('office.pivot.up', { name: label })}
        disabled={locked || i === 0}
        onClick={() => move(zone, i, -1)}
      >
        <span aria-hidden="true">↑</span>
      </button>
      <button
        type="button"
        className="icon-button"
        aria-label={t('office.pivot.down', { name: label })}
        disabled={locked || i === n - 1}
        onClick={() => move(zone, i, 1)}
      >
        <span aria-hidden="true">↓</span>
      </button>
      <button
        type="button"
        className="icon-button"
        aria-label={t('office.pivot.remove', { name: label })}
        disabled={locked || (zone === 'data' && n < 2)}
        onClick={remove}
      >
        <span aria-hidden="true">×</span>
      </button>
    </span>
  );

  const fieldSettings = (f: number) => {
    const info = p.fields[f];
    if (!info) return null;
    return (
      <details className="sheet-field-settings">
        <summary>{t('office.pivot.fieldSettings')}</summary>
        <label className="sheet-field">
          <span>{t('office.pivot.sort')}</span>
          <select
            disabled={locked}
            value={info.sort ?? ''}
            onChange={(e) => apply({ fields: [{ field: f, sort: e.target.value }] })}
          >
            <option value="asc">{t('office.pivot.sorts.asc')}</option>
            <option value="desc">{t('office.pivot.sorts.desc')}</option>
            <option value="">{t('office.pivot.sorts.source')}</option>
          </select>
        </label>
        <label className="sheet-check">
          <input
            type="checkbox"
            disabled={locked}
            checked={info.subtotals}
            onChange={(e) => apply({ fields: [{ field: f, subtotals: e.target.checked }] })}
          />
          <span>{t('office.pivot.subtotals')}</span>
        </label>
        <fieldset className="sheet-items">
          <legend>{t('office.pivot.items')}</legend>
          {(info.items ?? []).slice(0, ITEMS_MAX).map((item) => (
            <label key={item} className="sheet-check">
              <input
                type="checkbox"
                disabled={locked}
                checked={!(info.hidden ?? []).includes(item)}
                onChange={(e) => apply(toggleItem(p, f, item, e.target.checked))}
              />
              <span>{item === '' ? t('office.pivot.blank') : item}</span>
            </label>
          ))}
          {(info.items?.length ?? 0) > ITEMS_MAX && (
            <p className="muted">{t('office.pivot.itemsTruncated', { count: ITEMS_MAX })}</p>
          )}
        </fieldset>
      </details>
    );
  };

  return (
    <PaneFrame title={t('office.pivot.paneTitle')} onClose={onClose} testId="sheet-pivot-pane">
      {p.readOnlyReason && (
        <p className="sheet-pane-note" role="status" data-testid="sheet-pivot-reason">
          {t('office.pivot.readOnly', { reason: p.readOnlyReason })}
        </p>
      )}
      {p.stale && !p.readOnlyReason && (
        <p className="sheet-pane-note stale" role="status" data-testid="sheet-pivot-stale">
          <span>{t('office.pivot.stale')}</span>{' '}
          <button type="button" disabled={readOnly} onClick={onRefresh}>
            {t('commands.sheet_pivot_refresh')}
          </button>
        </p>
      )}
      <CommitText
        label={t('office.pivot.name')}
        value={p.name}
        disabled={locked}
        onCommit={(v) => v.trim() !== '' && apply({ name: v.trim() })}
      />
      <p className="muted sheet-pivot-source">
        {t('office.pivot.source', { source: `${p.source.sheet}!${p.source.ref}` })}
      </p>

      {PIVOT_ZONES.map((zone) => {
        const entries: { key: string; field: number; i: number }[] =
          zone === 'pages'
            ? p.pages.map((x, i) => ({ key: 'p' + x.field, field: x.field, i }))
            : zone === 'cols'
              ? p.cols.map((f, i) => ({ key: 'c' + f, field: f, i }))
              : zone === 'rows'
                ? p.rows.map((f, i) => ({ key: 'r' + f, field: f, i }))
                : p.data.map((d, i) => ({ key: 'd' + d.field + '_' + i, field: d.field, i }));
        return (
          <section
            key={zone}
            className="sheet-zone"
            aria-label={t(`office.pivot.zones.${zone}`)}
            data-testid={'sheet-pivot-zone-' + zone}
          >
            <h3 className="sheet-pane-sub">{t(`office.pivot.zones.${zone}`)}</h3>
            {entries.length === 0 && <p className="muted">{t('office.pivot.zoneEmpty')}</p>}
            <ul>
              {entries.map(({ key, field, i }) => (
                <li key={key} className="sheet-zone-item">
                  <div className="sheet-zone-line">
                    <span className="sheet-zone-name">
                      {zone === 'data' ? (p.data[i]?.name ?? nameOf(field)) : nameOf(field)}
                    </span>
                    {rowButtons(zone, i, entries.length, nameOf(field), () =>
                      apply(zone === 'data' ? removeData(p, i) : placeField(p, field, null)),
                    )}
                  </div>
                  {zone === 'pages' && (
                    <label className="sheet-field">
                      <span>{t('office.pivot.pageItem')}</span>
                      <select
                        disabled={locked}
                        value={p.pages[i]?.item ?? ''}
                        onChange={(e) =>
                          apply(
                            changePage(
                              p,
                              field,
                              e.target.value === '' ? undefined : e.target.value,
                            ),
                          )
                        }
                      >
                        <option value="">{t('office.pivot.all')}</option>
                        {(p.fields[field]?.items ?? []).slice(0, ITEMS_MAX).map((item) => (
                          <option key={item} value={item}>
                            {item === '' ? t('office.pivot.blank') : item}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {(zone === 'rows' || zone === 'cols') && fieldSettings(field)}
                  {zone === 'data' && p.data[i] && (
                    <>
                      <label className="sheet-field">
                        <span>{t('office.pivot.function')}</span>
                        <select
                          disabled={locked}
                          value={p.data[i].fn}
                          data-testid="sheet-pivot-fn"
                          onChange={(e) =>
                            apply(changeData(p, i, { fn: e.target.value, name: '' }))
                          }
                        >
                          {PIVOT_FUNCTIONS.map((fn) => (
                            <option key={fn} value={fn}>
                              {t(`office.pivot.fns.${fn}`)}
                            </option>
                          ))}
                        </select>
                      </label>
                      <CommitText
                        label={t('office.pivot.valueName')}
                        value={p.data[i].name}
                        disabled={locked}
                        onCommit={(v) => apply(changeData(p, i, { name: v }))}
                      />
                      <CommitText
                        label={t('office.pivot.numFmt')}
                        value={p.data[i].numFmt ?? ''}
                        disabled={locked}
                        onCommit={(v) => apply(changeData(p, i, { numFmt: v }))}
                      />
                    </>
                  )}
                </li>
              ))}
            </ul>
          </section>
        );
      })}

      <h3 className="sheet-pane-sub">{t('office.pivot.fields')}</h3>
      <ul className="sheet-pivot-fields" aria-label={t('office.pivot.fields')}>
        {p.fields.map((f, i) => (
          <li key={i} className="sheet-pivot-field">
            <span className="sheet-zone-name">{f.name}</span>
            <select
              aria-label={t('office.pivot.placeIn', { name: f.name })}
              disabled={locked}
              value={zoneOf(p, i) ?? ''}
              data-testid={'sheet-pivot-place-' + i}
              onChange={(e) => {
                const to = e.target.value as PivotZone | '';
                apply(placeField(p, i, to === '' ? null : to));
              }}
            >
              <option value="">{t('office.pivot.notUsed')}</option>
              {PIVOT_ZONES.map((z) => (
                <option key={z} value={z}>
                  {z === 'data' ? t('office.pivot.addToValues') : t(`office.pivot.zones.${z}`)}
                </option>
              ))}
            </select>
          </li>
        ))}
      </ul>

      <label className="sheet-check">
        <input
          type="checkbox"
          disabled={locked}
          checked={p.rowGrandTotals}
          onChange={(e) => apply({ rowGrandTotals: e.target.checked })}
        />
        <span>{t('office.pivot.totalsRows')}</span>
      </label>
      <label className="sheet-check">
        <input
          type="checkbox"
          disabled={locked}
          checked={p.colGrandTotals}
          onChange={(e) => apply({ colGrandTotals: e.target.checked })}
        />
        <span>{t('office.pivot.totalsCols')}</span>
      </label>
      <div className="sheet-pane-actions">
        <button
          type="button"
          disabled={locked}
          onClick={onRefresh}
          data-testid="sheet-pivot-refresh"
        >
          {t('commands.sheet_pivot_refresh')}
        </button>
        <button type="button" disabled={readOnly} onClick={onRefreshAll}>
          {t('commands.sheet_pivot_refresh_all')}
        </button>
        <button type="button" className="danger" disabled={locked} onClick={onDelete}>
          {t('commands.sheet_pivot_delete')}
        </button>
      </div>
    </PaneFrame>
  );
}
