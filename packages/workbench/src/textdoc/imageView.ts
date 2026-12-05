// The node view of a picture: the <img> shows a blob: URL read through the session (the file's
// bytes never reach the page any other way), and keeps the size of the node in points. A selected
// picture has four corner handles: dragging one resizes it keeping the proportions, and Shift gives a
// free resize (ADR-0080). The size goes back to the node once, when the drag ends (one undo step).
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { NodeSelection } from '@milkdown/kit/prose/state';
import type { EditorView, NodeView } from '@milkdown/kit/prose/view';
import { ptToPx } from './schema';
import type { ImageStore } from './session';

/** The smallest and the largest a picture can be made (points). */
export const MIN_SIZE = 8;
export const MAX_SIZE = 1584;

const HANDLES = ['nw', 'ne', 'sw', 'se'] as const;
type Handle = (typeof HANDLES)[number];

const clamp = (v: number): number => Math.min(MAX_SIZE, Math.max(MIN_SIZE, v));

/**
 * The size of a picture dragged by a corner. `dx` and `dy` are the distance of the pointer from where it
 * went down, in points on the page (the zoom already taken out); the corner that is dragged decides the
 * sign. Proportional (the default) follows the larger change and keeps the ratio; free follows both.
 */
export function resizedSize(
  start: { width: number; height: number },
  handle: Handle,
  dx: number,
  dy: number,
  free: boolean,
): { width: number; height: number } {
  const sx = handle.endsWith('e') ? 1 : -1;
  const sy = handle.startsWith('s') ? 1 : -1;
  let width = start.width + sx * dx;
  let height = start.height + sy * dy;
  if (!free && start.width > 0 && start.height > 0) {
    const ratio = start.height / start.width;
    // the axis that moved further (relative to the size) leads
    const byWidth = Math.abs(sx * dx) / start.width >= Math.abs(sy * dy) / start.height;
    if (!byWidth) width = height / ratio;
    // a limit on one axis limits both, so the ratio survives
    const lo = Math.max(MIN_SIZE, MIN_SIZE / ratio);
    const hi = Math.min(MAX_SIZE, MAX_SIZE / ratio);
    width = Math.min(hi, Math.max(lo, width));
    height = width * ratio;
  }
  return { width: Math.round(clamp(width) * 10) / 10, height: Math.round(clamp(height) * 10) / 10 };
}

export class ImageView implements NodeView {
  readonly dom: HTMLElement;
  private readonly img: HTMLImageElement;
  private handles: HTMLElement[] = [];
  private rId: string | null = null;
  private gone = false;
  private stopDrag: (() => void) | null = null;

  constructor(
    private node: PMNode,
    private readonly images: ImageStore,
    private readonly view?: EditorView,
    private readonly getPos?: () => number | undefined,
  ) {
    this.dom = document.createElement('span');
    this.dom.className = 'td-image-wrap';
    this.img = document.createElement('img');
    this.img.className = 'td-image';
    this.img.draggable = true;
    this.dom.append(this.img);
    this.paint();
  }

  /** The <img> (for the tests and the export). */
  get image(): HTMLImageElement {
    return this.img;
  }

  private paint(): void {
    const { rId, width, height, alt } = this.node.attrs as {
      rId: string | null;
      width: number;
      height: number;
      alt: string | null;
    };
    this.img.alt = alt ?? '';
    // The CSSOM: the CSP forbids a style attribute.
    this.img.style.width = width > 0 ? ptToPx(width) + 'px' : '';
    this.img.style.height = height > 0 ? ptToPx(height) + 'px' : '';
    if (rId === this.rId) return;
    this.rId = rId;
    this.img.classList.remove('td-image-missing');
    if (!rId) {
      this.img.classList.add('td-image-missing');
      return;
    }
    void this.images.get(rId).then(
      (url) => {
        if (!this.gone && this.rId === rId) this.img.src = url;
      },
      () => {
        if (!this.gone && this.rId === rId) this.img.classList.add('td-image-missing');
      },
    );
  }

  selectNode(): void {
    this.dom.classList.add('ProseMirror-selectednode');
    if (!this.view?.editable || !this.getPos || this.handles.length > 0) return;
    this.handles = HANDLES.map((h) => {
      const el = document.createElement('span');
      el.className = `td-image-handle td-image-handle-${h}`;
      el.setAttribute('data-handle', h);
      el.setAttribute('contenteditable', 'false');
      el.addEventListener('pointerdown', (e) => this.begin(e, h));
      this.dom.append(el);
      return el;
    });
  }

  deselectNode(): void {
    this.dom.classList.remove('ProseMirror-selectednode');
    this.stopDrag?.();
    this.handles.forEach((h) => h.remove());
    this.handles = [];
  }

  private begin(e: PointerEvent, handle: Handle): void {
    if (e.button !== 0 || !this.view || !this.getPos) return;
    e.preventDefault();
    e.stopPropagation();
    const attrs = this.node.attrs as { width: number; height: number };
    const rect = this.img.getBoundingClientRect();
    const px = ptToPx(1);
    // CSS zoom scales the page: a pixel of the screen is 1/scale of a pixel of the page
    const scale = this.img.offsetWidth > 0 ? rect.width / this.img.offsetWidth : 1;
    const start = {
      width: attrs.width > 0 ? attrs.width : rect.width / (scale || 1) / px,
      height: attrs.height > 0 ? attrs.height : rect.height / (scale || 1) / px,
    };
    const x0 = e.clientX;
    const y0 = e.clientY;
    let size = { ...start };
    const move = (ev: PointerEvent): void => {
      size = resizedSize(
        start,
        handle,
        (ev.clientX - x0) / (scale || 1) / px,
        (ev.clientY - y0) / (scale || 1) / px,
        ev.shiftKey,
      );
      this.img.style.width = ptToPx(size.width) + 'px';
      this.img.style.height = ptToPx(size.height) + 'px';
    };
    const up = (): void => {
      this.stopDrag?.();
      const pos = this.getPos?.();
      if (pos === undefined || !this.view) return;
      if (size.width !== start.width || size.height !== start.height) {
        const tr = this.view.state.tr.setNodeMarkup(pos, undefined, {
          ...this.node.attrs,
          ...size,
        });
        // the picture stays selected (its handles are where the next drag starts)
        this.view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, pos)));
      }
    };
    document.addEventListener('pointermove', move);
    document.addEventListener('pointerup', up);
    document.addEventListener('pointercancel', up);
    this.stopDrag = () => {
      document.removeEventListener('pointermove', move);
      document.removeEventListener('pointerup', up);
      document.removeEventListener('pointercancel', up);
      this.stopDrag = null;
    };
  }

  update(node: PMNode): boolean {
    if (node.type !== this.node.type) return false;
    this.node = node;
    this.paint();
    return true;
  }

  stopEvent(e: Event): boolean {
    // the handles are ours: the editor must not treat their events as a click on the picture
    return (e.target as Element | null)?.classList?.contains('td-image-handle') ?? false;
  }

  ignoreMutation(): boolean {
    return true;
  }

  destroy(): void {
    this.gone = true;
    this.stopDrag?.();
  }
}
