// The comments pane of the deck (ADR-0080, M45): the shared CommentsPane over the comments of the slide in front.
// A click on a thread goes to what it is anchored to (the shape is selected); the pins on the slide
// (Stage.tsx) open the pane on their thread. The changes are undoable steps of the deck (actions.ts).
import { useCallback } from 'react';
import { useStore } from 'zustand';
import { dialog } from '../ui/dialogs';
import { CommentsPane } from '../office/ui/CommentsPane';
import type { DeckActions } from './actions';
import { commentsOf } from './comments';
import type { DeckStore } from './store';

export function DeckComments({
  ds,
  actions,
  readOnly,
  composing,
  setComposing,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
  composing: boolean;
  setComposing: (on: boolean) => void;
}) {
  const slideId = useStore(ds.store, (s) => s.slideId);
  const deck = useStore(ds.store, (s) => s.deck);
  const active = useStore(ds.store, (s) => s.activeComment);
  const slide = deck.slides.find((s) => s.id === slideId);
  const comments = commentsOf(slide);
  const fail = useCallback((e: unknown): void => void dialog.error(e), []);
  return (
    <CommentsPane
      testId="deck-comments-pane"
      comments={comments}
      activeId={active}
      readOnly={readOnly}
      composing={composing && !readOnly}
      canCompose={!!slide}
      onCompose={() => setComposing(true)}
      onCancelCompose={() => setComposing(false)}
      onSubmitNew={(text) => {
        void actions
          .addComment(text)
          .then((id) => {
            if (id === null) return;
            setComposing(false);
            ds.setActiveComment(id);
          })
          .catch(fail);
      }}
      onReply={(parentId, text) => {
        void actions.addComment(text, parentId).catch(fail);
      }}
      onToggleDone={(id) => actions.toggleCommentDone(id)}
      onDelete={(id) => {
        if (active === id) ds.setActiveComment(null);
        actions.deleteComment(id);
      }}
      onGo={(id) => {
        ds.setActiveComment(id);
        const shapeId = comments.find((c) => c.id === id)?.anchor?.shapeId;
        if (shapeId && slide?.shapes.some((s) => s.id === shapeId)) ds.select([shapeId]);
      }}
      onClose={() => {
        setComposing(false);
        ds.setPane('none');
      }}
    />
  );
}
