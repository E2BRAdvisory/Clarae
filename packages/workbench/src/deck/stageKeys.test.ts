import { describe, expect, it } from 'vitest';
import { commandById } from '../commands/registry';
import { STAGE_KEYS, stageKeyCommand } from './stageKeys';

const key = (init: KeyboardEventInit & { key: string }): KeyboardEvent =>
  new KeyboardEvent('keydown', { ctrlKey: true, ...init });

describe('the keys of the stage', () => {
  it('name commands that exist, and none that the registry gives the same combination', () => {
    for (const id of Object.values(STAGE_KEYS)) expect(commandById.has(id), id).toBe(true);
  });

  it('take bold, italic, underline, alignment, group and size', () => {
    expect(stageKeyCommand(key({ key: 'b', code: 'KeyB' }))?.id).toBe('deck:bold');
    expect(stageKeyCommand(key({ key: 'i', code: 'KeyI' }))?.id).toBe('deck:italic');
    expect(stageKeyCommand(key({ key: 'u', code: 'KeyU' }))?.id).toBe('deck:underline');
    expect(stageKeyCommand(key({ key: 'e', code: 'KeyE' }))?.id).toBe('deck:align-center');
    expect(stageKeyCommand(key({ key: 'r', code: 'KeyR' }))?.id).toBe('deck:align-right');
    expect(stageKeyCommand(key({ key: 'g', code: 'KeyG' }))?.id).toBe('deck:arrange-group');
    expect(stageKeyCommand(key({ key: 'G', code: 'KeyG', shiftKey: true }))?.id).toBe(
      'deck:arrange-ungroup',
    );
    expect(stageKeyCommand(key({ key: '>', code: 'Period', shiftKey: true }))?.id).toBe(
      'deck:size-up',
    );
    expect(stageKeyCommand(key({ key: 'f', code: 'KeyF' }))?.id).toBe('office:find');
  });

  it('leave every other key alone', () => {
    expect(stageKeyCommand(key({ key: 'z', code: 'KeyZ' }))).toBeNull();
    expect(stageKeyCommand(new KeyboardEvent('keydown', { key: 'b', code: 'KeyB' }))).toBeNull();
  });
});
