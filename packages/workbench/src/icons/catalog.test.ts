import { describe, expect, it } from 'vitest';
import { loadCatalog, shapeOf, useCatalogs } from './catalog';
import { searchNames } from './IconPicker';

describe('the catalogs', () => {
  it('loads every set from the app itself, with the icons it names', async () => {
    const mui = await loadCatalog('mui');
    expect(mui.names.length).toBeGreaterThan(2000);
    const rocket = mui.get('RocketLaunch');
    expect(rocket?.w).toBe(24);
    expect(rocket?.paths[0]?.d).toMatch(/^M/);
    const solid = await loadCatalog('fa-solid');
    expect(solid.get('rocket')?.h).toBe(512);
    const regular = await loadCatalog('fa-regular');
    expect(regular.get('star')).not.toBeNull();
    expect(regular.get('constructor')).toBeNull();
  });

  it('resolves an id once its catalog is loaded, and nothing for an unknown one', async () => {
    await loadCatalog('mui');
    const loaded = useCatalogs.getState().loaded;
    expect(shapeOf(loaded, 'mui:Star')).not.toBeNull();
    expect(shapeOf(loaded, 'mui:NoSuchIcon')).toBeNull();
    expect(shapeOf(loaded, 'bogus')).toBeNull();
  });

  it('marks the paths drawn with the even-odd rule', async () => {
    const mui = await loadCatalog('mui');
    expect(mui.get('AdminPanelSettings')?.paths.some((p) => p.evenOdd)).toBe(true);
  });
});

describe('searchNames', () => {
  const names = ['RocketLaunch', 'Rocket', 'Star', 'StarBorder', 'arrow-up', 'LaunchSharp'];
  it('matches every word, in names written in any case, those that start with it first', () => {
    expect(searchNames(names, 'rocket')).toEqual(['Rocket', 'RocketLaunch']);
    expect(searchNames(names, 'launch')).toEqual(['LaunchSharp', 'RocketLaunch']);
    expect(searchNames(names, 'rocket launch')).toEqual(['RocketLaunch']);
    expect(searchNames(names, 'arrow up')).toEqual(['arrow-up']);
    expect(searchNames(names, '')).toEqual(names);
  });
});
