// The toolbar of the document editor. It only reads the toolbar state of the editor and calls
// commands through run(): the buttons keep the selection (mousedown does not take the focus). The text
// formatting row is the shared TextFormatBar's groups (office/ui/TextFormatBar.tsx).
import { useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { Command } from '@milkdown/kit/prose/state';
import type { OfficeModel } from '../app/api';
import { TextFormatGroups, type TextFormatActions } from '../office/ui/TextFormatBar';
import {
  OfficeToolbar,
  ToolButton,
  ToolGroup,
  ToolPopover,
  ToolSelect,
  usePopoverClose,
} from '../office/ui/OfficeToolbar';
import { Icon, type IconName } from '../shell/icons';
import type { TextDocAction } from './controller';
import {
  decreaseIndent,
  increaseIndent,
  insertPageBreak,
  insertTable,
  setAlign,
  setColor,
  setParagraphStyle,
  toggleBold,
  toggleItalic,
  toggleList,
  toggleStrike,
  toggleUnderline,
  type ToolbarState,
} from './editing';
import {
  COMMON_FONTS,
  FONT_SIZES,
  bumpFontSize,
  clearFormatting,
  linesOf,
  setFontFamily,
  setHighlight,
  setLineSpacing,
  setParagraphSpace,
  toggleKeepLines,
  toggleKeepNext,
  togglePageBreakBefore,
  toggleSub,
  toggleSup,
  type ParagraphInfo,
} from './format';
import { setFontSize } from './editing';
import { addRowAfter, deleteRow, insertColumnAfter, removeColumn } from './tables';
import { deleteTable } from '@milkdown/kit/prose/tables';
import { redo, undo } from '@milkdown/kit/prose/history';

export const ZOOMS = [50, 75, 100, 125, 150, 200] as const;

/** What the toolbar shows about a table the cursor is in. */
export interface TableInfo {
  canMerge: boolean;
  canSplit: boolean;
  headerRow: boolean;
}

/** What it shows about a selected picture. */
export interface ImageInfo {
  /** Points. */
  width: number;
  height: number;
  alt: string;
}

interface Props {
  ui: ToolbarState;
  styles: readonly OfficeModel.DocxStyle[];
  /** The fonts the font selector offers besides the common ones (those the document uses). */
  documentFonts: readonly string[];
  paragraph: ParagraphInfo;
  table: TableInfo;
  image: ImageInfo | null;
  /** The side pane that is open. */
  pane: 'styles' | 'outline' | 'comments' | 'revisions' | null;
  /** What the review buttons show: the switch, the counts. */
  review: { tracking: boolean; markup: 'all' | 'final'; comments: number; revisions: number };
  disabled: boolean;
  /** The paged preview is open. */
  preview: boolean;
  /** A header or footer is being edited: the engine does not take pictures there. */
  imageBlocked: boolean;
  zoom: number;
  pages: number;
  run: (cmd: Command) => void;
  /** A document action (the commands of commands.ts), for what needs the editor's state or a dialog. */
  act: (a: TextDocAction) => void;
  onLink: () => void;
  onImage: (file: File) => void;
  onImageWidth: (points: number) => void;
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

/** The fonts of the selector: the common ones and the ones the document uses, without repeats. */
export function fontList(used: readonly string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const f of [...COMMON_FONTS, ...used]) {
    const k = f.toLowerCase();
    if (!seen.has(k)) {
      seen.add(k);
      out.push(f);
    }
  }
  return out.sort((a, b) => a.localeCompare(b));
}

const LINE_CHOICES = [1, 1.15, 1.5, 2] as const;

function ParagraphMenu({
  paragraph,
  disabled,
  run,
  act,
}: {
  paragraph: ParagraphInfo;
  disabled: boolean;
  run: (cmd: Command) => void;
  act: (a: TextDocAction) => void;
}) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  const lines = linesOf(paragraph.spacing);
  const sp = paragraph.spacing;
  return (
    <div className="td-para-menu">
      <ToolSelect
        label={t('office.textdoc.para.lineSpacing')}
        value={
          lines !== null && (LINE_CHOICES as readonly number[]).includes(lines) ? String(lines) : ''
        }
        disabled={disabled}
        onChange={(v) => {
          if (v !== '') run(setLineSpacing({ kind: 'lines', value: Number(v) }));
        }}
      >
        {(lines === null || !(LINE_CHOICES as readonly number[]).includes(lines)) && (
          <option value="">{t('office.textdoc.para.lineCustom')}</option>
        )}
        {LINE_CHOICES.map((l) => (
          <option key={l} value={String(l)}>
            {t('office.textdoc.para.lineOption', { value: l })}
          </option>
        ))}
      </ToolSelect>
      <button
        type="button"
        disabled={disabled}
        onClick={() => run(setParagraphSpace((sp?.before ?? 0) > 0 ? 0 : 12, undefined))}
      >
        {(sp?.before ?? 0) > 0
          ? t('office.textdoc.para.removeBefore')
          : t('office.textdoc.para.addBefore')}
      </button>
      <button
        type="button"
        disabled={disabled}
        onClick={() => run(setParagraphSpace(undefined, (sp?.after ?? 0) > 0 ? 0 : 12))}
      >
        {(sp?.after ?? 0) > 0
          ? t('office.textdoc.para.removeAfter')
          : t('office.textdoc.para.addAfter')}
      </button>
      {(
        [
          ['keepNext', paragraph.keepNext, toggleKeepNext],
          ['keepLines', paragraph.keepLines, toggleKeepLines],
          ['pageBreakBefore', paragraph.pageBreakBefore, togglePageBreakBefore],
        ] as const
      ).map(([key, on, cmd]) => (
        <label key={key} className="td-check">
          <input type="checkbox" checked={on} disabled={disabled} onChange={() => run(cmd)} />
          {t(`office.textdoc.para.${key}`)}
        </label>
      ))}
      <button
        type="button"
        disabled={disabled}
        onClick={() => {
          close();
          act('paragraph');
        }}
      >
        {t('office.textdoc.para.more')}
      </button>
    </div>
  );
}

