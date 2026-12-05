import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { initI18n } from '../../i18n';
import { installWailsMock } from '../../test/wails-mock';
import type { FindQuery, OfficeFind } from '../types';
import { DocumentBanners } from './DocumentBanners';
import { FindBar } from './FindBar';
import {
  ColorInput,
  OfficeToolbar,
  ToolButton,
  ToolGroup,
  ToolPopover,
  ToolSelect,
  ToolSeparator,
  usePopoverClose,
} from './OfficeToolbar';
import { TextFormatBar, type TextFormatActions, type TextFormatState } from './TextFormatBar';

beforeEach(() => {
  initI18n('en');
  installWailsMock();
});
afterEach(cleanup);

describe('OfficeToolbar', () => {
  it('is a labelled toolbar; a toggle has aria-pressed, a plain button has none', () => {
    const onClick = vi.fn();
    render(
      <OfficeToolbar label="Tools" className="mine">
        <ToolGroup label="Marks">
          <ToolButton label="Bold" pressed onClick={onClick}>
            B
          </ToolButton>
          <ToolButton label="Plain" title="Plain (Ctrl+P)" onClick={onClick}>
            P
          </ToolButton>
        </ToolGroup>
        <ToolSeparator />
        <ToolSelect label="Size" value="2" onChange={onClick}>
          <option value="1">1</option>
          <option value="2">2</option>
        </ToolSelect>
      </OfficeToolbar>,
    );
    expect(screen.getByRole('toolbar', { name: 'Tools' })).toHaveClass('office-toolbar', 'mine');
    expect(screen.getByRole('group', { name: 'Marks' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true');
    const plain = screen.getByRole('button', { name: 'Plain' });
    expect(plain).not.toHaveAttribute('aria-pressed');
    expect(plain).toHaveAttribute('title', 'Plain (Ctrl+P)');
    fireEvent.click(plain);
    expect(onClick).toHaveBeenCalledTimes(1);
    fireEvent.change(screen.getByRole('combobox', { name: 'Size' }), { target: { value: '1' } });
    expect(onClick).toHaveBeenLastCalledWith('1');
  });

  it('keeps the focus where it was on a press, unless the button asks to take it', () => {
    render(
      <>
        <ToolButton label="Keeps" onClick={() => undefined}>
          K
        </ToolButton>
        <ToolButton label="Takes" keepSelection={false} onClick={() => undefined}>
          T
        </ToolButton>
      </>,
    );
    // fireEvent returns false when preventDefault was called
    expect(fireEvent.mouseDown(screen.getByRole('button', { name: 'Keeps' }))).toBe(false);
    expect(fireEvent.mouseDown(screen.getByRole('button', { name: 'Takes' }))).toBe(true);
  });

  it('a disabled button does not run', () => {
    const onClick = vi.fn();
    render(
      <ToolButton label="Off" disabled onClick={onClick}>
        x
      </ToolButton>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Off' }));
    expect(onClick).not.toHaveBeenCalled();
  });
});

describe('DocumentBanners', () => {
  it('shows the conflict with its three choices, and no keep-both when a copy cannot be kept', () => {
    const f = { r: vi.fn(), o: vi.fn(), k: vi.fn() };
    const { rerender } = render(
      <DocumentBanners
        path="A.xlsx"
        banners={[
          {
            kind: 'conflict',
            text: 'Changed on disk',
            onReload: f.r,
            onOverwrite: f.o,
            onKeepBoth: f.k,
          },
        ]}
      />,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('Changed on disk');
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    fireEvent.click(screen.getByRole('button', { name: 'Overwrite' }));
    fireEvent.click(screen.getByRole('button', { name: 'Keep both' }));
    expect([f.r, f.o, f.k].map((m) => m.mock.calls.length)).toEqual([1, 1, 1]);
    rerender(
      <DocumentBanners
        path="A.xlsx"
        banners={[{ kind: 'conflict', text: 'x', onReload: f.r, onOverwrite: f.o }]}
      />,
    );
    expect(screen.queryByRole('button', { name: 'Keep both' })).toBeNull();
  });

  it('skips what is false, announces errors and says politely what is read-only, with the way out', () => {
    render(
      <DocumentBanners
        path="A.xlsx"
        banners={[
          false,
          '',
          null,
          { kind: 'error', text: 'It broke', className: 'mine' },
          { kind: 'status', text: 'Read only', testId: 'ro', openOutside: true },
        ]}
      />,
    );
    expect(screen.getByRole('alert')).toHaveClass('banner', 'mine');
    expect(screen.getByRole('alert')).toHaveTextContent('It broke');
    expect(screen.getByTestId('ro')).toHaveAttribute('role', 'status');
    expect(screen.getByRole('button', { name: /Download|Open with/ })).toBeInTheDocument();
  });
});

function fakeFind(count = 3) {
  const m = {
    search: vi.fn((q: FindQuery) =>
      q.regex && q.text === '('
        ? Promise.reject(new Error('bad'))
        : Promise.resolve({ count, current: 0 }),
    ),
    next: vi.fn(),
    prev: vi.fn(),
    replace: vi.fn(() => Promise.resolve(2)),
  };
  // the spies are plain properties of `m`; `find` is what the bar is given
  const find: OfficeFind = { ...m };
  return { find, m };
}

describe('FindBar', () => {
  it('searches as the query changes and shows the position, then steps with Enter and Shift+Enter', async () => {
    const { find, m } = fakeFind();
    render(<FindBar find={find} onClose={() => undefined} />);
    const box = screen.getByRole('textbox', { name: 'Find' });
    fireEvent.change(box, { target: { value: 'cat' } });
    expect(await screen.findByText('1 of 3')).toBeInTheDocument();
    expect(m.search).toHaveBeenLastCalledWith({
      text: 'cat',
      matchCase: false,
      wholeWord: false,
      regex: false,
    });
    fireEvent.click(screen.getByRole('button', { name: 'Match case' }));
    await waitFor(() =>
      expect(m.search).toHaveBeenLastCalledWith(expect.objectContaining({ matchCase: true })),
    );
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(m.next).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(box, { key: 'Enter', shiftKey: true });
    expect(m.prev).toHaveBeenCalledTimes(1);
  });

  it('says when nothing matches, and when the regular expression is invalid', async () => {
    const { unmount } = render(<FindBar find={fakeFind(0).find} onClose={() => undefined} />);
    fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), { target: { value: 'zzz' } });
    expect(await screen.findByText('No results')).toBeInTheDocument();
    unmount();
    render(<FindBar find={fakeFind().find} onClose={() => undefined} />);
    fireEvent.click(screen.getByRole('button', { name: 'Regular expression' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Find' }), { target: { value: '(' } });
    expect(await screen.findByText('Invalid regular expression')).toBeInTheDocument();
  });

  it('replaces one or all, searches again, and closes with Escape; no replace row when read-only', async () => {
    const { find, m } = fakeFind();
    const onClose = vi.fn();
    const { unmount } = render(<FindBar find={find} onClose={onClose} initialText="cat" />);
    await screen.findByText('1 of 3');
    fireEvent.change(screen.getByRole('textbox', { name: 'Replace with' }), {
      target: { value: 'dog' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Replace all' }));
    await waitFor(() => expect(m.replace).toHaveBeenCalledWith('dog', true));
    fireEvent.click(screen.getByRole('button', { name: 'Replace' }));
    await waitFor(() => expect(m.replace).toHaveBeenLastCalledWith('dog', false));
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Find' }), { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
    unmount();
    render(<FindBar find={fakeFind().find} onClose={onClose} readOnly />);
    expect(screen.queryByRole('textbox', { name: 'Replace with' })).toBeNull();
  });
});

describe('TextFormatBar', () => {
  const state: TextFormatState = {
    bold: true,
    italic: false,
    underline: false,
    strike: false,
    color: '',
    align: 'center',
  };
  const actions = () => {
    const m = { toggle: vi.fn(), setColor: vi.fn(), bumpSize: vi.fn(), setAlign: vi.fn() };
    const a: TextFormatActions = { ...m };
    return { a, m };
  };

  it('shows the state of the selection and calls the actions', () => {
    const { a, m } = actions();
    render(<TextFormatBar state={state} actions={a} />);
    expect(screen.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Italic' })).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByRole('button', { name: 'Center' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Automatic color' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Italic' }));
    expect(m.toggle).toHaveBeenCalledWith('italic');
    fireEvent.click(screen.getByRole('button', { name: 'Larger text' }));
    expect(m.bumpSize).toHaveBeenCalledWith(1);
    fireEvent.click(screen.getByRole('button', { name: 'Justify' }));
    expect(m.setAlign).toHaveBeenCalledWith('justify');
    fireEvent.change(screen.getByLabelText('Text color'), { target: { value: '#ff0000' } });
    expect(m.setColor).toHaveBeenCalledWith('FF0000');
  });

  it('does nothing when disabled', () => {
    const { a, m } = actions();
    render(<TextFormatBar state={state} actions={a} disabled />);
    fireEvent.click(screen.getByRole('button', { name: 'Bold' }));
    expect(m.toggle).not.toHaveBeenCalled();
  });
});

function Done() {
  const close = usePopoverClose();
  return (
    <button type="button" onClick={close}>
      Done
    </button>
  );
}

describe('ColorInput', () => {
  it('commits once, when the picker closes, not at every colour it passes', () => {
    const onCommit = vi.fn();
    render(<ColorInput label="Fill" value="#ff0000" onCommit={onCommit} />);
    const input = screen.getByLabelText<HTMLInputElement>('Fill');
    expect(input).toHaveValue('#ff0000');
    input.value = '#00ff00';
    fireEvent.input(input);
    fireEvent.input(input);
    expect(onCommit).not.toHaveBeenCalled();
    fireEvent(input, new Event('change', { bubbles: true }));
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenCalledWith('#00ff00');
  });

  it('follows the value of the document, and can be disabled', () => {
    const { rerender } = render(<ColorInput label="Fill" value="#ff0000" onCommit={vi.fn()} />);
    rerender(<ColorInput label="Fill" value="#0000ff" onCommit={vi.fn()} disabled />);
    const input = screen.getByLabelText<HTMLInputElement>('Fill');
    expect(input).toHaveValue('#0000ff');
    expect(input).toBeDisabled();
  });
});

describe('ToolPopover', () => {
  it('opens a panel under its button, and closes it with Escape, giving the focus back', () => {
    render(
      <>
        <ToolPopover label="Borders" button="B" panel={<Done />} />
        <p>outside</p>
      </>,
    );
    const trigger = screen.getByRole('button', { name: 'Borders' });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger).toHaveAttribute('aria-haspopup', 'true');
    fireEvent.click(trigger);
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    const panel = screen.getByRole('group', { name: 'Borders' });
    expect(trigger).toHaveAttribute('aria-controls', panel.id);
    fireEvent.keyDown(screen.getByRole('button', { name: 'Done' }), { key: 'Escape' });
    expect(screen.queryByRole('group', { name: 'Borders' })).toBeNull();
    expect(trigger).toHaveFocus();
  });

  it('closes on a press outside, and by the panel itself', () => {
    render(
      <>
        <ToolPopover label="More" button="M" panel={<Done />} />
        <p>outside</p>
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'More' }));
    fireEvent.mouseDown(screen.getByText('outside'));
    expect(screen.queryByRole('group', { name: 'More' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'More' }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Done' }));
    expect(screen.getByRole('group', { name: 'More' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('group', { name: 'More' })).toBeNull();
  });

  it('does not open when disabled', () => {
    render(<ToolPopover label="Borders" button="B" disabled panel={<p>panel</p>} />);
    fireEvent.click(screen.getByRole('button', { name: 'Borders' }));
    expect(screen.queryByText('panel')).toBeNull();
  });
});

describe('FindBar for an editor with its own words', () => {
  const find = (): OfficeFind => ({
    search: vi.fn().mockResolvedValue({ count: 0, current: -1 }),
    next: vi.fn(),
    prev: vi.fn(),
    replace: vi.fn().mockResolvedValue(0),
  });

  it('puts the focus in the replace field when asked, in the search field otherwise', () => {
    const { unmount } = render(<FindBar find={find()} onClose={vi.fn()} />);
    expect(screen.getByLabelText('Find')).toHaveFocus();
    unmount();
    render(<FindBar find={find()} onClose={vi.fn()} focusReplace />);
    expect(screen.getByLabelText('Replace with')).toHaveFocus();
  });

  it('says what "whole word" means for the editor', () => {
    render(<FindBar find={find()} onClose={vi.fn()} wholeWordLabel="Match the entire cell" />);
    expect(screen.getByRole('button', { name: 'Match the entire cell' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Whole word' })).toBeNull();
  });
});
