import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { initI18n } from '../i18n';
import { OutlinePane, StylesPane } from './Panes';
import type { StyleDef } from './styles';

beforeEach(() => initI18n('en'));
afterEach(cleanup);

const S = (o: Record<string, unknown>): StyleDef => o as unknown as StyleDef;
const STYLES = [
  S({ id: 'Normal', name: 'Normal', kind: 'paragraph', default: true }),
  S({
    id: 'Title',
    name: 'Title',
    kind: 'paragraph',
    rPr: { bold: true, fontSize: 30, color: 'FF0000' },
  }),
  S({ id: 'Strong', name: 'Strong', kind: 'character', rPr: { bold: true } }),
  S({ id: 'TableNormal', name: 'Normal Table', kind: 'table' }),
];

function pane(over: Partial<Parameters<typeof StylesPane>[0]> = {}) {
  const f = {
    onApply: vi.fn(),
    onCreate: vi.fn(),
    onUpdate: vi.fn(),
    onEdit: vi.fn(),
    onClose: vi.fn(),
  };
  render(<StylesPane styles={STYLES} current="Title" disabled={false} {...f} {...over} />);
  return f;
}

describe('StylesPane', () => {
  it('lists paragraph and character styles, marks the current one and draws a sample of each', () => {
    pane();
    expect(screen.getByRole('complementary', { name: 'Styles' })).toBeInTheDocument();
    const names = screen.getAllByRole('button').map((b) => b.textContent);
    expect(names.join('|')).toContain('Title');
    expect(screen.queryByText('Normal Table')).toBeNull();
    const title = screen.getByText('Title', { selector: '.td-style-sample' });
    expect(title.closest('button')).toHaveAttribute('aria-current', 'true');
    expect(
      screen.getByText('Normal', { selector: '.td-style-sample' }).closest('button'),
    ).not.toHaveAttribute('aria-current');
    // the sample is drawn through the CSSOM, with the size capped for a list
    expect(title.style.fontWeight).toBe('bold');
    expect(title.style.fontSize).toBe('18pt');
    expect(title.style.color).toBe('rgb(255, 0, 0)');
  });

  it('applies, creates, updates and edits', () => {
    const f = pane();
    fireEvent.click(screen.getByText('Strong', { selector: '.td-style-sample' }));
    expect(f.onApply).toHaveBeenCalledWith(STYLES[2]);
    fireEvent.click(screen.getByRole('button', { name: 'New style from selection' }));
    expect(f.onCreate).toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Update from selection' }));
    expect(f.onUpdate).toHaveBeenCalledWith(STYLES[1]);
    fireEvent.click(screen.getByRole('button', { name: 'Edit style…' }));
    expect(f.onEdit).toHaveBeenCalledWith(STYLES[1]);
    fireEvent.click(screen.getByRole('button', { name: 'Edit style Strong' }));
    expect(f.onEdit).toHaveBeenLastCalledWith(STYLES[2]);
  });

  it('closes with the button and with Escape', () => {
    const f = pane();
    fireEvent.click(screen.getByRole('button', { name: 'Close pane' }));
    fireEvent.keyDown(screen.getByRole('complementary'), { key: 'Escape' });
    expect(f.onClose).toHaveBeenCalledTimes(2);
  });

  it('lists but does not change anything in a read-only document', () => {
    const f = pane({ disabled: true });
    expect(screen.getByRole('button', { name: 'New style from selection' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Edit style…' })).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Edit style Strong' })).toBeNull();
    fireEvent.click(screen.getByText('Strong', { selector: '.td-style-sample' }));
    expect(f.onApply).not.toHaveBeenCalled();
  });

  it('update and edit need a paragraph style at the cursor', () => {
    pane({ current: 'Missing' });
    expect(screen.getByRole('button', { name: 'Update from selection' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Edit style…' })).toBeDisabled();
  });
});

describe('OutlinePane', () => {
  it('lists the headings by level and goes to the one clicked', () => {
    const onGo = vi.fn();
    const items = [
      { level: 1, text: 'Intro', pos: 0 },
      { level: 2, text: 'Detail', pos: 10 },
      { level: 1, text: '', pos: 20 },
    ];
    render(<OutlinePane items={items} onGo={onGo} onClose={() => undefined} />);
    expect(screen.getByRole('button', { name: 'Detail' })).toHaveClass('td-outline-l2');
    fireEvent.click(screen.getByRole('button', { name: 'Detail' }));
    expect(onGo).toHaveBeenCalledWith(items[1]);
    expect(screen.getByRole('button', { name: '(empty heading)' })).toBeInTheDocument();
  });

  it('says there are no headings', () => {
    render(<OutlinePane items={[]} onGo={() => undefined} onClose={() => undefined} />);
    expect(screen.getByText(/No headings/)).toBeInTheDocument();
  });
});
