import type { Locator, Page } from '@playwright/test';
import { expect, test, listVaultFiles, openVault, readVaultFile } from './support';

const note = (fm: string) => `---\n${fm}\n---\nbody\n`;

test('the toolbar of a kanban: search, sort, group, views and a new task', async ({ page }) => {
  await openVault(page, {
    'Work/Write spec.md': note('status: Todo\npriority: high\norder: 1'),
    'Work/Ship.md': note('status: Doing\npriority: low'),
  });
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: kanban');

  const bar = page.getByRole('toolbar', { name: 'Base options' });
  const count = bar.getByRole('status');
  const card = (name: string) => page.getByRole('listitem', { name, exact: true });
  // The index is asynchronous: the cards come once the notes are indexed.
  await expect(count).toHaveText('2 results', { timeout: 20_000 });
  await expect(card('Write spec')).toBeVisible();

  // Search: the field expands, the cards and the counter follow, Escape empties it.
  await bar.getByRole('button', { name: 'Search' }).click();
  const search = page.getByRole('searchbox', { name: 'Search' });
  await expect(search).toBeFocused();
  await search.fill('Doing');
  await expect(count).toHaveText('1 result');
  await expect(card('Write spec')).toHaveCount(0);
  await expect(card('Ship')).toBeVisible();
  await search.press('Escape');
  await expect(count).toHaveText('2 results');
  await expect(card('Write spec')).toBeVisible();

  // Sort: a rule on a property of the vault, written to the file.
  await bar.getByRole('button', { name: 'Sort' }).click();
  await page
    .getByRole('dialog', { name: 'Sort' })
    .getByRole('button', { name: 'Add sort' })
    .click();
  const property = page.getByRole('combobox', { name: 'Property' });
  await expect(property).toBeFocused();
  await property.fill('priority');
  await property.press('Enter');
  await expect
    .poll(async () => readVaultFile(page, 'Work/Kanban.base'))
    .toMatch(/sort:\s+- property: priority\s+direction: ASC/);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: 'Sort' })).toHaveCount(0);

  // Group: another property, then the status again.
  await bar.getByRole('button', { name: 'Group' }).click();
  await page.getByRole('button', { name: 'Property: status' }).click();
  await property.fill('priority');
  await property.press('Enter');
  await expect
    .poll(async () => readVaultFile(page, 'Work/Kanban.base'))
    .toMatch(/groupBy:\s+property: priority/);
  await page.getByRole('button', { name: 'Property: priority' }).click();
  await property.fill('status');
  await property.press('Enter');
  await expect
    .poll(async () => readVaultFile(page, 'Work/Kanban.base'))
    .toMatch(/groupBy:\s+property: status/);
  await page.keyboard.press('Escape');

  // Views: add a table, then back to the kanban.
  await bar.getByRole('button', { name: 'View' }).click();
  await page.getByRole('button', { name: 'Add view' }).click();
  await page.getByRole('combobox', { name: 'Layout' }).fill('table');
  await page.getByRole('combobox', { name: 'Layout' }).press('Enter');
  await expect(page.getByRole('table')).toBeVisible();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: table');
  await bar.getByRole('button', { name: 'View' }).click();
  await page
    .getByRole('dialog', { name: 'View' })
    .getByRole('button', { name: 'Kanban', exact: true })
    .click();
  await expect(card('Write spec')).toBeVisible();

  // New: a task note in the folder of the kanban, opened in a new tab.
  await bar.getByRole('button', { name: 'New' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/New task.md')).toContain('# New task');
  expect(await readVaultFile(page, 'Work/New task.md')).toMatch(/status: Todo/);
  await expect(page.getByRole('tab', { name: /New task/ })).toBeVisible();
});

test('the commands of the toolbar act on the kanban in the active tab', async ({ page }) => {
  await openVault(page, { 'Work/Ship.md': note('status: Doing') });
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  const bar = page.getByRole('toolbar', { name: 'Base options' });
  await expect(bar.getByRole('status')).toHaveText('1 result', { timeout: 20_000 });

  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill('Search in the base');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('searchbox', { name: 'Search' })).toBeFocused();

  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill('Add a view to the base');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('combobox', { name: 'Layout' })).toBeFocused();
});

/** A new kanban in Work, with the notes indexed. */
async function openBoard(page: Page, files: Record<string, string>) {
  await openVault(page, files);
  await page.getByRole('tree').getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: kanban');
  return page.getByRole('toolbar', { name: 'Base options' });
}

