// The types of the spreadsheet engine's model (ADR-0075, ADR-0080) as the editor uses them: the generated
// classes (wailsjs/go/models.ts) without their `convertValues` method, nested ones included. A reply of the
// engine is assignable to them, and a plain object literal is one too (a test cell, an op); the generated
// binding wants the class, so api.ts casts at that border.
import type { chart, sheet, xlsx } from '../../wailsjs/go/models';

export type Deep<T> = T extends readonly (infer U)[]
  ? Deep<U>[]
  : T extends object
    ? { [K in keyof T as K extends 'convertValues' ? never : K]: Deep<T[K]> }
    : T;

export type IconCF = Deep<sheet.IconCF>;
export type DataBarCF = Deep<sheet.DataBarCF>;
export type CellCF = Deep<sheet.CellCF>;
export type ThreadCommentDTO = Deep<sheet.ThreadCommentDTO>;
export type ThreadDTO = Deep<sheet.ThreadDTO>;
export type NoteDTO = Deep<sheet.NoteDTO>;
export type Range = Deep<sheet.Range>;
export type ValidationDTO = Deep<sheet.ValidationDTO>;
export type CellDetail = Deep<sheet.CellDetail>;
export type CellPos = Deep<sheet.CellPos>;
export type CellRef = Deep<sheet.CellRef>;
export type CfValueDTO = Deep<sheet.CfValueDTO>;
export type CfStyleDTO = Deep<sheet.CfStyleDTO>;
export type CfRuleDTO = Deep<sheet.CfRuleDTO>;
export type CfRuleSet = Deep<sheet.CfRuleSet>;
export type CheckResult = Deep<sheet.CheckResult>;
export type CondDTO = Deep<sheet.CondDTO>;
export type FilterCriterion = Deep<sheet.FilterCriterion>;
export type FilterInfo = Deep<sheet.FilterInfo>;
export type FilterValue = Deep<sheet.FilterValue>;
export type FilterValueList = Deep<sheet.FilterValueList>;
export type FindQuery = Deep<sheet.FindQuery>;
export type NameInfo = Deep<sheet.NameInfo>;
export type SheetInfo = Deep<sheet.SheetInfo>;
export type Info = Deep<sheet.Info>;
export type Size = Deep<sheet.Size>;
export type Layout = Deep<sheet.Layout>;
export type NoteInfo = Deep<sheet.NoteInfo>;
export type SortKey = Deep<sheet.SortKey>;
export type Op = Deep<sheet.Op>;
export type RenderCell = Deep<sheet.RenderCell>;
export type Patch = Deep<sheet.Patch>;
export type StyleDTO = Deep<sheet.StyleDTO>;
export type ValidationChoices = Deep<sheet.ValidationChoices>;
export type Window = Deep<sheet.Window>;

// Charts, sparklines and pivot tables (ADR-0081, ADR-0082)
export type ChartInfo = Deep<sheet.ChartInfo>;
export type ChartModel = Deep<chart.Chart>;
export type ChartPlot = Deep<chart.Plot>;
export type ChartSeries = Deep<chart.Series>;
export type ChartAxis = Deep<chart.Axis>;
export type ChartValues = Deep<chart.Data>;
export type ChartLegend = Deep<chart.Legend>;
export type ChartAnchor = Deep<xlsx.Anchor>;
export type ChartOp = Deep<sheet.ChartOp>;
export interface SparklineSet {
  groups: SparklineGroup[];
  skipped?: number;
}
/** A color of a sparkline group: an RGB value, or a theme color with a tint (xlsx.SparkColor). */
export interface SparkColor {
  rgb?: string;
  theme?: number;
  tint?: number;
  auto?: boolean;
}
export interface SparklineItem {
  f: string;
  row: number;
  col: number;
  points: (number | null)[];
}
// written by hand: the generated class of the engine's group has the embedded struct's list twice (xlsx and sheet)
export interface SparklineGroup {
  type: string;
  displayEmptyCellsAs: string;
  markers?: boolean;
  high?: boolean;
  low?: boolean;
  first?: boolean;
  last?: boolean;
  negative?: boolean;
  displayXAxis?: boolean;
  displayHidden?: boolean;
  rightToLeft?: boolean;
  dateAxis?: boolean;
  lineWeight: number;
  minAxis: string;
  maxAxis: string;
  manualMin?: number;
  manualMax?: number;
  colorSeries?: SparkColor;
  colorNegative?: SparkColor;
  colorAxis?: SparkColor;
  colorMarkers?: SparkColor;
  colorFirst?: SparkColor;
  colorLast?: SparkColor;
  colorHigh?: SparkColor;
  colorLow?: SparkColor;
  sparklines: SparklineItem[];
}
export type PivotInfo = Deep<sheet.PivotInfo>;
export type PivotOp = Deep<sheet.PivotOp>;
export type PivotFieldInfo = Deep<sheet.PivotFieldInfo>;
export type PivotDataSpec = Deep<sheet.PivotDataSpec>;
export type PivotFieldPatch = Deep<sheet.PivotFieldPatch>;
export type PivotPageInfo = Deep<sheet.PivotPageInfo>;
