// What each deck command (deck:<action>, controller.ts) does and when it applies: the same for the palette,
// the hotkeys and the toolbar. It reads the selection of the tab's store and calls the actions; the few
// that open something in the view (the file chooser of "Change picture") go through `ui`.
import { canGroup } from './arrange';
import type { DeckActions } from './actions';
import { DECK_VIEW_ACTIONS, type DeckAction } from './controller';
import { isChart } from './chartOps';
import { isMedia, type MediaKind } from './mediaOps';
import { takesText } from './model';
import type { DeckStore } from './store';
import { canMerge, normalizeRange } from './tableOps';

export interface DeckUi {
  /** Opens the file chooser that replaces the image of the selected picture. */
  pickPicture(): void;
  /** Opens the comments pane with a new comment being written. */
  compose(): void;
  /** Opens the file chooser of a video or a sound to embed. */
  pickMedia(kind: MediaKind): void;
}

/** Whether the action applies now (the selection, the view); `readOnly` is the presentation's state. */
export function canDeckAction(ds: DeckStore, a: DeckAction, readOnly: boolean): boolean {
  const s = ds.store.getState();
  const slide = s.deck.slides.find((x) => x.id === s.slideId);
  const picked = slide ? slide.shapes.filter((x) => s.selection.includes(x.id)) : [];
  // the options of a media can be looked at in a read-only presentation; the action needs a media selected
  if (a === 'media-options') return picked.some(isMedia);
  if (a === 'chart-options') return picked.filter(isChart).length === 1;
  if (DECK_VIEW_ACTIONS.has(a)) return true;
  if (readOnly) return false;
  const textual = s.editing !== null || picked.some((x) => takesText(x) && x.text);
  const one = picked.length === 1 ? picked[0] : undefined;
  const table = one?.kind === 'table' ? one.table : undefined;
  switch (a) {
    case 'bold':
    case 'italic':
    case 'underline':
    case 'strike':
    case 'size-up':
    case 'size-down':
    case 'align-left':
    case 'align-center':
    case 'align-right':
    case 'align-justify':
    case 'bullets':
    case 'numbering':
    case 'indent-more':
    case 'indent-less':
    case 'clear-format':
      return textual;
    case 'arrange-align-left':
    case 'arrange-align-center':
    case 'arrange-align-right':
    case 'arrange-align-top':
    case 'arrange-align-middle':
    case 'arrange-align-bottom':
    case 'arrange-front':
    case 'arrange-forward':
    case 'arrange-backward':
    case 'arrange-back':
    case 'arrange-flip-h':
    case 'arrange-flip-v':
      return picked.length >= 1;
    case 'arrange-distribute-h':
    case 'arrange-distribute-v':
      return picked.length >= 3;
    case 'arrange-group':
      return picked.length >= 2 && picked.every(canGroup);
    case 'arrange-ungroup':
      return picked.some((x) => x.kind === 'group');
    case 'picture-change':
    case 'picture-crop':
      return !!one && one.kind === 'picture';
    case 'insert-video':
    case 'insert-audio':
    case 'insert-chart':
    case 'comment-new':
    case 'insert-textbox':
    case 'insert-table':
    case 'slide-hide':
    case 'slide-layout':
    case 'slide-reset':
    case 'slide-background':
      return !!slide;
    case 'table-merge':
      return (
        !!table &&
        canMerge(
          table,
          s.cells && s.cells.shapeId === one!.id
            ? normalizeRange(s.cells.range)
            : { r1: 0, c1: 0, r2: table.rows.length - 1, c2: table.cols.length - 1 },
        )
      );
    case 'table-split':
    case 'table-row-add':
    case 'table-column-add':
      return !!table;
    case 'table-row-delete':
      return !!table && table.rows.length > 1;
    case 'table-column-delete':
      return !!table && table.cols.length > 1;
    default:
      return false;
  }
}

