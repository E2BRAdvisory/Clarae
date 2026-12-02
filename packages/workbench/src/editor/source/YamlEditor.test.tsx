import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { EditorView } from '@codemirror/view';
import { YamlEditor } from './YamlEditor';

const DOC = [
  'clarae:',
  '  kind: kanban',
  'filters:',
  '  and:',
  "    - file.ext == 'md'",
  'views: []',
].join('\n');
const view = (): EditorView => {
  const v = EditorView.findFromDOM(document.querySelector('.cm-editor') as HTMLElement);
  if (!v) throw new Error('no editor');
  return v;
};
const mount = (o: Partial<Parameters<typeof YamlEditor>[0]> = {}) => {
  const onChange = vi.fn();
  const onSave = vi.fn();
  render(
    <YamlEditor
      doc={DOC}
      locked={[
        { from: 1, to: 2 },
        { from: 5, to: 5 },
      ]}
      readOnly={false}
      label="Base YAML"
      onChange={onChange}
      onSave={onSave}
      {...o}
    />,
  );
  return { onChange, onSave };
};

describe('YamlEditor', () => {
  it('shows the text under a name and draws the locked lines apart', () => {
    mount();
    expect(screen.getByRole('textbox', { name: 'Base YAML' })).toBeInTheDocument();
    expect(view().state.doc.toString()).toBe(DOC);
    const locked = document.querySelectorAll('.cm-locked-line');
    expect(locked).toHaveLength(3);
    expect(locked[0]).toHaveAttribute('aria-readonly', 'true');
  });

  it('refuses a change to a locked line and accepts one elsewhere, telling the caller', () => {
    const { onChange } = mount();
    const v = view();
    v.dispatch({ changes: { from: 0, insert: 'x' } });
    v.dispatch({ changes: { from: v.state.doc.line(5).to, insert: 'y' } });
    expect(v.state.doc.toString()).toBe(DOC);
    expect(onChange).not.toHaveBeenCalled();
    v.dispatch({ changes: { from: v.state.doc.length, insert: '\n# more' } });
    expect(v.state.doc.toString()).toBe(DOC + '\n# more');
    expect(onChange).toHaveBeenCalledTimes(1);
    const get = onChange.mock.calls[0]?.[0] as () => string;
    expect(get()).toBe(DOC + '\n# more');
  });

  it('saves with Mod-S', () => {
    const { onSave } = mount();
    fireEvent.keyDown(document.querySelector('.cm-content') as HTMLElement, {
      key: 's',
      code: 'KeyS',
      ctrlKey: true,
    });
    expect(onSave).toHaveBeenCalledTimes(1);
  });

  it('does not accept typing when it is read only', () => {
    mount({ readOnly: true });
    expect(document.querySelector('.cm-content')).toHaveAttribute('contenteditable', 'false');
    const v = view();
    expect(v.state.readOnly).toBe(true);
  });

  it('locks nothing when no line is named', () => {
    mount({ locked: [] });
    expect(document.querySelectorAll('.cm-locked-line')).toHaveLength(0);
    const v = view();
    v.dispatch({ changes: { from: 0, insert: '# ' } });
    expect(v.state.doc.line(1).text).toBe('# clarae:');
  });
});
