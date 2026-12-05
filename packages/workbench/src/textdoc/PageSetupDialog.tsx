// The dialog "Page setup" (ADR-0083): paper, orientation, margins, columns, how the section starts and the page numbering of
// the section the cursor is in. It gathers choices and gives back the edit of the section (layout/pageSetup.ts); the editor
// applies it. A section that is not the last one can also have its break taken away.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { DocDialog, field } from './TextDocDialogs';
import { NUMBER_FORMATS, PAPERS, formOf, patchOf, type PageSetupForm } from './layout/pageSetup';
import type { SectionInfo, SectionPatch } from './layout/sections';
import { BREAK_TYPES, type BreakType } from './layout/types';

interface Props {
  info: SectionInfo;
  /** Where the section is: "2 of 3". */
  position: { index: number; count: number };
  onApply: (patch: SectionPatch) => void;
  /** Takes the break that ends the section away (not for the last one). */
  onRemoveBreak: (() => void) | null;
  onClose: () => void;
}

export function PageSetupDialog({ info, position, onApply, onRemoveBreak, onClose }: Props) {
  const { t } = useTranslation();
  const [form, setForm] = useState<PageSetupForm>(() => formOf(info));
  const [problem, setProblem] = useState('');
  const set = <K extends keyof PageSetupForm>(k: K, v: PageSetupForm[K]): void => {
    setProblem('');
    setForm((f) => ({ ...f, [k]: v }));
  };
  const text = (
    k: 'top' | 'right' | 'bottom' | 'left' | 'width' | 'height' | 'colSpace',
    label: string,
  ) =>
    field(
      label,
      <input
        type="number"
        inputMode="decimal"
        step="0.1"
        min="0"
        aria-label={label}
        value={form[k]}
        onChange={(e) => set(k, e.target.value)}
      />,
    );
  return (
    <DocDialog
      title={t('office.textdoc.page.title', { n: position.index + 1, count: position.count })}
      testId="textdoc-page-setup"
      onClose={onClose}
      onSubmit={() => {
        const r = patchOf(info, form);
        if ('problem' in r) return setProblem(t(`office.textdoc.page.problem.${r.problem}`));
        onApply(r.patch);
      }}
    >
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.page.paper')}</legend>
        {field(
          t('office.textdoc.page.size'),
          <select
            aria-label={t('office.textdoc.page.size')}
            value={form.paper}
            onChange={(e) => set('paper', e.target.value)}
          >
            {PAPERS.map((p) => (
              <option key={p.id} value={p.id}>
                {t(`office.textdoc.page.papers.${p.id}`)}
              </option>
            ))}
            <option value="custom">{t('office.textdoc.page.papers.custom')}</option>
          </select>,
        )}
        {form.paper === 'custom' && (
          <>
            {text('width', t('office.textdoc.page.width'))}
            {text('height', t('office.textdoc.page.height'))}
          </>
        )}
        {field(
          t('office.textdoc.page.orientation'),
          <select
            aria-label={t('office.textdoc.page.orientation')}
            value={form.landscape ? 'landscape' : 'portrait'}
            onChange={(e) => set('landscape', e.target.value === 'landscape')}
          >
            <option value="portrait">{t('office.textdoc.page.portrait')}</option>
            <option value="landscape">{t('office.textdoc.page.landscape')}</option>
          </select>,
        )}
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.page.margins')}</legend>
        {text('top', t('office.textdoc.page.top'))}
        {text('bottom', t('office.textdoc.page.bottom'))}
        {text('left', t('office.textdoc.page.left'))}
        {text('right', t('office.textdoc.page.right'))}
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.page.columns')}</legend>
        {field(
          t('office.textdoc.page.columnCount'),
          <input
            type="number"
            min="1"
            max="12"
            step="1"
            aria-label={t('office.textdoc.page.columnCount')}
            value={form.columns}
            onChange={(e) => set('columns', e.target.value)}
          />,
        )}
        {text('colSpace', t('office.textdoc.page.columnSpace'))}
        <label className="td-check">
          <input
            type="checkbox"
            checked={form.colSep}
            onChange={(e) => set('colSep', e.target.checked)}
          />
          {t('office.textdoc.page.columnLine')}
        </label>
        <p className="muted td-hint-note">{t('office.textdoc.page.columnsHint')}</p>
      </fieldset>
      <fieldset className="td-fieldset">
        <legend>{t('office.textdoc.page.section')}</legend>
        {field(
          t('office.textdoc.page.starts'),
          <select
            aria-label={t('office.textdoc.page.starts')}
            value={form.type}
            onChange={(e) => set('type', e.target.value as BreakType)}
          >
            {BREAK_TYPES.map((b) => (
              <option key={b} value={b}>
                {t(`office.textdoc.page.types.${b}`)}
              </option>
            ))}
          </select>,
        )}
        <label className="td-check">
          <input
            type="checkbox"
            checked={form.restart}
            onChange={(e) => set('restart', e.target.checked)}
          />
          {t('office.textdoc.page.restart')}
        </label>
        {form.restart &&
          field(
            t('office.textdoc.page.startAt'),
            <input
              type="number"
              min="0"
              step="1"
              aria-label={t('office.textdoc.page.startAt')}
              value={form.startAt}
              onChange={(e) => set('startAt', e.target.value)}
            />,
          )}
        {field(
          t('office.textdoc.page.format'),
          <select
            aria-label={t('office.textdoc.page.format')}
            value={form.format}
            onChange={(e) => set('format', e.target.value)}
          >
            {NUMBER_FORMATS.map((f) => (
              <option key={f} value={f}>
                {t(`office.textdoc.page.formats.${f}`)}
              </option>
            ))}
          </select>,
        )}
        {onRemoveBreak && (
          <button type="button" onClick={onRemoveBreak} data-testid="textdoc-section-remove">
            {t('office.textdoc.page.removeBreak')}
          </button>
        )}
      </fieldset>
      {problem !== '' && (
        <p className="td-hint" role="alert">
          {problem}
        </p>
      )}
    </DocDialog>
  );
}
