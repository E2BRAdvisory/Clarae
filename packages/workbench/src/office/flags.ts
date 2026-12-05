// The one map from a kind of office document to the flag of the profile that turns it on (the flags
// are reserved and off by default: ADR-0074) and to the feature of the parity registry it belongs to.
import { Feature } from '@clarae/api-client/features';
import { featureOn, useManaged } from '../state/managed';
import type { OfficeKind } from './types';

export const OFFICE_FLAG: Readonly<Record<OfficeKind, Feature>> = {
  sheet: Feature.Sheets,
  textdoc: Feature.Documents,
  deck: Feature.Decks,
  cad: Feature.Cad,
};

/** The feature of shared/parity/features.yaml of each kind. */
export type OfficeParityFeature = 'sheets.edit' | 'documents.edit' | 'decks.edit' | 'cad.edit';

export const OFFICE_PARITY: Readonly<Record<OfficeKind, OfficeParityFeature>> = {
  sheet: 'sheets.edit',
  textdoc: 'documents.edit',
  deck: 'decks.edit',
  cad: 'cad.edit',
};

/** Whether the profile turns the kind on. */
export const officeFlagOn = (kind: OfficeKind): boolean =>
  featureOn(useManaged.getState().features, OFFICE_FLAG[kind]);
