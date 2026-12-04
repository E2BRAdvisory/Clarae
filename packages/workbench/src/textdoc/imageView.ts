// The node view of a picture: the <img> shows a blob: URL read through the session (the file's
// bytes never reach the page any other way), and keeps the size of the node in points.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { NodeView } from '@milkdown/kit/prose/view';
import { ptToPx } from './schema';
import type { ImageStore } from './session';

export class ImageView implements NodeView {
  readonly dom: HTMLImageElement;
  private rId: string | null = null;
  private gone = false;

  constructor(
    private node: PMNode,
    private readonly images: ImageStore,
  ) {
    this.dom = document.createElement('img');
    this.dom.className = 'td-image';
    this.dom.draggable = true;
    this.paint();
  }

  private paint(): void {
    const { rId, width, height, alt } = this.node.attrs as {
      rId: string | null;
      width: number;
      height: number;
      alt: string | null;
    };
    this.dom.alt = alt ?? '';
    // The CSSOM: the CSP forbids a style attribute.
    this.dom.style.width = width > 0 ? ptToPx(width) + 'px' : '';
    this.dom.style.height = height > 0 ? ptToPx(height) + 'px' : '';
    if (rId === this.rId) return;
    this.rId = rId;
    this.dom.classList.remove('td-image-missing');
    if (!rId) {
      this.dom.classList.add('td-image-missing');
      return;
    }
    void this.images.get(rId).then(
      (url) => {
        if (!this.gone && this.rId === rId) this.dom.src = url;
      },
      () => {
        if (!this.gone && this.rId === rId) this.dom.classList.add('td-image-missing');
      },
    );
  }

  update(node: PMNode): boolean {
    if (node.type !== this.node.type) return false;
    this.node = node;
    this.paint();
    return true;
  }

  destroy(): void {
    this.gone = true;
  }
}
