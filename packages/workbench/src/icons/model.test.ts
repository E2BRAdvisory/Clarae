import { describe, expect, it } from 'vitest';
import { parseIconId, parseIcons, removePath, renamePaths, serializeIcons, setIcon } from './model';

describe('icon ids', () => {
  it('reads the set and the name', () => {
    expect(parseIconId('mui:RocketLaunch')).toEqual({ set: 'mui', name: 'RocketLaunch' });
    expect(parseIconId('fa-solid:star')).toEqual({ set: 'fa-solid', name: 'star' });
    expect(parseIconId('fa-brands:github')).toBeNull();
    expect(parseIconId('mui:')).toBeNull();
    expect(parseIconId('star')).toBeNull();
  });
});

describe('icons.json', () => {
  it('keeps only valid entries of a hand-edited file', () => {
    expect(parseIcons('{"a":"mui:Star","b":3,"c":"bogus:x","":"mui:Star"}')).toEqual({
      a: 'mui:Star',
    });
    expect(parseIcons('[1]')).toEqual({});
    expect(parseIcons('not json')).toEqual({});
    expect(parseIcons('')).toEqual({});
  });

  it('writes the keys sorted', () => {
    expect(serializeIcons({ b: 'mui:B', a: 'mui:A' })).toBe(
      '{\n  "a": "mui:A",\n  "b": "mui:B"\n}\n',
    );
  });
});

describe('changes', () => {
  const map = { Projects: 'mui:Folder', 'Projects/a.md': 'fa-solid:star', Other: 'mui:Star' };

  it('sets and removes, returning the same map when nothing changes', () => {
    expect(setIcon(map, 'x.md', 'mui:Star')['x.md']).toBe('mui:Star');
    expect(setIcon(map, 'Other', 'mui:Star')).toBe(map);
    expect('Other' in setIcon(map, 'Other', null)).toBe(false);
    expect(setIcon(map, 'none', null)).toBe(map);
  });

  it('follows a renamed folder with everything under it', () => {
    expect(renamePaths(map, 'Projects', 'Work/Projects')).toEqual({
      'Work/Projects': 'mui:Folder',
      'Work/Projects/a.md': 'fa-solid:star',
      Other: 'mui:Star',
    });
    // A sibling whose name starts the same is not moved.
    expect(renamePaths({ ProjectsOld: 'mui:A' }, 'Projects', 'X')).toEqual({
      ProjectsOld: 'mui:A',
    });
  });

  it('forgets a deleted folder and its content', () => {
    expect(removePath(map, 'Projects')).toEqual({ Other: 'mui:Star' });
    expect(removePath(map, 'none')).toBe(map);
  });
});