const BREAKS = [
  ['nextPage', 'section-break-next'],
  ['continuous', 'section-break-continuous'],
  ['evenPage', 'section-break-even'],
  ['oddPage', 'section-break-odd'],
] as const;

/** The kinds of section break: each is the command of the same name. */
function SectionBreakMenu({ act }: { act: (a: TextDocAction) => void }) {
  const { t } = useTranslation();
  const close = usePopoverClose();
  return (
    <div className="td-para-menu" role="menu" aria-label={t('office.textdoc.page.breaks')}>
      {BREAKS.map(([type, action]) => (
        <button
          key={type}
          type="button"
          role="menuitem"
          data-testid={`textdoc-${action}`}
          onClick={() => {
            close();
            act(action);
          }}
        >
          {t(`office.textdoc.page.types.${type}`)}
        </button>
      ))}
    </div>
  );
}

export function Toolbar({
  ui,
  styles,
  documentFonts,
  paragraph,
  table,
  image,
  pane,
  review,
  disabled,
  preview,
  imageBlocked,
  zoom,
  pages,
  run,
  act,
  onLink,
  onImage,
  onImageWidth,
  onZoom,
}: Props) {
  const { t } = useTranslation();
  const file = useRef<HTMLInputElement>(null);
  const gallery = galleryStyles(styles);
  const current = styleValue(ui, styles);
  const [width, setWidth] = useState<{ for: number; text: string } | null>(null);

  const btn = (
    label: string,
    icon: IconName | null,
    onClick: () => void,
    opts: { pressed?: boolean; off?: boolean; text?: ReactNode } = {},
  ) => (
    <ToolButton
      className="tb-btn"
      label={label}
      {...(opts.pressed !== undefined ? { pressed: opts.pressed } : {})}
      disabled={disabled || (opts.off ?? false)}
      onClick={onClick}
    >
      {icon ? <Icon name={icon} size={16} /> : opts.text}
    </ToolButton>
  );

  const toggles = {
    bold: toggleBold,
    italic: toggleItalic,
    underline: toggleUnderline,
    strike: toggleStrike,
  };
  const format: TextFormatActions = {
    toggle: (m) => run(toggles[m]),
    setColor: (hex) => run(setColor(hex)),
    bumpSize: (d) => run(bumpFontSize(d)),
    setAlign: (a) => run(setAlign(a)),
    setFont: (name) => run(setFontFamily(name)),
    setSize: (size) => run(setFontSize(size)),
    toggleScript: (s) => run(s === 'sup' ? toggleSup : toggleSub),
    setHighlight: (name) => run(setHighlight(name)),
    clearFormat: () => run(clearFormatting),
  };
  const imageWidth = image ? String(Math.round(image.width * 10) / 10) : '';

  return (
    <OfficeToolbar className="editor-toolbar td-toolbar" label={t('office.textdoc.toolbar')}>
      <ToolGroup className="tb-group">
        {btn(t('office.textdoc.undo'), 'undo', () => run(undo), { off: !ui.canUndo })}
        {btn(t('office.textdoc.redo'), 'redo', () => run(redo), { off: !ui.canRedo })}
      </ToolGroup>
      <ToolGroup className="tb-group">
        <ToolSelect
          label={t('office.textdoc.style')}
          value={current}
          disabled={disabled}
          onChange={(v) => {
            const s = styles.find((x) => x.id === v);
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
        </ToolSelect>
      </ToolGroup>
      <TextFormatGroups
        state={{
          bold: ui.bold,
          italic: ui.italic,
          underline: ui.underline,
          strike: ui.strike,
          color: ui.color,
          align: ui.align,
          fontFamily: ui.fontFamily,
          fontSize: ui.fontSize,
          sup: ui.sup,
          sub: ui.sub,
          highlight: ui.highlight,
        }}
        actions={format}
        disabled={disabled}
        fonts={fontList(documentFonts)}
        sizes={FONT_SIZES}
        after={
          <ToolGroup className="tb-group">
            {btn(t('office.textdoc.bullets'), 'bullet', () => run(toggleList('bullet')), {
              pressed: ui.list === 'bullet',
            })}
            {btn(t('office.textdoc.numbered'), 'numbered', () => run(toggleList('ordered')), {
              pressed: ui.list === 'ordered',
            })}
            {btn(t('office.textdoc.outdent'), 'back', () => run(decreaseIndent))}
            {btn(t('office.textdoc.indent'), 'forward', () => run(increaseIndent))}
            <ToolPopover
              label={t('office.textdoc.para.menu')}
              disabled={disabled}
              className="tb-btn"
              testId="textdoc-paragraph-menu"
              button="¶"
              panel={
                <ParagraphMenu paragraph={paragraph} disabled={disabled} run={run} act={act} />
              }
            />
          </ToolGroup>
        }
      />
      <ToolGroup className="tb-group">
        {btn(t('office.textdoc.link'), 'link', onLink, { pressed: ui.link !== null })}
        <ToolButton
          className="tb-btn"
          label={t('office.textdoc.image')}
          disabled={disabled || imageBlocked}
          onClick={() => file.current?.click()}
        >
          <Icon name="image" size={16} />
        </ToolButton>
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
        {btn(t('office.textdoc.pageNumberInsert'), null, () => act('insert-page-number'), {
          text: '#',
        })}
        {btn(t('office.textdoc.tocInsert'), 'list', () => act('toc-insert'))}
      </ToolGroup>
      {ui.inTable && (
        <ToolGroup className="tb-group" label={t('office.textdoc.tableTools')}>
          {btn(t('office.textdoc.rowAdd'), null, () => run(addRowAfter), {
            text: t('office.textdoc.rowAddShort'),
          })}
          {btn(t('office.textdoc.rowDelete'), null, () => run(deleteRow), {
            text: t('office.textdoc.rowDeleteShort'),
          })}
          {btn(t('office.textdoc.columnAdd'), null, () => run(insertColumnAfter), {
            text: t('office.textdoc.columnAddShort'),
          })}
          {btn(t('office.textdoc.columnDelete'), null, () => run(removeColumn), {
            text: t('office.textdoc.columnDeleteShort'),
          })}
          {btn(t('office.textdoc.cellsMerge'), null, () => act('table-merge'), {
            off: !table.canMerge,
            text: t('office.textdoc.cellsMergeShort'),
          })}
          {btn(t('office.textdoc.cellSplit'), null, () => act('table-split'), {
            off: !table.canSplit,
            text: t('office.textdoc.cellSplitShort'),
          })}
          {btn(t('office.textdoc.headerRow'), null, () => act('table-header-row'), {
            pressed: table.headerRow,
            text: t('office.textdoc.headerRowShort'),
          })}
          {btn(t('office.textdoc.tableDelete'), 'delete', () => run(deleteTable))}
        </ToolGroup>
      )}
      {image && (
        <ToolGroup className="tb-group" label={t('office.textdoc.imageTools')}>
          <label className="td-image-width">
            <span className="muted">{t('office.textdoc.imageWidth')}</span>
            <input
              type="number"
              min={8}
              max={1584}
              step={1}
              aria-label={t('office.textdoc.imageWidth')}
              disabled={disabled}
              value={width && width.for === image.width ? width.text : imageWidth}
              onChange={(e) => setWidth({ for: image.width, text: e.target.value })}
              onBlur={() => {
                const n = Number(width?.text);
                setWidth(null);
                if (width && Number.isFinite(n) && n > 0 && n !== image.width) onImageWidth(n);
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  (e.target as HTMLInputElement).blur();
                }
              }}
            />
          </label>
          {btn(t('office.textdoc.imageAlt'), null, () => act('image-alt'), {
            text: t('office.textdoc.imageAltShort'),
          })}
        </ToolGroup>
      )}
      <ToolGroup className="tb-group" label={t('office.textdoc.page.group')}>
        {btn(t('office.textdoc.page.setup'), 'properties', () => act('page-setup'))}
        <ToolPopover
          label={t('office.textdoc.page.breaks')}
          disabled={disabled}
          className="tb-btn"
          testId="textdoc-section-menu"
          button="§"
          panel={<SectionBreakMenu act={act} />}
        />
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.preview.toggle')}
          pressed={preview}
          testId="textdoc-preview-toggle"
          onClick={() => act('print-preview')}
        >
          <Icon name="print" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolGroup className="tb-group">
        {btn(t('office.textdoc.hf.header'), null, () => act('header-edit'), {
          text: t('office.textdoc.hf.headerShort'),
        })}
        {btn(t('office.textdoc.hf.footer'), null, () => act('footer-edit'), {
          text: t('office.textdoc.hf.footerShort'),
        })}
      </ToolGroup>
      <ToolGroup className="tb-group" label={t('office.textdoc.review.group')}>
        {btn(t('office.textdoc.review.commentNew'), 'comment', () => act('comment-new'))}
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.review.commentsPane', { n: review.comments })}
          pressed={pane === 'comments'}
          testId="textdoc-comments-toggle"
          onClick={() => act('comments-pane')}
        >
          {review.comments > 0 ? review.comments : '0'}
        </ToolButton>
        {btn(t('office.textdoc.review.trackToggle'), 'edit', () => act('track-changes'), {
          pressed: review.tracking,
        })}
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.review.revisionsPane', { n: review.revisions })}
          pressed={pane === 'revisions'}
          testId="textdoc-revisions-toggle"
          onClick={() => act('review-pane')}
        >
          {review.revisions}
        </ToolButton>
        {btn(t('office.textdoc.review.accept'), null, () => act('review-accept'), {
          off: review.revisions === 0,
          text: '✓',
        })}
        {btn(t('office.textdoc.review.reject'), null, () => act('review-reject'), {
          off: review.revisions === 0,
          text: '✗',
        })}
        {btn(t('office.textdoc.review.footnote'), null, () => act('footnote-insert'), {
          text: t('office.textdoc.review.footnoteShort'),
        })}
        {btn(t('office.textdoc.review.endnote'), null, () => act('endnote-insert'), {
          text: t('office.textdoc.review.endnoteShort'),
        })}
      </ToolGroup>
      <ToolGroup className="tb-group">
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.pane.styles')}
          pressed={pane === 'styles'}
          onClick={() => act('styles-pane')}
        >
          <Icon name="properties" size={16} />
        </ToolButton>
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.pane.outline')}
          pressed={pane === 'outline'}
          onClick={() => act('outline-pane')}
        >
          <Icon name="list" size={16} />
        </ToolButton>
      </ToolGroup>
      <ToolGroup className="tb-group td-zoom">
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.zoomOut')}
          disabled={zoom <= ZOOMS[0]}
          onClick={() => onZoom(ZOOMS[Math.max(0, ZOOMS.findIndex((z) => z >= zoom) - 1)] ?? zoom)}
        >
          <Icon name="zoomOut" size={16} />
        </ToolButton>
        <span aria-live="off">{zoom}%</span>
        <ToolButton
          className="tb-btn"
          keepSelection={false}
          label={t('office.textdoc.zoomIn')}
          disabled={zoom >= (ZOOMS[ZOOMS.length - 1] ?? zoom)}
          onClick={() => onZoom(ZOOMS.find((z) => z > zoom) ?? zoom)}
        >
          <Icon name="zoomIn" size={16} />
        </ToolButton>
        <span className="muted td-pages">{t('office.textdoc.pages', { count: pages })}</span>
      </ToolGroup>
    </OfficeToolbar>
  );
}
