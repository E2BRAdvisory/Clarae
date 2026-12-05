import { beforeAll, describe, expect, it } from 'vitest';
import type { SheetModel } from '../app/api';
import { initI18n } from '../i18n';
import {
  ENGINE_DEFAULT_MESSAGE,
  clearValidationOp,
  draftOf,
  draftProblem,
  dtoOf,
  inputPrompt,
  listItems,
  setValidationOp,
  verdictOf,
  type ValidationDraft,
} from './validation';

beforeAll(() => initI18n('en'));

const rule = (v: Partial<SheetModel.ValidationDTO>): SheetModel.ValidationDTO => ({
  type: 'list',
  ignoreBlank: true,
  showInput: false,
  showError: true,
  ...v,
});

describe('the draft of a rule', () => {
  it('starts a new rule as any value, with the usual alert', () => {
    const d = draftOf(undefined);
    expect(d).toMatchObject({
      type: 'none',
      ignoreBlank: true,
      dropdown: true,
      showError: true,
      errorStyle: 'stop',
    });
  });

  it('reads a literal list and a list taken from a range', () => {
    expect(draftOf(rule({ values: ['Yes', 'No'] })).source).toBe('Yes, No');
    expect(draftOf(rule({ formula1: 'Sheet1!$A$1:$A$9' })).source).toBe('=Sheet1!$A$1:$A$9');
    expect(
      draftOf(rule({ type: 'whole', operator: 'between', formula1: '1', formula2: '9' })),
    ).toMatchObject({
      type: 'whole',
      formula1: '1',
      formula2: '9',
      source: '',
    });
  });

  it('turns a draft back into the rule, and a rule into a draft and back unchanged', () => {
    const list = rule({
      values: ['A', 'B'],
      dropdown: false,
      showInput: true,
      inputTitle: 'Pick',
      inputMessage: 'One of them',
      errorStyle: 'warning',
      errorTitle: 'Hm',
      errorMessage: 'Not in the list',
    });
    expect(dtoOf(draftOf(list))).toEqual(list);
    const between = rule({ type: 'decimal', operator: 'between', formula1: '0', formula2: '1' });
    expect(dtoOf(draftOf(between))).toEqual({ ...between, errorStyle: 'stop' });
  });

  it('sends a range, a name or a formula as the source, never as items; the "=" stays out', () => {
    const d: ValidationDraft = {
      ...draftOf(undefined),
      type: 'list',
      source: '= Sheet1!$A$1:$A$3 ',
    };
    expect(dtoOf(d)).toMatchObject({ type: 'list', formula1: 'Sheet1!$A$1:$A$3' });
    expect(dtoOf(d).values).toBeUndefined();
    expect(dtoOf({ ...d, source: 'x; y, z' }).values).toEqual(['x', 'y', 'z']);
    expect(dtoOf({ ...d, type: 'custom', formula1: '=A1>0' })).toMatchObject({
      type: 'custom',
      formula1: 'A1>0',
    });
  });

  it('drops the texts of a message that is off, and the bounds of a rule that has none', () => {
    const d: ValidationDraft = {
      ...draftOf(undefined),
      showInput: false,
      inputTitle: 'gone',
      showError: false,
      errorTitle: 'gone',
      formula1: '5',
    };
    expect(dtoOf(d)).toEqual({
      type: 'none',
      ignoreBlank: true,
      showInput: false,
      showError: false,
    });
  });

  it('says what is missing', () => {
    const base = draftOf(undefined);
    expect(draftProblem(base)).toBe('');
    expect(draftProblem({ ...base, type: 'list', source: '' })).toBe('source');
    expect(draftProblem({ ...base, type: 'list', source: '=' })).toBe('source');
    expect(draftProblem({ ...base, type: 'list', source: 'a' })).toBe('');
    expect(draftProblem({ ...base, type: 'whole' })).toBe('value');
    expect(draftProblem({ ...base, type: 'whole', formula1: '1' })).toBe('value2');
    expect(draftProblem({ ...base, type: 'whole', operator: 'equal', formula1: '1' })).toBe('');
    expect(draftProblem({ ...base, type: 'custom' })).toBe('rule');
  });

  it('splits the items of a literal list', () => {
    expect(listItems(' a, b ;c,, ')).toEqual(['a', 'b', 'c']);
  });
});

describe('the commands', () => {
  it('sets and clears the rule of a range', () => {
    const r = { r1: 0, c1: 0, r2: 4, c2: 0 };
    const d = { ...draftOf(undefined), type: 'list' as const, source: 'x,y' };
    expect(setValidationOp('S', r, d)).toMatchObject({
      op: 'setValidation',
      sheet: 'S',
      range: r,
      validation: { type: 'list', values: ['x', 'y'] },
    });
    expect(clearValidationOp('S', r)).toEqual({ op: 'clearValidation', sheet: 'S', range: r });
  });
});

describe('the verdict of the engine', () => {
  it('accepts what the engine accepts, and what it could not judge', () => {
    expect(verdictOf({ ok: true })).toEqual({ kind: 'accept' });
    expect(verdictOf(null)).toEqual({ kind: 'accept' });
  });

  it('refuses on a stop (the default style), asks on a warning, says on an information', () => {
    expect(verdictOf({ ok: false, title: 'T', message: 'M' })).toEqual({
      kind: 'refuse',
      title: 'T',
      message: 'M',
    });
    expect(verdictOf({ ok: false, style: 'stop', message: 'M' }).kind).toBe('refuse');
    const ask = verdictOf({ ok: false, style: 'warning', title: 'T', message: 'M' });
    expect(ask.kind).toBe('ask');
    expect(ask.kind === 'ask' && ask.message).toContain('M');
    expect(ask.kind === 'ask' && ask.message).toContain('Continue anyway?');
    expect(verdictOf({ ok: false, style: 'information', title: 'T', message: 'M' })).toEqual({
      kind: 'inform',
      title: 'T',
      message: 'M',
    });
  });

  it('says the default message in the language of the interface', () => {
    const v = verdictOf({ ok: false, style: 'stop', message: ENGINE_DEFAULT_MESSAGE });
    expect(v).toMatchObject({
      kind: 'refuse',
      title: 'Invalid value',
      message: 'This value does not match the data validation rules of this cell.',
    });
    expect(verdictOf({ ok: false }).kind === 'refuse').toBe(true);
  });
});

describe('what a cell shows of its rule', () => {
  it('shows the input message only when it is on and has a text', () => {
    expect(inputPrompt(undefined)).toBeNull();
    expect(inputPrompt(rule({ showInput: false, inputMessage: 'x' }))).toBeNull();
    expect(inputPrompt(rule({ showInput: true }))).toBeNull();
    expect(inputPrompt(rule({ showInput: true, inputTitle: 'T', inputMessage: 'M' }))).toEqual({
      title: 'T',
      message: 'M',
    });
  });
});
