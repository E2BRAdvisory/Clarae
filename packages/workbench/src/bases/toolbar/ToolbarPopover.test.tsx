import { describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { initI18n } from '../../i18n';
import { SearchableList } from './SearchableList';
import { ToolbarPopover, usePopoverClose } from './ToolbarPopover';

initI18n('en');

const focus = (el: HTMLElement): void => act(() => el.focus());
const type = (el: HTMLElement, value: string): void => {
  fireEvent.change(el, { target: { value } });
};

function Content() {
  const close = usePopoverClose();
  return (
    <div>
      <input aria-label="field" />
      <button onClick={() => close()}>Done</button>
    </div>
  );
}

describe('ToolbarPopover', () => {
  const setup = () =>
    render(
      <>
        <ToolbarPopover label="Sort" trigger="Sort">
          <Content />
        </ToolbarPopover>
        <button>outside</button>
      </>,
    );

  it('opens under its button, moves the focus in and says so to assistive technology', () => {
    setup();
    const button = screen.getByRole('button', { name: 'Sort' });
    expect(button).toHaveAttribute('aria-expanded', 'false');
    fireEvent.click(button);
    expect(button).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('dialog', { name: 'Sort' })).toBeInTheDocument();
    expect(screen.getByLabelText('field')).toHaveFocus();
  });

  it('closes on Escape and gives the focus back to the button', () => {
    setup();
    const button = screen.getByRole('button', { name: 'Sort' });
    fireEvent.click(button);
    fireEvent.keyDown(screen.getByLabelText('field'), { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(button).toHaveFocus();
  });

  it('does not close on an Escape a field inside took', () => {
    render(
      <ToolbarPopover label="Sort" trigger="Sort">
        <input
          aria-label="field"
          onKeyDown={(e) => {
            if (e.key === 'Escape') e.preventDefault();
          }}
        />
      </ToolbarPopover>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sort' }));
    fireEvent.keyDown(screen.getByLabelText('field'), { key: 'Escape' });
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('describes the button with its visible badge', () => {
    render(
      <ToolbarPopover
        label="Filter"
        describedBy="badge"
        trigger={
          <>
            <span>Filter</span>
            <span id="badge">2</span>
          </>
        }
      >
        <Content />
      </ToolbarPopover>,
    );
    expect(screen.getByRole('button', { name: 'Filter' })).toHaveAccessibleDescription('2');
  });

  it('closes on a press outside, without taking the focus', () => {
    setup();
    fireEvent.click(screen.getByRole('button', { name: 'Sort' }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'outside' }));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('closes when the focus leaves it, stays open inside it, and closes from its own content', () => {
    setup();
    fireEvent.click(screen.getByRole('button', { name: 'Sort' }));
    focus(screen.getByRole('button', { name: 'Done' }));
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    focus(screen.getByRole('button', { name: 'outside' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Sort' }));
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByRole('button', { name: 'Sort' })).toHaveFocus();
  });

  it('can be opened from outside (controlled)', () => {
    const onOpenChange = vi.fn();
    const { rerender } = render(
      <ToolbarPopover label="View" trigger="View" open={false} onOpenChange={onOpenChange}>
        <p>panel</p>
      </ToolbarPopover>,
    );
    expect(screen.queryByText('panel')).toBeNull();
    rerender(
      <ToolbarPopover label="View" trigger="View" open onOpenChange={onOpenChange}>
        <p>panel</p>
      </ToolbarPopover>,
    );
    expect(screen.getByText('panel')).toBeInTheDocument();
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe('SearchableList', () => {
  const items = [
    { id: 'status', label: 'status' },
    { id: 'file.size', label: 'Size' },
    { id: 'file.folder', label: 'Folder' },
  ];

  it('asks to type, filters as one types and picks with the keyboard', () => {
    const onPick = vi.fn();
    render(<SearchableList label="Property" items={items} onPick={onPick} />);
    const field = screen.getByRole('combobox', { name: 'Property' });
    expect(field).toHaveAttribute('placeholder', 'Type to start searching…');
    expect(field).toHaveFocus();
    expect(screen.getAllByRole('option')).toHaveLength(3);
    fireEvent.keyDown(field, { key: 'ArrowDown' });
    fireEvent.keyDown(field, { key: 'ArrowDown' });
    expect(field).toHaveAttribute('aria-activedescendant', screen.getAllByRole('option')[2]?.id);
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(onPick).toHaveBeenLastCalledWith(items[2]);
    type(field, 'si');
    expect(screen.getAllByRole('option')).toHaveLength(1);
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(onPick).toHaveBeenLastCalledWith(items[1]);
  });

  it('wraps around with the arrows, picks with a click, says when nothing matches', () => {
    const onPick = vi.fn();
    render(<SearchableList label="Property" items={items} onPick={onPick} selectedId="status" />);
    const field = screen.getByRole('combobox');
    expect(screen.getAllByRole('option')[0]).toHaveAttribute('aria-selected', 'true');
    fireEvent.keyDown(field, { key: 'ArrowUp' });
    expect(field).toHaveAttribute('aria-activedescendant', screen.getAllByRole('option')[2]?.id);
    fireEvent.click(screen.getByRole('option', { name: 'Folder' }));
    expect(onPick).toHaveBeenCalledWith(items[2]);
    type(field, 'zzz');
    expect(screen.queryAllByRole('option')).toHaveLength(0);
    expect(screen.getByText('No matches')).toBeInTheDocument();
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(onPick).toHaveBeenCalledTimes(1);
  });

  it('hands Escape to the panel instead of closing it', () => {
    const onCancel = vi.fn();
    render(
      <SearchableList
        label="Property"
        items={items}
        onPick={() => undefined}
        onCancel={onCancel}
      />,
    );
    fireEvent.keyDown(screen.getByRole('combobox'), { key: 'Escape' });
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});
