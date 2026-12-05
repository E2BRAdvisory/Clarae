// The drop-down of an auto filter button (ADR-0080): a search box, the list of the values of the column
// with a check box each, select all, the sort of the range by that column, the conditions dialog and
// clearing the column. A criterion the engine cannot evaluate (top 10, colour, dates) is shown as such
// and cannot be edited, only cleared. OK sends one filter command; the view applies it as one step.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import type { SheetModel } from '../app/api';
import { errorMessage } from '../util/errors';
import { clearFilterOp, criterionFromChecks, filterOp, filterSortOp } from './data';

type Op = SheetModel.Op;

/** Entries mounted at once; a longer list is narrowed with the search box. */
const SHOWN = 500;

export function FilterMenu({
  sid,
  sheet,
  filter,
  col,
  columnLabel,
  x,
  y,
  readOnly,
  onApply,
  onConditions,
  onClose,
}: {
  sid: string;
  sheet: string;
  filter: SheetModel.FilterInfo;
  col: number;
  columnLabel: string;
  x: number;
  y: number;
  readOnly: boolean;
  /** Sends the commands as one step; resolves when the engine has answered (the view shows an error). */
  onApply: (ops: Op[]) => Promise<void>;
  onConditions: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const criterion = filter.columns?.find((c) => c.col === col);
  const unsupported = !!criterion?.unsupported;
  const [values, setValues] = useState<SheetModel.FilterValue[] | null>(null);
  const [truncated, setTruncated] = useState(false);
  const [problem, setProblem] = useState('');
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const [blank, setBlank] = useState(false);
  const [query, setQuery] = useState('');
  const [pos, setPos] = useState({ x, y });
  const root = useRef<HTMLDivElement>(null);
  const all = useRef<HTMLInputElement>(null);

  useEffect(() => {
    // the list of a criterion the engine cannot evaluate is not offered
    if (unsupported) return;
    let live = true;
    api.sheet
      .filterValues(sid, sheet, col)
      .then((l) => {
        if (!live) return;
        const list = l.values ?? [];
        setValues(list);
        setTruncated(!!l.truncated);
        setChecked(new Set(list.filter((v) => !v.blank && v.checked).map((v) => v.text)));
        setBlank(list.some((v) => v.blank && v.checked));
      })
      .catch((e: unknown) => live && setProblem(errorMessage(e)));
    return () => {
      live = false;
    };
  }, [sid, sheet, col, unsupported]);

  // kept inside the window, and closed by a press outside
  useEffect(() => {
    const el = root.current;
    if (el) {
      const r = el.getBoundingClientRect();
      setPos({
        x: Math.max(4, Math.min(x, window.innerWidth - r.width - 4)),
        y: Math.max(4, Math.min(y, window.innerHeight - r.height - 4)),
      });
    }
    // the press that opened the menu is still travelling up to the document when this is set up: only
    // a press that began after the menu exists closes it
    const born = performance.now();
    const away = (e: MouseEvent): void => {
      if (e.timeStamp <= born) return;
      if (root.current && !root.current.contains(e.target as Node)) onClose();
    };
    document.addEventListener('mousedown', away);
    return () => document.removeEventListener('mousedown', away);
  }, [x, y, onClose, values]);

  const needle = query.trim().toLowerCase();
  const matching = useMemo(
    () => (values ?? []).filter((v) => needle === '' || v.text.toLowerCase().includes(needle)),
    [values, needle],
  );
  const shown = matching.slice(0, SHOWN);
  const isChecked = (v: SheetModel.FilterValue): boolean => (v.blank ? blank : checked.has(v.text));
  const nChecked = matching.filter(isChecked).length;
  useEffect(() => {
    if (all.current) all.current.indeterminate = nChecked > 0 && nChecked < matching.length;
  }, [nChecked, matching.length]);

  const toggle = (v: SheetModel.FilterValue): void => {
    if (v.blank) setBlank((b) => !b);
    else
      setChecked((s) => {
        const n = new Set(s);
        if (n.has(v.text)) n.delete(v.text);
        else n.add(v.text);
        return n;
      });
  };
  const toggleAll = (on: boolean): void => {
    setChecked((s) => {
      const n = new Set(s);
      for (const v of matching) {
        if (v.blank) continue;
        if (on) n.add(v.text);
        else n.delete(v.text);
      }
      return n;
    });
    if (matching.some((v) => v.blank)) setBlank(on);
  };

  const send = (ops: Op[]): void => {
    void onApply(ops).then(onClose, () => onClose());
  };
  const ok = (): void => {
    if (!values) return;
    send([filterOp(sheet, undefined, [criterionFromChecks(col, values, checked, blank)])]);
  };

  const keys = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    } else if (
      e.key === 'Enter' &&
      e.target instanceof HTMLInputElement &&
      e.target.type === 'search'
    ) {
      e.preventDefault();
      ok();
    }
  };

  return (
    <div
      ref={root}
      className="sheet-filter-menu"
      role="dialog"
      aria-label={t('office.sheet.filter.menu', { column: columnLabel })}
      data-testid="sheet-filter-menu"
      style={{ left: pos.x, top: pos.y }}
      onKeyDown={keys}
    >
      <div className="sheet-filter-sort">
        <button
          type="button"
          disabled={readOnly}
          onClick={() => send([filterSortOp(sheet, filter, col, false)])}
        >
          {t('office.sheet.sortAsc')}
        </button>
        <button
          type="button"
          disabled={readOnly}
          onClick={() => send([filterSortOp(sheet, filter, col, true)])}
        >
          {t('office.sheet.sortDesc')}
        </button>
      </div>
      {unsupported ? (
        <p className="muted" role="status">
          {t('office.sheet.filter.unsupported')}
        </p>
      ) : (
        <>
          <input
            type="search"
            autoFocus
            aria-label={t('office.sheet.filter.search')}
            placeholder={t('office.sheet.filter.search')}
            spellCheck={false}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          {problem !== '' && (
            <p className="sheet-error" role="alert">
              {problem}
            </p>
          )}
          {values === null && problem === '' && <p className="muted">{t('office.loading')}</p>}
          {values !== null && (
            <ul className="sheet-filter-values" aria-label={t('office.sheet.filter.values')}>
              <li>
                <label className="sheet-check">
                  <input
                    ref={all}
                    type="checkbox"
                    checked={matching.length > 0 && nChecked === matching.length}
                    disabled={matching.length === 0 || readOnly || truncated}
                    onChange={(e) => toggleAll(e.target.checked)}
                  />
                  <span>{t('office.sheet.filter.selectAll')}</span>
                </label>
              </li>
              {shown.map((v) => (
                <li key={v.blank ? '#blank' : 'v:' + v.text}>
                  <label className="sheet-check">
                    <input
                      type="checkbox"
                      checked={isChecked(v)}
                      disabled={readOnly || truncated}
                      onChange={() => toggle(v)}
                    />
                    <span>{v.blank ? t('office.sheet.filter.blanks') : v.text}</span>
                    <span className="muted sheet-filter-count">{v.count}</span>
                  </label>
                </li>
              ))}
              {matching.length === 0 && <li className="muted">{t('dialog.nothing')}</li>}
              {matching.length > shown.length && (
                <li className="muted">
                  {t('dialog.more', { count: matching.length - shown.length })}
                </li>
              )}
            </ul>
          )}
          {truncated && <p className="muted">{t('office.sheet.filter.truncated')}</p>}
        </>
      )}
      <div className="sheet-filter-more">
        {!unsupported && (
          <button type="button" disabled={readOnly} onClick={onConditions}>
            {t('office.sheet.filter.byCondition')}
          </button>
        )}
        <button
          type="button"
          disabled={readOnly || !criterion?.active}
          onClick={() => send([clearFilterOp(sheet, [col])])}
        >
          {t('office.sheet.filter.clearColumn')}
        </button>
      </div>
      <div className="actions">
        <button type="button" onClick={onClose}>
          {t('common.cancel')}
        </button>
        {!unsupported && (
          <button
            type="button"
            className="primary"
            disabled={readOnly || values === null || truncated}
            onClick={ok}
          >
            {t('common.ok')}
          </button>
        )}
      </div>
    </div>
  );
}
