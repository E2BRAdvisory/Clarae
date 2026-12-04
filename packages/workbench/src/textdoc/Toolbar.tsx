// The toolbar of the document editor. It only reads the toolbar state of the editor and calls
// commands through run(): the buttons keep the selection (mousedown does not take the focus).
import { useRef, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { Command } from '@milkdown/kit/prose/state';
import type { OfficeModel } from '../app/api';
import { Icon, type IconName } from '../shell/icons';
import {
  decreaseIndent,
  increaseIndent,
  insertPageBreak,
  insertTable,
  setAlign,
  setColor,
  setFontSize,
  setParagraphStyle,
  toggleBold,
  toggleItalic,
  toggleList,
  toggleStrike,
  toggleUnderline,
  type ToolbarState,
} from './editing';
import { ALIGNS, type Align } from './schema';
import {
  addColumnAfter,
  addRowAfter,
  deleteColumn,
  deleteRow,
  deleteTable,
} from '@milkdown/kit/prose/tables';
import { redo, undo } from '@milkdown/kit/prose/history';

export const ZOOMS = [50, 75, 100, 125, 150, 200] as const;
const SIZES = [8, 9, 10, 10.5, 11, 12, 14, 16, 18, 20, 24, 28, 36, 48, 72];

interface Props {
  ui: ToolbarState;
  styles: readonly OfficeModel.DocxStyle[];
  disabled: boolean;
  zoom: number;
  pages: number;
  run: (cmd: Command) => void;
  onLink: () => void;
  onImage: (file: File) => void;
  onZoom: (zoom: number) => void;
}

/** The styles the gallery offers: the paragraph styles, the default first, then headings by level. */
export function galleryStyles(styles: readonly OfficeModel.DocxStyle[]): OfficeModel.DocxStyle[] {
  const rank = (s: OfficeModel.DocxStyle): number => (s.default ? 0 : s.heading ? s.heading : 10);
  return styles
    .filter((s) => s.kind === 'paragraph')
    .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

/** The gallery entry that describes a block: its style, else the default (or the heading of its level). */
export function styleValue(ui: ToolbarState, styles: readonly OfficeModel.DocxStyle[]): string {
  if (ui.style) return ui.style;
  if (ui.headingLevel > 0) return styles.find((s) => s.heading === ui.headingLevel)?.id ?? '';
  return styles.find((s) => s.default && s.kind === 'paragraph')?.id ?? '';
}

export function Toolbar({
  ui,
  styles,
  disabled,
  zoom,
  pages,
  run,
  onLink,
  onImage,
  onZoom,
}: Props) {
  const { t } = useTranslation();
  const file = useRef<HTMLInputElement>(null);
  const gallery = galleryStyles(styles);
  const current = styleValue(ui, styles);
  const noFocusLoss = (e: { preventDefault: () => void }): void => e.preventDefault();

  const btn = (
    label: string,
    icon: IconName | null,
    onClick: () => void,
    opts: { pressed?: boolean; off?: boolean; text?: ReactNode } = {},
  ) => (
    <button
      type="button"
      className="tb-btn"
      title={label}
      aria-label={label}
      {...(opts.pressed !== undefined ? { 'aria-pressed': opts.pressed } : {})}
      disabled={disabled || (opts.off ?? false)}
      onMouseDown={noFocusLoss}
      onClick={onClick}
    >
      {icon ? <Icon name={icon} size={16} /> : opts.text}
    </button>
  );

  return (
    <div
      className="editor-toolbar td-toolbar"
      role="toolbar"
      aria-label={t('office.textdoc.toolbar')}
    >
      <span className="tb-group">
        {btn(t('office.textdoc.undo'), 'undo', () => run(undo), { off: !ui.canUndo })}
        {btn(t('office.textdoc.redo'), 'redo', () => run(redo), { off: !ui.canRedo })}
      </span>
      <span className="tb-group">
        <select
          aria-label={t('office.textdoc.style')}
          value={current}
          disabled={disabled}
          onChange={(e) => {
            const s = styles.find((x) => x.id === e.target.value);
            if (s) run(setParagraphStyle(s.id, s.heading ?? 0, s.default ?? false));
          }}
        >
          {current !== '' && !gallery.some((s) => s.id === current) && (
            <option value={current}>{current}</option>
          )}
          {current === '' && <option value="">{t('office.textdoc.noStyle')}</option>}
          {gallery.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
        <select
          aria-label={t('office.textdoc.fontSize')}
          value={String(ui.fontSize)}
          disabled={disabled}
          onChange={(e) => run(setFontSize(Number(e.target.value) || null))}
        >
          <option value="0">{t('office.textdoc.sizeDefault')}</option>
          {ui.fontSize > 0 && !SIZES.includes(ui.fontSize) && (
            <option value={String(ui.fontSize)}>{ui.fontSize}</option>
          )}
          {SIZES.map((s) => (
            <option key={s} value={String(s)}>
              {s}
            </option>
          ))}
        </select>
      </span>
      <span className="tb-group">
        {btn(t('office.textdoc.bold'), 'bold', () => run(toggleBold), { pressed: ui.bold })}
        {btn(t('office.textdoc.italic'), 'italic', () => run(toggleItalic), { pressed: ui.italic })}
        {btn(t('office.textdoc.underline'), 'underline', () => run(toggleUnderline), {
          pressed: ui.underline,
        })}
        {btn(t('office.textdoc.strike'), 'strike', () => run(toggleStrike), { pressed: ui.strike })}
        <input
          type="color"
          className="td-color-input"
          aria-label={t('office.textdoc.color')}
          title={t('office.textdoc.color')}
          value={'#' + (ui.color || '000000').toLowerCase()}
          disabled={disabled}
          onChange={(e) => run(setColor(e.target.value))}
        />
        {btn(t('office.textdoc.noColor'), 'noColor', () => run(setColor(null)), {
          off: ui.color === '',
        })}
      </span>
      <span className="tb-group">
        <select
          aria-label={t('office.textdoc.align')}
          value={ui.align}
          disabled={disabled}
          onChange={(e) => run(setAlign(e.target.value as Align))}
        >
          {ALIGNS.map((a) => (
            <option key={a} value={a}>
              {t(`office.textdoc.aligns.${a}`)}
            </option>
          ))}
        </select>
        {btn(t('office.textdoc.bullets'), 'bullet', () => run(toggleList('bullet')), {
          pressed: ui.list === 'bullet',
        })}
        {btn(t('office.textdoc.numbered'), 'numbered', () => run(toggleList('ordered')), {
          pressed: ui.list === 'ordered',
        })}
        {btn(t('office.textdoc.outdent'), 'back', () => run(decreaseIndent))}
        {btn(t('office.textdoc.indent'), 'forward', () => run(increaseIndent))}
      </span>
      <span className="tb-group">
        {btn(t('office.textdoc.link'), 'link', onLink, { pressed: ui.link !== null })}
        <button
          type="button"
          className="tb-btn"
          title={t('office.textdoc.image')}
          aria-label={t('office.textdoc.image')}
          disabled={disabled}
          onMouseDown={noFocusLoss}
          onClick={() => file.current?.click()}
        >
          <Icon name="image" size={16} />
        </button>
        <input
          ref={file}
          type="file"
          hidden
          accept="image/png,image/jpeg,image/gif,image/bmp,image/tiff"
          data-testid="textdoc-image"
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = '';
            if (f) onImage(f);
          }}
        />
        {btn(t('office.textdoc.table'), 'table', () => run(insertTable()), { off: ui.inTable })}
        {btn(t('office.textdoc.pageBreakInsert'), 'separator', () => run(insertPageBreak))}
      </span>
      {ui.inTable && (
        <span className="tb-group" role="group" aria-label={t('office.textdoc.tableTools')}>
          {btn(t('office.textdoc.rowAdd'), null, () => run(addRowAfter), {
            text: t('office.textdoc.rowAddShort'),
          })}
          {btn(t('office.textdoc.rowDelete'), null, () => run(deleteRow), {
            text: t('office.textdoc.rowDeleteShort'),
          })}
          {btn(t('office.textdoc.columnAdd'), null, () => run(addColumnAfter), {
            text: t('office.textdoc.columnAddShort'),
          })}
          {btn(t('office.textdoc.columnDelete'), null, () => run(deleteColumn), {
            text: t('office.textdoc.columnDeleteShort'),
          })}
          {btn(t('office.textdoc.tableDelete'), 'delete', () => run(deleteTable))}
        </span>
      )}
      <span className="tb-group td-zoom">
        <button
          type="button"
          className="tb-btn"
          title={t('office.textdoc.zoomOut')}
          aria-label={t('office.textdoc.zoomOut')}
          disabled={zoom <= ZOOMS[0]}
          onClick={() => onZoom(ZOOMS[Math.max(0, ZOOMS.findIndex((z) => z >= zoom) - 1)] ?? zoom)}
        >
          <Icon name="zoomOut" size={16} />
        </button>
        <span aria-live="off">{zoom}%</span>
        <button
          type="button"
          className="tb-btn"
          title={t('office.textdoc.zoomIn')}
          aria-label={t('office.textdoc.zoomIn')}
          disabled={zoom >= (ZOOMS[ZOOMS.length - 1] ?? zoom)}
          onClick={() => onZoom(ZOOMS.find((z) => z > zoom) ?? zoom)}
        >
          <Icon name="zoomIn" size={16} />
        </button>
        <span className="muted td-pages">{t('office.textdoc.pages', { count: pages })}</span>
      </span>
    </div>
  );
}
