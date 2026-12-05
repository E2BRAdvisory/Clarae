// The table toolbar (ADR-0080), shown while a table is the selection: fill and borders of the cells picked
// (the whole table when none is), merge and split, and rows and columns.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import {
  ColorInput,
  OfficeToolbar,
  ToolButton,
  ToolGroup,
  ToolSelect,
} from '../office/ui/OfficeToolbar';
import type { DeckActions } from './actions';
import { colorHex } from './model';
import type { DeckStore } from './store';
import { canMerge, normalizeRange, type BorderMode } from './tableOps';

const MODES: BorderMode[] = ['all', 'outside', 'inside', 'top', 'bottom', 'left', 'right', 'none'];

export function TableBar({
  ds,
  actions,
  readOnly,
}: {
  ds: DeckStore;
  actions: DeckActions;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const cells = useStore(ds.store, (s) => s.cells);
  const selection = useStore(ds.store, (s) => s.selection);
  const slide = deck.slides.find((s) => s.id === ds.store.getState().slideId);
  const shape = slide?.shapes.find((s) => s.id === selection[0] && s.kind === 'table');
  const [border, setBorder] = useState('#000000');
  const [width, setWidth] = useState('1');
  if (!shape?.table || selection.length !== 1) return null;
  const table = shape.table;
  const range =
    cells && cells.shapeId === shape.id
      ? normalizeRange(cells.range)
      : { r1: 0, c1: 0, r2: table.rows.length - 1, c2: table.cols.length - 1 };
  const anchor = table.rows[range.r1]?.cells[range.c1];
  const merged =
    !!anchor &&
    ((anchor.rowSpan ?? 1) > 1 || (anchor.gridSpan ?? 1) > 1 || anchor.hMerge || anchor.vMerge);
  const off = readOnly;
  const fillHex = colorHex(deck.theme, anchor?.fill?.color, '#ffffff').slice(0, 7).toLowerCase();
  return (
    <OfficeToolbar
      label={t('office.deck.tableTools')}
      className="cv-toolbar pp-toolbar pp-table-bar"
    >
      <ToolGroup label={t('office.deck.table.cells')}>
        <ColorInput
          label={t('office.deck.table.fill')}
          value={fillHex}
          disabled={off}
          onCommit={(hex) =>
            actions.setCellFill({ type: 'solid', color: { hex: hex.toUpperCase() } })
          }
        />
        <ToolButton
          label={t('office.deck.table.noFill')}
          disabled={off}
          onClick={() => actions.setCellFill({ type: 'none' })}
        >
          ∅
        </ToolButton>
      </ToolGroup>
      <ToolGroup label={t('office.deck.table.borders')}>
        <ToolSelect
          label={t('office.deck.table.borders')}
          value=""
          disabled={off}
          onChange={(v) => {
            if (!v) return;
            const mode = v as BorderMode;
            actions.setBorders(
              mode,
              mode === 'none'
                ? null
                : {
                    width: Math.round((Number(width) || 1) * 12700),
                    color: { hex: border.toUpperCase() },
                  },
            );
          }}
        >
          <option value="">{t('office.deck.table.bordersShort')}</option>
          {MODES.map((m) => (
            <option key={m} value={m}>
              {t(`office.deck.table.mode.${m}`)}
            </option>
          ))}
        </ToolSelect>
        <ColorInput
          label={t('office.deck.table.borderColor')}
          value={border}
          disabled={off}
          onCommit={setBorder}
        />
        <ToolSelect
          label={t('office.deck.table.borderWidth')}
          value={width}
          disabled={off}
          onChange={setWidth}
        >
          {['0.5', '1', '2', '3', '4.5', '6'].map((w) => (
            <option key={w} value={w}>
              {w} pt
            </option>
          ))}
        </ToolSelect>
      </ToolGroup>
      <ToolGroup label={t('office.deck.table.merge')}>
        <ToolButton
          label={t('office.deck.table.mergeCells')}
          disabled={off || !canMerge(table, range)}
          onClick={() => actions.mergeCells()}
        >
          {t('office.deck.table.mergeShort')}
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.splitCells')}
          disabled={off || !merged}
          onClick={() => actions.splitCells()}
        >
          {t('office.deck.table.splitShort')}
        </ToolButton>
      </ToolGroup>
      <ToolGroup label={t('office.deck.table.structure')}>
        <ToolButton
          label={t('office.deck.table.rowAbove')}
          disabled={off}
          onClick={() => actions.insertRow(false)}
        >
          ↥+
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.rowBelow')}
          disabled={off}
          onClick={() => actions.insertRow(true)}
        >
          ↧+
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.columnLeft')}
          disabled={off}
          onClick={() => actions.insertColumn(false)}
        >
          ⇤+
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.columnRight')}
          disabled={off}
          onClick={() => actions.insertColumn(true)}
        >
          ⇥+
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.deleteRow')}
          disabled={off || table.rows.length <= 1}
          onClick={() => actions.deleteRow()}
        >
          ↔−
        </ToolButton>
        <ToolButton
          label={t('office.deck.table.deleteColumn')}
          disabled={off || table.cols.length <= 1}
          onClick={() => actions.deleteColumn()}
        >
          ↕−
        </ToolButton>
      </ToolGroup>
    </OfficeToolbar>
  );
}
