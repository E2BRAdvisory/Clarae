// The comments pane the editors share: threads with replies, the composer, resolve and delete, and what a
// read-only document leaves out.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { initI18n } from '../../i18n';
import { CommentsPane, threadsOf, type CommentsPaneProps } from './CommentsPane';
import type { OfficeComment } from '../types';

const comments: OfficeComment[] = [
  { id: 'a', author: 'Ada', date: '2026-02-03T04:05:06Z', text: 'First\nsecond line' },
  { id: 'b', author: 'Bob', text: 'A reply', parentId: 'a' },
  { id: 'c', author: 'Cy', text: 'Another thread', done: true },
];

const handlers = () => ({
  onCompose: vi.fn(),
  onCancelCompose: vi.fn(),
  onSubmitNew: vi.fn(),
  onReply: vi.fn(),
  onToggleDone: vi.fn(),
  onDelete: vi.fn(),
  onGo: vi.fn(),
  onClose: vi.fn(),
});

function mount(over: Partial<CommentsPaneProps> = {}) {
  const h = handlers();
  render(
    <CommentsPane
      comments={comments}
      activeId="a"
      readOnly={false}
      composing={false}
      canCompose
      {...h}
      {...over}
    />,
  );
  return h;
}

beforeEach(() => initI18n('en'));
afterEach(cleanup);

describe('CommentsPane', () => {
  it('groups the replies under their thread', () => {
    expect(threadsOf(comments).map((t) => [t.root.id, t.replies.map((r) => r.id)])).toEqual([
      ['a', ['b']],
      ['c', []],
    ]);
  });

  it('lists the threads, marks the active one and the resolved one', () => {
    mount();
    const threads = screen.getAllByTestId('office-comment-thread');
    expect(threads).toHaveLength(2);
    expect(threads[0]).toHaveAttribute('aria-current', 'true');
    expect(within(threads[0]!).getByText('A reply')).toBeInTheDocument();
    expect(within(threads[1]!).getByText('Resolved')).toBeInTheDocument();
    expect(within(threads[1]!).getByRole('button', { name: 'Reopen' })).toBeInTheDocument();
  });

  it('goes to the anchor, resolves and deletes', () => {
    const h = mount();
    fireEvent.click(screen.getByRole('button', { name: 'Go to the comment of Ada' }));
    expect(h.onGo).toHaveBeenCalledWith('a');
    fireEvent.click(screen.getAllByRole('button', { name: 'Resolve' })[0]!);
    expect(h.onToggleDone).toHaveBeenCalledWith('a');
    fireEvent.click(screen.getAllByRole('button', { name: 'Delete' })[0]!);
    expect(h.onDelete).toHaveBeenCalledWith('a');
    fireEvent.click(screen.getByRole('button', { name: 'Delete the reply of Bob' }));
    expect(h.onDelete).toHaveBeenCalledWith('b');
  });

  it('takes a reply with the button or Ctrl+Enter, and drops it on Escape', () => {
    const h = mount();
    fireEvent.click(screen.getAllByRole('button', { name: 'Reply' })[0]!);
    const box = screen.getByRole('textbox', { name: 'Reply' });
    fireEvent.change(box, { target: { value: '  thanks  ' } });
    fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true });
    expect(h.onReply).toHaveBeenCalledWith('a', 'thanks');
    expect(screen.queryByRole('textbox', { name: 'Reply' })).toBeNull();

    fireEvent.click(screen.getAllByRole('button', { name: 'Reply' })[0]!);
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Reply' }), { key: 'Escape' });
    expect(screen.queryByRole('textbox', { name: 'Reply' })).toBeNull();
    expect(h.onClose).not.toHaveBeenCalled();
  });

  it('asks for a new comment and submits its text', () => {
    const h = mount({ composing: true });
    const box = screen.getByRole('textbox', { name: 'New comment' });
    expect(screen.getByRole('button', { name: 'Comment' })).toBeDisabled();
    fireEvent.change(box, { target: { value: 'Fix this' } });
    fireEvent.click(screen.getByRole('button', { name: 'Comment' }));
    expect(h.onSubmitNew).toHaveBeenCalledWith('Fix this');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(h.onCancelCompose).toHaveBeenCalled();
  });

  it('offers the new comment only when there is something to comment on', () => {
    const h = mount({ canCompose: false });
    expect(screen.getByTestId('office-comments-pane-new')).toBeDisabled();
    expect(h.onCompose).not.toHaveBeenCalled();
  });

  it('leaves out every way to write when the document is read-only', () => {
    mount({ readOnly: true });
    expect(screen.queryByRole('button', { name: 'Reply' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete' })).toBeNull();
    expect(screen.queryByTestId('office-comments-pane-new')).toBeNull();
    expect(screen.getByText('First\nsecond line', { normalizer: (s) => s })).toBeInTheDocument();
  });

  it('closes with Escape and says when there are no comments', () => {
    const h = mount({ comments: [] });
    expect(screen.getByText('No comments.')).toBeInTheDocument();
    fireEvent.keyDown(screen.getByTestId('office-comments-pane'), { key: 'Escape' });
    expect(h.onClose).toHaveBeenCalled();
  });
});
