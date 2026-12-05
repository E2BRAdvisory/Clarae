// The name manager of the spreadsheet (ADR-0080, second wave): the list of the defined names with a filter,
// and the form that creates or changes one (name, scope, what it refers to, comment). A name may refer to
// a range, a constant or a formula, LAMBDA included (=LAMBDA(x,x*2) is then called as Name(3)). The view
// sends the commands and the engine has the last word: what it refuses is shown in the form.
import { useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog } from '@clarae/ui';
import { dialog } from '../ui/dialogs';
import {
  deleteNameOp,
  editNameOps,
  defineNameOp,
  filterNames,
  nameProblem,
  nameTarget,
  sortNames,
  type NameDraft,
  type NameInfo,
} from './names';
import type { SheetModel } from '../app/api';
import { SheetDialog } from './SheetDialogs';

type Op = SheetModel.Op;

/** Runs the commands as one step; the engine's refusal as text, null when it went through. */
export type TryRun = (ops: Op[]) => Promise<string | null>;

const CLASSES = {
  backdrop: 'modal-backdrop',
  dialog: 'modal dialog sheet-dialog sheet-names-dialog',
};
const key = (n: Pick<NameInfo, 'name' | 'scope'>): string => (n.scope ?? '') + ' | ' + n.name;

function NameForm({
  old,
  initial,
  sheets,
  onSubmit,
  onClose,
}: {
  /** The name being changed; null for a new one. */
  old: NameInfo | null;
  initial: NameDraft;
  sheets: readonly string[];
  onSubmit: (d: NameDraft) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [d, setD] = useState(initial);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const problem = nameProblem(d.name);
  const set = (p: Partial<NameDraft>): void => {
    setD((x) => ({ ...x, ...p }));
    setError('');
  };
  const submit = async (): Promise<void> => {
    if (busy) return;
    setBusy(true);
    const e = await onSubmit(d);
    setBusy(false);
    if (e) setError(e);
  };
  return (
    <SheetDialog
      title={old ? t('office.sheet.names.edit') : t('office.sheet.names.new')}
      onClose={onClose}
      onSubmit={() => void submit()}
      okDisabled={problem !== '' || d.formula.trim() === '' || busy}
      testId="sheet-name-form"
    >
      <label className="sheet-field">
        <span>{t('office.sheet.names.name')}</span>
        <input
          autoFocus
          value={d.name}
          spellCheck={false}
          aria-invalid={d.name !== '' && problem !== ''}
          onChange={(e) => set({ name: e.target.value })}
        />
      </label>
      {d.name !== '' && problem !== '' && (
        <p className="sheet-hint muted" role="status">
          {t(`office.sheet.names.problem.${problem}`)}
        </p>
      )}
      <label className="sheet-field">
        <span>{t('office.sheet.names.scope')}</span>
        <select value={d.scope} disabled={!!old} onChange={(e) => set({ scope: e.target.value })}>
          <option value="">{t('office.sheet.names.workbook')}</option>
          {sheets.map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </select>
      </label>
      <label className="sheet-field">
        <span>{t('office.sheet.names.refersTo')}</span>
        <input
          className="sheet-code"
          value={d.formula}
          spellCheck={false}
          onChange={(e) => set({ formula: e.target.value })}
        />
      </label>
      <p className="sheet-hint muted">{t('office.sheet.names.refersHint')}</p>
      <label className="sheet-field">
        <span>{t('office.sheet.names.comment')}</span>
        <input value={d.comment} onChange={(e) => set({ comment: e.target.value })} />
      </label>
      {error !== '' && (
        <p className="sheet-error" role="alert">
          {error}
        </p>
      )}
    </SheetDialog>
  );
}

export function NamesDialog({
  names,
  sheets,
  active,
  selectionRef,
  readOnly,
  startNew,
  tryRun,
  onGoto,
  onClose,
}: {
  names: readonly NameInfo[];
  sheets: readonly string[];
  active: string;
  /** What the selection refers to (`=Sheet1!$A$1`), the default of a new name. */
  selectionRef: string;
  readOnly: boolean;
  /** Opens with the form of a new name already in front. */
  startNew: boolean;
  tryRun: TryRun;
  onGoto: (n: NameInfo) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState('');
  const [picked, setPicked] = useState<string | null>(null);
  const [form, setForm] = useState<{ old: NameInfo | null } | null>(
    startNew ? { old: null } : null,
  );
  const [error, setError] = useState('');
  const listId = useId();
  const shown = useMemo(() => filterNames(sortNames(names, active), query), [names, active, query]);
  const current = shown.find((n) => key(n) === picked) ?? null;
  const canChange = !readOnly && !!current && !current.builtin;

  const remove = async (): Promise<void> => {
    if (!current || !canChange) return;
    const ok = await dialog.confirm(
      t('office.sheet.names.delete'),
      t('office.sheet.names.deleteConfirm', { name: current.name }),
      true,
    );
    if (!ok) return;
    const e = await tryRun([deleteNameOp(current)]);
    setError(e ?? '');
    setPicked(null);
  };

  return (
    <>
      <Dialog
        title={t('commands.sheet_names_manager')}
        onClose={onClose}
        classNames={CLASSES}
        closeOnBackdrop
      >
        <div data-testid="sheet-names-dialog">
          <div className="sheet-function-filters">
            <input
              autoFocus
              aria-label={t('office.sheet.names.filter')}
              placeholder={t('office.sheet.names.filter')}
              spellCheck={false}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <ul
            id={listId}
            role="listbox"
            aria-label={t('commands.sheet_names_manager')}
            className="pick-list sheet-names-list"
          >
            {shown.length === 0 && <li className="muted">{t('office.sheet.names.none')}</li>}
            {shown.map((n) => (
              <li
                key={key(n)}
                role="option"
                tabIndex={0}
                aria-selected={key(n) === picked}
                className={key(n) === picked ? 'active' : undefined}
                data-name={n.name}
                onClick={() => setPicked(key(n))}
                onDoubleClick={() => !readOnly && !n.builtin && setForm({ old: n })}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    setPicked(key(n));
                  }
                }}
              >
                <strong>{n.name}</strong>
                <span className="sheet-names-formula">{nameTarget(n)}</span>
                <span className="muted">{n.scope || t('office.sheet.names.workbook')}</span>
                {n.comment && <span className="muted">{n.comment}</span>}
                {n.kind === 'lambda' && <span className="muted">LAMBDA</span>}
                {n.kind === 'error' && (
                  <span className="sheet-error">{t('office.sheet.names.broken')}</span>
                )}
              </li>
            ))}
          </ul>
          {error !== '' && (
            <p className="sheet-error" role="alert">
              {error}
            </p>
          )}
          <div className="actions">
            <button type="button" disabled={readOnly} onClick={() => setForm({ old: null })}>
              {t('office.sheet.names.new')}
            </button>
            <button type="button" disabled={!canChange} onClick={() => setForm({ old: current })}>
              {t('office.sheet.names.edit')}
            </button>
            <button type="button" disabled={!canChange} onClick={() => void remove()}>
              {t('office.sheet.names.delete')}
            </button>
            <button type="button" disabled={!current} onClick={() => current && onGoto(current)}>
              {t('office.sheet.names.goto')}
            </button>
            <button type="button" className="primary" onClick={onClose}>
              {t('common.close')}
            </button>
          </div>
        </div>
      </Dialog>
      {form && (
        <NameForm
          old={form.old}
          initial={
            form.old
              ? {
                  name: form.old.name,
                  scope: form.old.scope ?? '',
                  formula: '=' + form.old.formula.replace(/^=/, ''),
                  comment: form.old.comment ?? '',
                }
              : { name: '', scope: '', formula: selectionRef, comment: '' }
          }
          sheets={sheets}
          onSubmit={async (d) => {
            const e = await tryRun(form.old ? editNameOps(form.old, d) : [defineNameOp(d)]);
            if (!e) {
              setForm(null);
              setError('');
            }
            return e;
          }}
          onClose={() => setForm(null)}
        />
      )}
    </>
  );
}
