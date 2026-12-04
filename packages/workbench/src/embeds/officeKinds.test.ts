import { afterEach, describe, expect, it } from 'vitest';
import { useManaged } from '../state/managed';
import { classify, displayName, KIND_ICON, openTarget, splitName } from './media';

afterEach(() => useManaged.setState({ features: {} }));

const OFF = { sheets: false, documents: false, decks: false, cad: false };

const FILES: [string, string, string][] = [
  ['Budget.xlsx', 'sheet', 'sheets'],
  ['Report.docx', 'textdoc', 'documents'],
  ['Pitch.pptx', 'deck', 'decks'],
  ['Part.dxf', 'cad', 'cad'],
];

describe('office kinds (ADR-0074)', () => {
  it.each(FILES)('%s is a %s whatever the flag says', (name, kind) => {
    expect(classify(name)).toBe(kind);
    expect(classify(name.toUpperCase())).toBe(kind);
    expect(KIND_ICON[classify(name)]).toBeTruthy();
  });

  it.each(FILES)('%s opens in a tab with the default profile (the flags are on)', (name) => {
    // no override at all: the product default of the four flags is on
    useManaged.setState({ features: {} });
    expect(openTarget(name)).toBe('in-app');
    expect(openTarget(`Folder/${name}`)).toBe('in-app');
  });

  it.each(FILES)('%s opens outside the app while the profile turns its flag off', (name) => {
    useManaged.setState({ features: { ...OFF } });
    expect(openTarget(name)).toBe('external');
    expect(openTarget(`Folder/${name}`)).toBe('external');
    // the extension stays in the name (ADR-0063)
    expect(splitName(name)).toEqual({ stem: name, ext: '' });
    expect(displayName(name)).toBe(name);
  });

  it.each(FILES)(
    '%s opens in a tab, without its extension, once its flag is on',
    (name, _k, flag) => {
      useManaged.setState({ features: { ...OFF, [flag]: true } });
      expect(openTarget(name)).toBe('in-app');
      const dot = name.lastIndexOf('.');
      expect(splitName(name)).toEqual({ stem: name.slice(0, dot), ext: name.slice(dot) });
      expect(displayName(`A/${name}`)).toBe(name.slice(0, dot));
    },
  );

  it('each flag turns on its own kind only', () => {
    useManaged.setState({ features: { ...OFF, sheets: true } });
    expect(openTarget('A.xlsx')).toBe('in-app');
    expect(openTarget('A.docx')).toBe('external');
    expect(openTarget('A.pptx')).toBe('external');
    expect(openTarget('A.dxf')).toBe('external');
  });

  it('a profile that turns the flag off keeps the file outside', () => {
    useManaged.setState({ features: { sheets: false } });
    expect(openTarget('A.xlsx')).toBe('external');
  });
});
