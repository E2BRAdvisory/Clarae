// "Insert pivot table" (ADR-0082): where the data are (the selection, or any range of the workbook), where the
// table goes (a new sheet, or a cell of one that exists) and the first fields: what the rows are, optionally
// what the columns are, and what is summed. The Fields pane then changes any of them.
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SheetDialog } from './SheetDialogs';
import { PIVOT_FUNCTIONS } from './objects';
import { parseRef } from './model';

export interface PivotHeader {
  /** The names of the fields: the first row of the source. */
  names: string[];
  /** The field to put in the rows and the one to sum, by default. */
  row: number;
  value: number;
  /** Why the source cannot be read, '' when it can. */
  error: string;
}

export interface NewPivot {
  source: string;
  dest: { kind: 'new' } | { kind: 'cell'; sheet: string; row: number; col: number };
  row: number;
  col: number | null;
  value: number;
  fn: string;
}

export function InsertPivotDialog({
  source: initialSource,
  sheets,
  active,
  read,
  onApply,
  onClose,
}: {
  source: string;
  sheets: readonly string[];
  active: string;
  /** Reads the field names of a source range. */
  read: (source: string) => Promise<PivotHeader>;
  onApply: (p: NewPivot) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [source, setSource] = useState(initialSource);
  const [head, setHead] = useState<PivotHeader | null>(null);
  const [row, setRow] = useState(0);
  const [col, setCol] = useState(-1);
  const [value, setValue] = useState(0);
  const [fn, setFn] = useState('sum');
  const [where, setWhere] = useState<'new' | 'cell'>('new');
  const [sheet, setSheet] = useState(active);
  const [cell, setCell] = useState('A1');

  // the fields of the source are read when it is set; the choices follow what is read
  useEffect(() => {
    let live = true;
    const id = setTimeout(() => {
      void read(source).then((h) => {
        if (!live) return;
        setHead(h);
        setRow(h.row);
        setValue(h.value);
        setCol(-1);
      });
    }, 150);
    return () => {
      live = false;
      clearTimeout(id);
    };
  }, [source, read]);

  const names = head?.names ?? [];
  const at = parseRef(cell.trim());
  const ok = !!head && head.error === '' && names.length > 0 && (where === 'new' || at !== null);
  return (
    <SheetDialog
      title={t('commands.sheet_pivot_insert')}
      onClose={onClose}
      onSubmit={() =>
        onApply({
          source: source.trim(),
          dest:
            where === 'new'
              ? { kind: 'new' }
              : { kind: 'cell', sheet, row: at?.r ?? 0, col: at?.c ?? 0 },
          row,
          col: col < 0 ? null : col,
          value,
          fn,
        })
      }
      okLabel={t('office.pivot.insert')}
      okDisabled={!ok}
      testId="sheet-pivot-dialog"
    >
      <label className="sheet-field">
        <span>{t('office.pivot.sourceLabel')}</span>
        <input
          type="text"
          value={source}
          spellCheck={false}
          data-testid="sheet-pivot-source"
          onChange={(e) => setSource(e.target.value)}
        />
      </label>
      {head?.error && (
        <p className="sheet-pane-note" role="alert">
          {head.error}
        </p>
      )}
      <fieldset className="sheet-pivot-dest">
        <legend>{t('office.pivot.destination')}</legend>
        <label className="sheet-check">
          <input
            type="radio"
            name="pivot-dest"
            checked={where === 'new'}
            onChange={() => setWhere('new')}
          />
          <span>{t('office.pivot.newSheet')}</span>
        </label>
        <label className="sheet-check">
          <input
            type="radio"
            name="pivot-dest"
            checked={where === 'cell'}
            onChange={() => setWhere('cell')}
          />
          <span>{t('office.pivot.existingSheet')}</span>
        </label>
        {where === 'cell' && (
          <>
            <label className="sheet-field">
              <span>{t('office.pivot.sheet')}</span>
              <select value={sheet} onChange={(e) => setSheet(e.target.value)}>
                {sheets.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
            </label>
            <label className="sheet-field">
              <span>{t('office.pivot.cell')}</span>
              <input
                type="text"
                value={cell}
                spellCheck={false}
                aria-invalid={at === null}
                onChange={(e) => setCell(e.target.value)}
              />
            </label>
          </>
        )}
      </fieldset>
      <label className="sheet-field">
        <span>{t('office.pivot.zones.rows')}</span>
        <select
          value={row}
          onChange={(e) => setRow(Number(e.target.value))}
          data-testid="sheet-pivot-row"
        >
          {names.map((n, i) => (
            <option key={i} value={i}>
              {n}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.pivot.zones.cols')}</span>
        <select value={col} onChange={(e) => setCol(Number(e.target.value))}>
          <option value={-1}>{t('office.pivot.none')}</option>
          {names.map((n, i) => (
            <option key={i} value={i} disabled={i === row}>
              {n}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.pivot.zones.data')}</span>
        <select
          value={value}
          onChange={(e) => setValue(Number(e.target.value))}
          data-testid="sheet-pivot-value"
        >
          {names.map((n, i) => (
            <option key={i} value={i}>
              {n}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.pivot.function')}</span>
        <select value={fn} onChange={(e) => setFn(e.target.value)}>
          {PIVOT_FUNCTIONS.map((f) => (
            <option key={f} value={f}>
              {t(`office.pivot.fns.${f}`)}
            </option>
          ))}
        </select>
      </label>
    </SheetDialog>
  );
}
