// The data validation dialog (ADR-0080, second wave): what a cell accepts (type, operator, bounds, list),
// the message shown when the cell is selected and the alert shown when a value is refused (stop,
// warning or information). It gathers the choices into a draft (validation.ts); the view sends them.
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SheetDialog } from './SheetDialogs';
import {
  ERROR_STYLES,
  VALIDATION_OPERATORS,
  VALIDATION_TYPES,
  draftOf,
  draftProblem,
  twoBounds,
  type Validation,
  type ValidationDraft,
} from './validation';

type Tab = 'settings' | 'input' | 'error';
const TABS: readonly Tab[] = ['settings', 'input', 'error'];

export function ValidationDialog({
  initial,
  rangeLabel,
  hasRule,
  onApply,
  onClear,
  onClose,
}: {
  /** The rule of the cell in front, when it has one. */
  initial: Validation | undefined;
  /** The cells the rule is applied to, as text. */
  rangeLabel: string;
  hasRule: boolean;
  onApply: (d: ValidationDraft) => void;
  onClear: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [d, setD] = useState<ValidationDraft>(() => draftOf(initial));
  const [tab, setTab] = useState<Tab>('settings');
  const ids = useId();
  const set = (p: Partial<ValidationDraft>): void => setD((x) => ({ ...x, ...p }));
  const problem = draftProblem(d);
  const numeric = d.type !== 'none' && d.type !== 'list' && d.type !== 'custom';

  return (
    <SheetDialog
      title={t('commands.sheet_validation')}
      onClose={onClose}
      onSubmit={() => onApply(d)}
      okDisabled={problem !== ''}
      testId="sheet-validation-dialog"
      extraActions={
        <button type="button" disabled={!hasRule} onClick={onClear}>
          {t('office.sheet.validation.clear')}
        </button>
      }
    >
      <p className="muted">{t('office.sheet.validation.appliesTo', { range: rangeLabel })}</p>
      <div role="tablist" className="sheet-dialog-tabs" aria-label={t('commands.sheet_validation')}>
        {TABS.map((id) => (
          <button
            key={id}
            id={ids + id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            aria-controls={ids + 'panel'}
            tabIndex={tab === id ? 0 : -1}
            className={'sheet-tab' + (tab === id ? ' active' : '')}
            onClick={() => setTab(id)}
            onKeyDown={(e) => {
              const at = TABS.indexOf(id);
              const next =
                e.key === 'ArrowRight'
                  ? TABS[(at + 1) % TABS.length]
                  : e.key === 'ArrowLeft'
                    ? TABS[(at + TABS.length - 1) % TABS.length]
                    : undefined;
              if (next) {
                e.preventDefault();
                setTab(next);
                document.getElementById(ids + next)?.focus();
              }
            }}
          >
            {t(`office.sheet.validation.tabs.${id}`)}
          </button>
        ))}
      </div>
      <div
        role="tabpanel"
        id={ids + 'panel'}
        aria-labelledby={ids + tab}
        className="sheet-dialog-panel"
      >
        {tab === 'settings' && (
          <>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.allow')}</span>
              <select
                value={d.type}
                onChange={(e) => set({ type: e.target.value as ValidationDraft['type'] })}
              >
                {VALIDATION_TYPES.map((v) => (
                  <option key={v} value={v}>
                    {t(`office.sheet.validation.types.${v}`)}
                  </option>
                ))}
              </select>
            </label>
            {numeric && (
              <>
                <label className="sheet-field">
                  <span>{t('office.sheet.validation.data')}</span>
                  <select value={d.operator} onChange={(e) => set({ operator: e.target.value })}>
                    {VALIDATION_OPERATORS.map((o) => (
                      <option key={o} value={o}>
                        {t(`office.sheet.validation.operators.${o}`)}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="sheet-field">
                  <span>
                    {twoBounds(d.operator)
                      ? t('office.sheet.validation.minimum')
                      : t('office.sheet.validation.value')}
                  </span>
                  <input
                    value={d.formula1}
                    spellCheck={false}
                    onChange={(e) => set({ formula1: e.target.value })}
                  />
                </label>
                {twoBounds(d.operator) && (
                  <label className="sheet-field">
                    <span>{t('office.sheet.validation.maximum')}</span>
                    <input
                      value={d.formula2}
                      spellCheck={false}
                      onChange={(e) => set({ formula2: e.target.value })}
                    />
                  </label>
                )}
              </>
            )}
            {d.type === 'list' && (
              <>
                <label className="sheet-field">
                  <span>{t('office.sheet.validation.source')}</span>
                  <input
                    value={d.source}
                    spellCheck={false}
                    onChange={(e) => set({ source: e.target.value })}
                  />
                </label>
                <p className="sheet-hint muted">{t('office.sheet.validation.sourceHint')}</p>
                <label className="sheet-check">
                  <input
                    type="checkbox"
                    checked={d.dropdown}
                    onChange={(e) => set({ dropdown: e.target.checked })}
                  />
                  <span>{t('office.sheet.validation.dropdown')}</span>
                </label>
              </>
            )}
            {d.type === 'custom' && (
              <label className="sheet-field">
                <span>{t('office.sheet.validation.rule')}</span>
                <input
                  className="sheet-code"
                  value={d.formula1}
                  spellCheck={false}
                  onChange={(e) => set({ formula1: e.target.value })}
                />
              </label>
            )}
            {(d.type === 'date' || d.type === 'time') && (
              <p className="sheet-hint muted">{t('office.sheet.validation.dateHint')}</p>
            )}
            {d.type !== 'none' && (
              <label className="sheet-check">
                <input
                  type="checkbox"
                  checked={d.ignoreBlank}
                  onChange={(e) => set({ ignoreBlank: e.target.checked })}
                />
                <span>{t('office.sheet.validation.ignoreBlank')}</span>
              </label>
            )}
            {problem !== '' && (
              <p className="sheet-hint muted" role="status">
                {t(`office.sheet.validation.problem.${problem}`)}
              </p>
            )}
          </>
        )}
        {tab === 'input' && (
          <>
            <label className="sheet-check">
              <input
                type="checkbox"
                checked={d.showInput}
                onChange={(e) => set({ showInput: e.target.checked })}
              />
              <span>{t('office.sheet.validation.showInput')}</span>
            </label>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.title')}</span>
              <input
                value={d.inputTitle}
                maxLength={32}
                disabled={!d.showInput}
                onChange={(e) => set({ inputTitle: e.target.value })}
              />
            </label>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.message')}</span>
              <textarea
                rows={4}
                maxLength={255}
                value={d.inputMessage}
                disabled={!d.showInput}
                onChange={(e) => set({ inputMessage: e.target.value })}
              />
            </label>
          </>
        )}
        {tab === 'error' && (
          <>
            <label className="sheet-check">
              <input
                type="checkbox"
                checked={d.showError}
                onChange={(e) => set({ showError: e.target.checked })}
              />
              <span>{t('office.sheet.validation.showError')}</span>
            </label>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.style')}</span>
              <select
                value={d.errorStyle}
                disabled={!d.showError}
                onChange={(e) =>
                  set({ errorStyle: e.target.value as ValidationDraft['errorStyle'] })
                }
              >
                {ERROR_STYLES.map((s) => (
                  <option key={s} value={s}>
                    {t(`office.sheet.validation.styles.${s}`)}
                  </option>
                ))}
              </select>
            </label>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.title')}</span>
              <input
                value={d.errorTitle}
                maxLength={32}
                disabled={!d.showError}
                onChange={(e) => set({ errorTitle: e.target.value })}
              />
            </label>
            <label className="sheet-field">
              <span>{t('office.sheet.validation.message')}</span>
              <textarea
                rows={4}
                maxLength={255}
                value={d.errorMessage}
                disabled={!d.showError}
                onChange={(e) => set({ errorMessage: e.target.value })}
              />
            </label>
          </>
        )}
      </div>
    </SheetDialog>
  );
}
