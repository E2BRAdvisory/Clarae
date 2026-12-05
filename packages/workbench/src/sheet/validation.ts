// Data validation (ADR-0080, second wave): the dialog's draft and its translation to and from the
// engine's ValidationDTO, the verdict of CheckValue turned into what the interface does, and the
// text of the messages. The engine validates and stores the rules (SheetAPI.CheckValue, ValidationList,
// InvalidCells; the commands setValidation and clearValidation); nothing here touches React.
import i18next from 'i18next';
import type { SheetModel } from '../app/api';
import type { Rect } from './model';

type Op = SheetModel.Op;
export type Validation = SheetModel.ValidationDTO;

const mkOp = (o: Partial<Op> & { op: string }): Op => o;

export const VALIDATION_TYPES = [
  'none',
  'list',
  'whole',
  'decimal',
  'date',
  'time',
  'textLength',
  'custom',
] as const;
export type ValidationType = (typeof VALIDATION_TYPES)[number];

export const VALIDATION_OPERATORS = [
  'between',
  'notBetween',
  'equal',
  'notEqual',
  'greaterThan',
  'lessThan',
  'greaterThanOrEqual',
  'lessThanOrEqual',
] as const;

export const ERROR_STYLES = ['stop', 'warning', 'information'] as const;
export type ErrorStyle = (typeof ERROR_STYLES)[number];

export interface ValidationDraft {
  type: ValidationType;
  operator: string;
  formula1: string;
  formula2: string;
  /** A list: the items typed with commas, or a reference/name/formula starting with "=". */
  source: string;
  ignoreBlank: boolean;
  dropdown: boolean;
  showInput: boolean;
  inputTitle: string;
  inputMessage: string;
  showError: boolean;
  errorStyle: ErrorStyle;
  errorTitle: string;
  errorMessage: string;
}

const isType = (t: string): t is ValidationType =>
  (VALIDATION_TYPES as readonly string[]).includes(t);
const isStyle = (s: string | undefined): s is ErrorStyle =>
  !!s && (ERROR_STYLES as readonly string[]).includes(s);

/** The dialog's starting point: the rule of the cell, or the defaults of a new one. */
export function draftOf(v: Validation | undefined): ValidationDraft {
  const type = v && isType(v.type) ? v.type : 'none';
  return {
    type,
    operator: v?.operator || 'between',
    formula1: type === 'list' ? '' : (v?.formula1 ?? ''),
    formula2: v?.formula2 ?? '',
    source:
      type !== 'list'
        ? ''
        : v?.values && v.values.length > 0
          ? v.values.join(', ')
          : v?.formula1
            ? '=' + v.formula1.replace(/^=/, '')
            : '',
    ignoreBlank: v?.ignoreBlank ?? true,
    dropdown: v?.dropdown ?? true,
    showInput: v?.showInput ?? true,
    inputTitle: v?.inputTitle ?? '',
    inputMessage: v?.inputMessage ?? '',
    showError: v?.showError ?? true,
    errorStyle: isStyle(v?.errorStyle) ? v.errorStyle : 'stop',
    errorTitle: v?.errorTitle ?? '',
    errorMessage: v?.errorMessage ?? '',
  };
}

/** Whether the operator takes two bounds. */
export const twoBounds = (op: string): boolean => op === 'between' || op === 'notBetween';

/** What is missing from a draft, as a key of office.sheet.validation.problem; '' when it can be sent. */
export function draftProblem(d: ValidationDraft): '' | 'source' | 'value' | 'value2' | 'rule' {
  switch (d.type) {
    case 'none':
      return '';
    case 'list':
      return d.source.trim() === '' || d.source.trim() === '=' ? 'source' : '';
    case 'custom':
      return d.formula1.trim() === '' ? 'rule' : '';
    default:
      if (d.formula1.trim() === '') return 'value';
      return twoBounds(d.operator) && d.formula2.trim() === '' ? 'value2' : '';
  }
}

/** The items of a literal list typed with commas (or semicolons). */
export const listItems = (source: string): string[] =>
  source
    .split(/[,;]/)
    .map((s) => s.trim())
    .filter((s) => s !== '');

const bare = (f: string): string => f.trim().replace(/^=\s*/, '');

/** The rule the engine stores for a draft. */
export function dtoOf(d: ValidationDraft): Validation {
  const out: Validation = {
    type: d.type,
    ignoreBlank: d.ignoreBlank,
    showInput: d.showInput,
    showError: d.showError,
    ...(d.showInput && d.inputTitle !== '' ? { inputTitle: d.inputTitle } : {}),
    ...(d.showInput && d.inputMessage !== '' ? { inputMessage: d.inputMessage } : {}),
    ...(d.showError ? { errorStyle: d.errorStyle } : {}),
    ...(d.showError && d.errorTitle !== '' ? { errorTitle: d.errorTitle } : {}),
    ...(d.showError && d.errorMessage !== '' ? { errorMessage: d.errorMessage } : {}),
  };
  if (d.type === 'list') {
    if (d.source.trim().startsWith('=')) out.formula1 = bare(d.source);
    else out.values = listItems(d.source);
    out.dropdown = d.dropdown;
  } else if (d.type === 'custom') {
    out.formula1 = bare(d.formula1);
  } else if (d.type !== 'none') {
    out.operator = d.operator;
    out.formula1 = bare(d.formula1);
    if (twoBounds(d.operator)) out.formula2 = bare(d.formula2);
  }
  return out;
}

export const setValidationOp = (sheet: string, range: Rect, d: ValidationDraft): Op =>
  mkOp({ op: 'setValidation', sheet, range, validation: dtoOf(d) });

export const clearValidationOp = (sheet: string, range: Rect): Op =>
  mkOp({ op: 'clearValidation', sheet, range });

/** What the interface does with the verdict of CheckValue. */
export type Verdict =
  | { kind: 'accept' }
  | { kind: 'refuse'; title: string; message: string }
  | { kind: 'ask'; title: string; message: string }
  | { kind: 'inform'; title: string; message: string };

/** The message the engine gives a rule that has none of its own: the interface says it in its own language. */
export const ENGINE_DEFAULT_MESSAGE =
  'This value does not match the data validation rules defined for this cell.';

export function verdictOf(r: SheetModel.CheckResult | null | undefined): Verdict {
  if (!r || r.ok) return { kind: 'accept' };
  const style: ErrorStyle = isStyle(r.style) ? r.style : 'stop';
  const title = r.title || i18next.t(`office.sheet.validation.defaultTitle.${style}`);
  let message =
    !r.message || r.message === ENGINE_DEFAULT_MESSAGE
      ? i18next.t('office.sheet.validation.invalid')
      : r.message;
  if (style === 'warning')
    return {
      kind: 'ask',
      title,
      message: message + '\n\n' + i18next.t('office.sheet.validation.continue'),
    };
  if (style === 'information') return { kind: 'inform', title, message };
  message = message || '';
  return { kind: 'refuse', title, message };
}

/** The message under a cell that holds a validation with an input message; null when there is none. */
export function inputPrompt(v: Validation | undefined): { title: string; message: string } | null {
  if (!v || !v.showInput) return null;
  const title = v.inputTitle ?? '';
  const message = v.inputMessage ?? '';
  return title === '' && message === '' ? null : { title, message };
}
