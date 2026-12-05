// The paged preview of the document (ADR-0083, decision 4): a read-only view of the pages as the layout makes them, with the
// headers, footers, notes at the bottom of the page and the columns, at the size of the paper of each section. It is drawn
// from the same PageMap as the editor's cuts and the print, so the three agree.
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { OfficeToolbar, ToolButton, ToolGroup } from '../office/ui/OfficeToolbar';
import { Icon } from '../shell/icons';
import { buildPages, resolveImages, type PagesContext } from './layout/pages';
import type { ImageStore } from './session';

interface Props {
  /** What to draw; null while the layout is being made. */
  ctx: PagesContext | null;
  images: ImageStore | null;
  zoom: number;
  onClose: () => void;
}

export function PagePreview({ ctx, images, zoom, onClose }: Props) {
  const { t } = useTranslation();
  const box = useRef<HTMLDivElement>(null);
  const scroll = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    let alive = true;
    if (!ctx) {
      el.replaceChildren();
      return;
    }
    const pages = buildPages(ctx);
    const total = ctx.map.pages.length;
    pages.querySelectorAll<HTMLElement>('.td-pg').forEach((p, i) => {
      p.setAttribute('role', 'group');
      p.setAttribute('aria-label', t('office.textdoc.preview.page', { n: i + 1, count: total }));
    });
    el.replaceChildren(pages);
    if (images) void resolveImages(el, images, () => alive);
    return () => {
      alive = false;
    };
  }, [ctx, images, t]);

  // the preview takes the keyboard when it opens, so Escape closes it
  useEffect(() => {
    scroll.current?.focus();
  }, []);

  return (
    <div className="td-main td-preview" data-testid="textdoc-preview-view">
      <div className="td-preview-col">
        <OfficeToolbar label={t('office.textdoc.preview.toolbar')} className="td-preview-bar">
          <ToolGroup>
            <ToolButton
              label={t('office.textdoc.preview.close')}
              keepSelection={false}
              testId="textdoc-preview-close"
              onClick={onClose}
            >
              <Icon name="close" size={16} />
            </ToolButton>
            <span className="muted" data-testid="textdoc-preview-count" aria-live="polite">
              {ctx ? t('office.textdoc.pages', { count: ctx.map.pages.length }) : '…'}
            </span>
          </ToolGroup>
        </OfficeToolbar>
        <div
          className="td-scroll"
          ref={scroll}
          tabIndex={0}
          role="region"
          aria-label={t('office.textdoc.preview.label')}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.preventDefault();
              onClose();
            }
          }}
        >
          <div className="td-zoom" style={{ zoom: zoom / 100 }}>
            <div ref={box} data-testid="textdoc-preview" />
          </div>
        </div>
      </div>
    </div>
  );
}