export function runDeckAction(
  ds: DeckStore,
  actions: DeckActions,
  a: DeckAction,
  ui: DeckUi,
): void {
  switch (a) {
    case 'bold':
    case 'italic':
    case 'underline':
    case 'strike':
      return actions.toggleMark(a);
    case 'size-up':
      return actions.bumpSize(200);
    case 'size-down':
      return actions.bumpSize(-200);
    case 'align-left':
      return actions.setAlign('left');
    case 'align-center':
      return actions.setAlign('center');
    case 'align-right':
      return actions.setAlign('right');
    case 'align-justify':
      return actions.setAlign('justify');
    case 'bullets':
      return actions.setBullet('char');
    case 'numbering':
      return actions.setBullet('auto');
    case 'indent-more':
      return actions.indent(1);
    case 'indent-less':
      return actions.indent(-1);
    case 'clear-format':
      return actions.clearFormat();
    case 'arrange-align-left':
      return actions.align('left');
    case 'arrange-align-center':
      return actions.align('center');
    case 'arrange-align-right':
      return actions.align('right');
    case 'arrange-align-top':
      return actions.align('top');
    case 'arrange-align-middle':
      return actions.align('middle');
    case 'arrange-align-bottom':
      return actions.align('bottom');
    case 'arrange-distribute-h':
      return actions.distribute('horizontal');
    case 'arrange-distribute-v':
      return actions.distribute('vertical');
    case 'arrange-front':
      return actions.zOrder('front');
    case 'arrange-forward':
      return actions.zOrder('forward');
    case 'arrange-backward':
      return actions.zOrder('backward');
    case 'arrange-back':
      return actions.zOrder('back');
    case 'arrange-group':
      return actions.group();
    case 'arrange-ungroup':
      return actions.ungroup();
    case 'arrange-flip-h':
      return actions.flip('h');
    case 'arrange-flip-v':
      return actions.flip('v');
    case 'insert-textbox':
      return actions.addTextbox();
    case 'insert-table':
      return actions.addTable();
    case 'picture-change':
      return ui.pickPicture();
    case 'picture-crop':
      return actions.toggleCropping();
    case 'insert-video':
      return ui.pickMedia('video');
    case 'insert-audio':
      return ui.pickMedia('audio');
    case 'media-options':
    case 'chart-options':
      return ds.setPane('format');
    case 'insert-chart':
      return actions.addChart();
    case 'master-view':
      return ds.setView(ds.store.getState().view === 'master' ? 'normal' : 'master');
    case 'comment-new':
      return ui.compose();
    case 'comments-pane': {
      const pane = ds.store.getState().pane;
      return ds.setPane(pane === 'comments' ? 'none' : 'comments');
    }
    case 'design-pane': {
      const pane = ds.store.getState().pane;
      return ds.setPane(pane === 'design' ? 'none' : 'design');
    }
    case 'format-pane': {
      const pane = ds.store.getState().pane;
      return ds.setPane(pane === 'format' ? 'none' : 'format');
    }
    case 'selection-pane': {
      const pane = ds.store.getState().pane;
      return ds.setPane(pane === 'selection' ? 'none' : 'selection');
    }
    case 'slide-hide':
      return actions.toggleHidden();
    case 'slide-layout':
    case 'slide-background':
      // both are edited on the slide itself: the format pane with nothing selected
      ds.select([]);
      ds.setView('normal');
      return ds.setPane('format');
    case 'slide-reset':
      return actions.resetSlide();
    case 'view-sorter':
      return ds.setView(ds.store.getState().view === 'sorter' ? 'normal' : 'sorter');
    case 'view-normal':
      return ds.setView('normal');
    case 'master-close':
      return ds.setView('normal');
    case 'layout-add':
    case 'layout-duplicate':
    case 'layout-rename':
    case 'layout-delete':
    case 'layout-move-up':
    case 'layout-move-down':
    case 'placeholder-add':
    case 'master-text-styles':
      return; // the schema view's own: DeckView hands them to it
    case 'table-merge':
      return actions.mergeCells();
    case 'table-split':
      return actions.splitCells();
    case 'table-row-add':
      return actions.insertRow(true);
    case 'table-column-add':
      return actions.insertColumn(true);
    case 'table-row-delete':
      return actions.deleteRow();
    case 'table-column-delete':
      return actions.deleteColumn();
  }
}
