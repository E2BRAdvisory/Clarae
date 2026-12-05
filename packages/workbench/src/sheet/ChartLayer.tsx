// The charts of the sheet over the grid (ADR-0081): each one an SVG (ChartSvg) in a frame placed from its anchor,
// that moves and resizes by dragging (a new anchor, sent as moveChart) and with the keyboard. HTML on top of the
// canvas, like the notes: read by assistive technology, and drawn with the tokens of the theme.
import { useEffect, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import type { ChartAnchor, ChartInfo } from '../app/sheetModel';
import { ChartSvg, chartLabel } from '../office/chart/ChartSvg';
import type { ChartTheme } from '../office/chart/layout';
import { HEADER_H, HEADER_W, type Geometry } from './model';
import {
  HANDLES,
  anchorBox,
  anchorFromBox,
  dragBox,
  nudgedAnchor,
  type Box,
  type Handle,
} from './objects';

export interface ChartLayerProps {
  /** The charts of the sheet in view. */
  charts: readonly ChartInfo[];
  geo: Geometry;
  scroll: { left: number; top: number };
  size: { w: number; h: number };
  selected: string | null;
  readOnly: boolean;
  theme: ChartTheme;
  onSelect: (id: string | null) => void;
  onMove: (id: string, anchor: ChartAnchor) => void;
  onEdit: (id: string) => void;
  onDelete: (id: string) => void;
  onMenu: (id: string, x: number, y: number) => void;
  /** Hands a wheel turn over a chart to the grid under it. */
  onWheel: (dx: number, dy: number) => void;
  /** The grid takes the focus back (Escape on a chart). */
  focusGrid: () => void;
}

interface Drag {
  id: string;
  handle: Handle;
  x: number;
  y: number;
  from: Box;
  live: Box;
}

const CURSOR: Record<Handle, string> = {
  move: 'move',
  n: 'ns-resize',
  s: 'ns-resize',
  e: 'ew-resize',
  w: 'ew-resize',
  ne: 'nesw-resize',
  sw: 'nesw-resize',
  nw: 'nwse-resize',
  se: 'nwse-resize',
};

export function ChartLayer(p: ChartLayerProps) {
  const { t } = useTranslation();
  const [drag, setDrag] = useState<Drag | null>(null);
  const dragRef = useRef<Drag | null>(null);
  const cleanup = useRef<(() => void) | null>(null);
  const props = useRef(p);
  useEffect(() => {
    props.current = p;
  });
  // a drag still on when the view goes away must not leave its listeners on the window
  useEffect(() => () => cleanup.current?.(), []);

  const begin = (e: MouseEvent, c: ChartInfo, handle: Handle, box: Box): void => {
    if (e.button !== 0) return;
    e.stopPropagation();
    props.current.onSelect(c.id);
    if (props.current.readOnly) return;
    const start: Drag = { id: c.id, handle, x: e.clientX, y: e.clientY, from: box, live: box };
    dragRef.current = start;
    const move = (ev: globalThis.MouseEvent): void => {
      const d = dragRef.current;
      if (!d) return;
      const live = dragBox(d.from, d.handle, ev.clientX - d.x, ev.clientY - d.y);
      const next = { ...d, live };
      dragRef.current = next;
      setDrag(next);
    };
    const up = (): void => {
      const d = dragRef.current;
      off();
      setDrag(null);
      if (!d) return;
      const moved =
        Math.abs(d.live.x - d.from.x) > 2 ||
        Math.abs(d.live.y - d.from.y) > 2 ||
        Math.abs(d.live.w - d.from.w) > 2 ||
        Math.abs(d.live.h - d.from.h) > 2;
      if (!moved) return;
      const info = props.current.charts.find((x) => x.id === d.id);
      if (info) props.current.onMove(d.id, anchorFromBox(info.anchor, d.live, props.current.geo));
    };
    const off = (): void => {
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', up);
      dragRef.current = null;
      cleanup.current = null;
    };
    cleanup.current?.();
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', up);
    cleanup.current = off;
  };

  const onKey = (e: KeyboardEvent, c: ChartInfo): void => {
    if (e.target !== e.currentTarget) return;
    const key = e.key;
    if (key === 'Escape') {
      e.preventDefault();
      p.onSelect(null);
      p.focusGrid();
      return;
    }
    if (key === 'Enter' || key === 'F2') {
      e.preventDefault();
      p.onEdit(c.id);
      return;
    }
    if (p.readOnly) return;
    if (key === 'Delete' || key === 'Backspace') {
      e.preventDefault();
      p.onDelete(c.id);
      return;
    }
    const d: Record<string, [number, number]> = {
      ArrowLeft: [-1, 0],
      ArrowRight: [1, 0],
      ArrowUp: [0, -1],
      ArrowDown: [0, 1],
    };
    const arrow = d[key];
    if (!arrow) return;
    e.preventDefault();
    const a = nudgedAnchor(c.anchor, p.geo, arrow[0], arrow[1], e.shiftKey);
    if (a) p.onMove(c.id, a);
  };

  const w = Math.max(0, (p.size.w || 800) - HEADER_W);
  const h = Math.max(0, (p.size.h || 480) - HEADER_H);
  return (
    <div
      className="sheet-charts"
      data-testid="sheet-charts"
      style={{ left: HEADER_W, top: HEADER_H, width: w, height: h }}
    >
      {p.charts.map((c) => {
        const base = anchorBox(c.anchor, p.geo);
        if (!base) return null;
        const live = drag?.id === c.id ? drag.live : base;
        const x = live.x - p.scroll.left;
        const y = live.y - p.scroll.top;
        if (x + live.w < 0 || y + live.h < 0 || x > w || y > h) return null;
        const on = p.selected === c.id;
        const label = c.chart ? chartLabel(c.chart, t) : t('office.chart.unreadable');
        return (
          <div
            key={c.id}
            className={'sheet-chart' + (on ? ' selected' : '')}
            role="group"
            aria-roledescription={t('office.chart.object')}
            aria-label={label}
            data-testid="sheet-chart"
            data-chart-id={c.id}
            tabIndex={0}
            style={{ left: x, top: y, width: live.w, height: live.h }}
            onMouseDown={(e) => begin(e, c, 'move', base)}
            onFocus={() => p.onSelect(c.id)}
            onKeyDown={(e) => onKey(e, c)}
            onDoubleClick={() => p.onEdit(c.id)}
            onContextMenu={(e) => {
              e.preventDefault();
              p.onSelect(c.id);
              p.onMenu(c.id, e.clientX, e.clientY);
            }}
            onWheel={(e) => p.onWheel(e.deltaX, e.deltaY)}
          >
            {c.chart ? (
              <ChartSvg chart={c.chart} width={live.w} height={live.h} theme={p.theme} />
            ) : (
              <div className="sheet-chart-error" role="img" aria-label={label}>
                <strong>{t('office.chart.unreadable')}</strong>
                <span>{c.error ?? ''}</span>
              </div>
            )}
            {on &&
              !p.readOnly &&
              HANDLES.map((hd) => (
                <span
                  key={hd}
                  className={'sheet-chart-handle ' + hd}
                  data-handle={hd}
                  aria-hidden="true"
                  style={{ cursor: CURSOR[hd] }}
                  onMouseDown={(e) => begin(e, c, hd, base)}
                />
              ))}
          </div>
        );
      })}
    </div>
  );
}