test('the Filter panel: locked system filters, and a filter of the view that narrows the results', async ({
  page,
}) => {
  const bar = await openBoard(page, {
    'Work/Write spec.md': note('status: Todo\npriority: high'),
    'Work/Ship.md': note('status: Doing\npriority: low'),
  });
  const count = bar.getByRole('status');
  await expect(count).toHaveText('2 results', { timeout: 20_000 });

  await bar.getByRole('button', { name: 'Filter' }).click();
  const panel = page.getByRole('dialog', { name: 'Filter' });
  // The system filters of the folder are rows with a lock: nothing in them edits or removes them.
  const locked = panel
    .getByRole('region', { name: 'All views' })
    .getByRole('list', { name: 'System filters' });
  await expect(locked.getByRole('listitem')).toHaveCount(2);
  await expect(locked.getByRole('listitem').first()).toHaveAttribute('aria-disabled', 'true');
  await expect(locked.getByRole('button')).toHaveCount(0);
  await expect(locked.getByRole('textbox')).toHaveCount(0);

  // A condition for this view: status is Todo.
  const view = panel.getByRole('region', { name: 'This view' });
  await view.getByRole('button', { name: 'Add filter', exact: true }).click();
  await view.getByRole('combobox', { name: 'Property' }).selectOption('status');
  const value = view.getByLabel('Value');
  await expect(value).toHaveAttribute('placeholder', 'No value');
  await value.fill('Todo');
  await value.press('Enter');
  await expect(count).toHaveText('1 result');
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toHaveCount(0);
  await expect(page.getByRole('listitem', { name: 'Write spec', exact: true })).toBeVisible();
  expect(await readVaultFile(page, 'Work/Kanban.base')).toMatch(/status == ["']Todo["']/);
  // The system filters are still the first two of the file.
  expect(await readVaultFile(page, 'Work/Kanban.base')).toMatch(
    /and:\s+- file\.ext == 'md'\s+- file\.path\.contains\("Work"\)/,
  );

  // Taking it away brings the other note back.
  await view.getByRole('button', { name: 'Remove filter' }).click();
  await expect(count).toHaveText('2 results');
});

test('the Properties panel shows a property on the cards and hides it again', async ({ page }) => {
  const bar = await openBoard(page, {
    'Work/Write spec.md': note('status: Todo\neffort: 3'),
  });
  await expect(bar.getByRole('status')).toHaveText('1 result', { timeout: 20_000 });
  const card = page.getByRole('listitem', { name: 'Write spec', exact: true });
  await expect(card).toBeVisible();

  await bar.getByRole('button', { name: 'Properties' }).click();
  const panel = page.getByRole('dialog', { name: 'Properties' });
  // What a card is made of cannot be hidden.
  await expect(panel.getByRole('checkbox', { name: 'status', exact: true })).toBeDisabled();
  // The box follows the file once it is written (the core answers after the click).
  await panel.getByRole('checkbox', { name: 'effort' }).click();
  await expect(panel.getByRole('checkbox', { name: 'effort' })).toBeChecked();
  await expect(card).toContainText('effort: 3');
  await expect
    .poll(async () => readVaultFile(page, 'Work/Kanban.base'))
    .toMatch(/meta:\s+- effort/);

  await panel.getByRole('checkbox', { name: 'effort' }).click();
  await expect(panel.getByRole('checkbox', { name: 'effort' })).not.toBeChecked();
  await expect(card).not.toContainText('effort: 3');
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).not.toContain('- effort');
});

test('the YAML editor keeps the lines of the kanban locked and saves the rest', async ({
  page,
}) => {
  const bar = await openBoard(page, { 'Work/Ship.md': note('status: Doing') });
  await expect(bar.getByRole('status')).toHaveText('1 result', { timeout: 20_000 });

  await bar.getByRole('button', { name: 'Edit YAML' }).click();
  const editor = page.getByRole('textbox', { name: 'Base YAML' });
  await expect(editor).toBeVisible();
  const locked = page.locator('.cm-locked-line');
  await expect(locked.first()).toBeVisible();
  expect(await locked.count()).toBeGreaterThanOrEqual(3);

  // Typing in a locked line changes nothing.
  await locked.first().click();
  await page.keyboard.press('End');
  await page.keyboard.type('zzz');
  await expect(editor).not.toContainText('zzz');

  // A line of its own goes at the end, and Save writes it.
  await editor.click();
  await page.keyboard.press('ControlOrMeta+End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('# my note');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('# my note');
  expect(await readVaultFile(page, 'Work/Kanban.base')).toContain('kind: kanban');
  await expect(editor).toHaveCount(0);
});

/** A drag from a tree row onto another, with the source held as a handle (the move removes it). */
async function dragOnto(source: Locator, target: Locator): Promise<void> {
  const box = await target.boundingBox();
  if (!box) throw new Error('drop target is not visible');
  const point = { clientX: box.x + 20, clientY: box.y + box.height / 2 };
  const src = await source.elementHandle();
  const page = source.page();
  const dataTransfer = await page.evaluateHandle(() => new DataTransfer());
  await src.dispatchEvent('dragstart', { dataTransfer });
  for (const type of ['dragenter', 'dragover', 'drop'] as const)
    await target.dispatchEvent(type, { dataTransfer, ...point });
  await src.dispatchEvent('dragend', { dataTransfer });
  await dataTransfer.dispose();
  await src.dispose();
}

test('a kanban moved to another folder follows it: the file filter is rewritten and the board changes', async ({
  page,
}) => {
  await openVault(page, {
    'Work/Ship.md': note('status: Doing'),
    'Archive/Old.md': note('status: Done'),
  });
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  await expect
    .poll(async () => readVaultFile(page, 'Work/Kanban.base'))
    .toContain('file.path.contains("Work")');
  const bar = page.getByRole('toolbar', { name: 'Base options' });
  await expect(bar.getByRole('status')).toHaveText('1 result', { timeout: 20_000 });
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toBeVisible();

  // Work is collapsed: open it to reach the file.
  await tree.getByRole('treeitem', { name: /^Work/ }).click();
  await dragOnto(
    tree.getByRole('treeitem', { name: /Kanban/ }),
    tree.getByRole('treeitem', { name: /Archive/ }),
  );
  // The filter of the kanban is the core's own edit: the explorer does not ask about it.
  await expect.poll(async () => listVaultFiles(page)).toContain('Archive/Kanban.base');
  await expect(page.getByRole('button', { name: 'OK' })).toHaveCount(0);
  expect(await listVaultFiles(page)).not.toContain('Work/Kanban.base');
  await expect
    .poll(async () => readVaultFile(page, 'Archive/Kanban.base'))
    .toContain('file.path.contains("Archive")');
  expect(await readVaultFile(page, 'Archive/Kanban.base')).not.toContain('contains("Work")');

  // The board shows the notes of the new folder.
  await expect(page.getByRole('listitem', { name: 'Old', exact: true })).toBeVisible({
    timeout: 20_000,
  });
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toHaveCount(0);
});

test('the layout of the view changes from View to list and back to kanban', async ({ page }) => {
  const bar = await openBoard(page, { 'Work/Ship.md': note('status: Doing') });
  await expect(bar.getByRole('status')).toHaveText('1 result', { timeout: 20_000 });
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toBeVisible();
  await bar.getByRole('button', { name: 'View' }).click();
  const dialog = page.getByRole('dialog', { name: 'View' });
  await dialog.getByRole('button', { name: /^Configure/ }).click();
  const layout = dialog.getByRole('radiogroup', { name: 'Layout' });
  await layout.getByRole('radio', { name: 'List' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: list');
  await expect(layout.getByRole('radio', { name: 'List' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toHaveCount(0);

  await layout.getByRole('radio', { name: 'Kanban' }).click();
  await expect.poll(async () => readVaultFile(page, 'Work/Kanban.base')).toContain('type: kanban');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('listitem', { name: 'Ship', exact: true })).toBeVisible();
});

async function kanbanOf(
  page: Page,
  notes: Record<string, string>,
  results: string,
): Promise<Locator> {
  await page.setViewportSize({ width: 1400, height: 800 });
  await openVault(page, notes);
  const tree = page.getByRole('tree');
  await tree.getByRole('treeitem', { name: /Work/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Add kanban' }).click();
  const bar = page.getByRole('toolbar', { name: 'Base options' });
  await expect(bar.getByRole('status')).toHaveText(results, { timeout: 20_000 });
  return page.locator('.base-view.kanban-mode');
}

const sizeOf = (l: Locator) =>
  l.evaluate((el) => ({
    sw: el.scrollWidth,
    cw: el.clientWidth,
    sh: el.scrollHeight,
    ch: el.clientHeight,
  }));

test('the board fills its tab and a long lane scrolls inside, with no scrollbar around', async ({
  page,
}) => {
  const notes: Record<string, string> = {};
  for (let i = 1; i <= 25; i++) notes[`Work/Task ${i}.md`] = note('status: Todo');
  const view = await kanbanOf(page, notes, '25 results');
  const board = view.locator('.kanban-board');
  const v = await sizeOf(view);
  expect(v.sh).toBeLessThanOrEqual(v.ch);
  const todo = view.locator('.kanban-lane').first();
  const cards = await sizeOf(todo.locator('.kanban-lane__cards'));
  expect(cards.sh).toBeGreaterThan(cards.ch);
  // Three lanes share the whole width and height of the board: no sideways scroll.
  const b = await sizeOf(board);
  expect(b.sw).toBeLessThanOrEqual(b.cw);
  const boardBox = (await board.boundingBox())!;
  const last = (await view.locator('.kanban-lane').last().boundingBox())!;
  expect(Math.abs(last.x + last.width - (boardBox.x + boardBox.width))).toBeLessThanOrEqual(2);
  expect(Math.abs(last.y + last.height - (boardBox.y + boardBox.height))).toBeLessThanOrEqual(2);
  // The view ends at the bottom of the tab.
  const viewBox = (await view.boundingBox())!;
  expect(viewBox.y + viewBox.height).toBeGreaterThan(780);
});

test('more lanes than fit at a fifth of the board each scroll it sideways', async ({ page }) => {
  const view = await kanbanOf(
    page,
    {
      'Work/A.md': note('status: Todo'),
      'Work/B.md': note('status: Review'),
      'Work/C.md': note('status: Test'),
      'Work/D.md': note('status: Blocked'),
    },
    '4 results',
  );
  const board = view.locator('.kanban-board');
  await expect(view.locator('.kanban-lane')).toHaveCount(6);
  const b = await sizeOf(board);
  expect(b.sw).toBeGreaterThan(b.cw);
  const lane = (await view.locator('.kanban-lane').first().boundingBox())!;
  expect(lane.width).toBeGreaterThanOrEqual(b.cw * 0.2 - 10);
});
