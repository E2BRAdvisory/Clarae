// A CodeMirror 6 editor for the YAML of a .base file (ADR-0072, M34): YAML colours, the lines of the
// marker and of the system filters locked, Mod-S to save. It knows nothing of bases: the caller says
// which lines are locked and what to do with the text. Like the rest of the engine it lives in
// editor/source/ (ADR-0049).
import { useEffect, useRef, useState } from 'react';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { yaml } from '@codemirror/lang-yaml';
import { indentUnit } from '@codemirror/language';
import { Compartment, EditorState } from '@codemirror/state';
import {
  drawSelection,
  EditorView,
  highlightSpecialChars,
  keymap,
  lineNumbers,
} from '@codemirror/view';
import { effectiveTheme, type Theme } from '../../app/theme';
import { codeTheme } from './codeTheme';
import { lockedLines, type LockedLines } from './yamlLock';
import './yaml.css';

export interface YamlEditorProps {
  /** The text the editor starts with; to show another one, remount it (a `key`). */
  doc: string;
  /** The lines nobody can change. */
  locked: readonly LockedLines[];
  readOnly: boolean;
  /** The accessible name of the field. */
  label: string;
  /** After every edit, with a getter of the new text (it is read when it is needed, not per key). */
  onChange: (text: () => string) => void;
  /** Mod-S. */
  onSave: () => void;
}

/** Whether the dark theme is the one in force (the data-theme of the page, or the system's choice). */
function useDark(): boolean {
  const read = (): boolean =>
    effectiveTheme((document.documentElement.getAttribute('data-theme') ?? 'system') as Theme) ===
    'dark';
  const [dark, setDark] = useState(read);
  useEffect(() => {
    const update = (): void => setDark(read());
    const observer = new MutationObserver(update);
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['data-theme'],
    });
    const media = window.matchMedia?.('(prefers-color-scheme: dark)');
    media?.addEventListener?.('change', update);
    update();
    return () => {
      observer.disconnect();
      media?.removeEventListener?.('change', update);
    };
  }, []);
  return dark;
}

export function YamlEditor({ doc, locked, readOnly, label, onChange, onSave }: YamlEditorProps) {
  const host = useRef<HTMLDivElement>(null);
  const latest = useRef({ onChange, onSave });
  useEffect(() => {
    latest.current = { onChange, onSave };
  });
  const dark = useDark();
  // The view is made once for a text (the caller remounts it for another one); the colours follow the theme.
  const lockedRef = useRef(locked);
  const view = useRef<EditorView | null>(null);
  const [theme] = useState(() => new Compartment());
  const darkRef = useRef(dark);

  useEffect(() => {
    const parent = host.current;
    if (!parent) return;
    const v = new EditorView({
      parent,
      state: EditorState.create({
        doc,
        extensions: [
          history(),
          drawSelection(),
          highlightSpecialChars(),
          lineNumbers(),
          EditorView.lineWrapping,
          yaml(),
          theme.of(codeTheme(darkRef.current)),
          EditorState.tabSize.of(2),
          indentUnit.of('  '),
          EditorState.readOnly.of(readOnly),
          EditorView.editable.of(!readOnly),
          lockedLines(lockedRef.current),
          keymap.of([
            {
              key: 'Mod-s',
              preventDefault: true,
              run: () => {
                latest.current.onSave();
                return true;
              },
            },
            ...defaultKeymap,
            ...historyKeymap,
            indentWithTab,
          ]),
          EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'false' }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) latest.current.onChange(() => u.state.doc.toString());
          }),
        ],
      }),
    });
    view.current = v;
    return () => {
      v.destroy();
      view.current = null;
    };
    // The text, the locked lines and the mode are those of the first render: a new text is a new mount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The colours follow the theme without touching what is typed.
  useEffect(() => {
    darkRef.current = dark;
    view.current?.dispatch({ effects: theme.reconfigure(codeTheme(dark)) });
  }, [dark, theme]);

  return <div className="yaml-editor" ref={host} />;
}
