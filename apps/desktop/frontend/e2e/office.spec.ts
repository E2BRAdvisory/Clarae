import type { Page } from '@playwright/test';
import { appOrigin, expect, openVault, readVaultFile, test, vaultBinaries } from './support';

// The four editors of the document suite (M36, ADR-0074): a spreadsheet (.xlsx, ADR-0075), a document (.docx,
// ADR-0076), a slide deck (.pptx, ADR-0077) and a technical drawing (.dxf, ADR-0078). For each kind a spec
// creates the file with its command, checks that the editor (not the placeholder) is mounted, makes a minimal
// edit, waits for the autosave, closes the tab, opens the file again and finds the edit; and the whole flow makes
// no request outside the app. The engines run for real on both targets: in clarae-office.wasm, in the worker of the
// web workbench, and, on the desktop target, in the same worker behind the Wails mock (the e2e build of the
// desktop frontend puts both next to the page, see packages/workbench/src/test/wails-mock/officeEngine.ts).
// The flags of the profile (sheets, documents, decks, cad) are on by default (M36-S12): the specs run with the
// default profile, and one of them turns the flags off through the profile of the vault (`features` of openVault,
// `-name` for off).

/** A LINE entity of the DXF text (the type on a line of its own; MLINESTYLE is not one). */
const LINE = /^LINE\r?$/m;

const SLIDE_TEXT = 'Quarterly review';

const FLAGS_OFF = ['-sheets', '-documents', '-decks', '-cad'];

/** Fails the test when the page asks for anything outside the app itself (offline gate, as the drawing's). */
function watchNetwork(page: Page): string[] {
  const external: string[] = [];
  const origin = appOrigin();
  page.on('request', (req) => {
    const url = new URL(req.url());
    if (url.protocol === 'data:' || url.protocol === 'blob:') return;
    if (url.origin !== origin) external.push(req.url());
  });
  return external;
}

async function palette(page: Page, command: string): Promise<void> {
  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill(command);
  await page.keyboard.press('Enter');
}

/** Closes the active tab, then opens the file again from the explorer. */
async function reopen(page: Page, name: string): Promise<void> {
  await palette(page, 'Close tab');
  await expect(page.getByRole('tab', { name })).toHaveCount(0);
  await page.locator('.tree .node', { hasText: name }).click();
  await expect(page.getByRole('tab', { name })).toBeVisible();
}

/** The bytes of the file the app wrote, once they differ from `before` (the autosave ran). */
async function savedBytes(page: Page, path: string, before: string): Promise<string> {
  await expect
    .poll(async () => (await vaultBinaries(page))[path] ?? '', { timeout: 20_000 })
    .not.toBe(before);
  return (await vaultBinaries(page))[path] ?? '';
}

test('the editors are off when the profile turns them off', async ({ page }) => {
  await openVault(page, { 'Readme.md': '# Readme\n' }, {}, { features: FLAGS_OFF });
  await page.keyboard.press('ControlOrMeta+p');
  await page.getByPlaceholder('Type a command…').fill('New spreadsheet');
  await expect(page.getByText('No matching command')).toBeVisible();
});

test('a spreadsheet is created, edited with a formula, saved and found again', async ({ page }) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New spreadsheet');
  const view = page.getByTestId('sheet-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  await expect(page.getByRole('tab', { name: 'Untitled spreadsheet' })).toBeVisible();
  const before = (await vaultBinaries(page))['Untitled spreadsheet.xlsx'] ?? '';
  expect(before).not.toBe('');

  const reference = view.getByLabel('Cell reference');
  const bar = view.getByLabel('Formula bar');
  await bar.click(); // the cell A1 is selected: focusing the bar starts its edit
  await expect(view.getByLabel('Edit cell A1')).toBeVisible();
  await bar.fill('=1+2');
  await bar.press('Enter');
  // The commit moves the selection down: only then go back to the cell.
  await expect(reference).toHaveValue('A2');
  await reference.fill('A1');
  await reference.press('Enter');
  await expect(view.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(1);
  await expect(view.getByText('Saved', { exact: true })).toBeVisible({ timeout: 20_000 });
  await savedBytes(page, 'Untitled spreadsheet.xlsx', before);

  await reopen(page, 'Untitled spreadsheet');
  const again = page.getByTestId('sheet-view');
  await expect(again.getByRole('status').filter({ hasText: /^A1: 3$/ })).toHaveCount(1, {
    timeout: 30_000,
  });
  await expect(again.getByLabel('Formula bar')).toHaveValue('=1+2');
  expect(external).toEqual([]);
});

test('a document is created, typed into, saved and found again', async ({ page }) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New document');
  const paper = page.getByTestId('textdoc-paper');
  await expect(paper).toBeVisible({ timeout: 60_000 });
  const before = (await vaultBinaries(page))['Untitled document.docx'] ?? '';
  expect(before).not.toBe('');

  const editor = paper.locator('.ProseMirror');
  await editor.click();
  await page.keyboard.type('Hello Clarae');
  await expect(editor).toContainText('Hello Clarae');
  await savedBytes(page, 'Untitled document.docx', before);

  await reopen(page, 'Untitled document');
  await expect(page.getByTestId('textdoc-paper').locator('.ProseMirror')).toContainText(
    'Hello Clarae',
    { timeout: 30_000 },
  );
  expect(external).toEqual([]);
});

test('a slide deck is created, gets a text box and a slide, saves and is found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New slide deck');
  const view = page.getByTestId('deck-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  const thumbs = view.getByTestId('deck-thumb');
  await expect(thumbs.first()).toBeVisible();
  const slides = await thumbs.count();
  const before = (await vaultBinaries(page))['Untitled slide deck.pptx'] ?? '';
  expect(before).not.toBe('');

  const stage = view.getByTestId('deck-stage');
  const boxes = stage.locator('.pp-textbox');
  const boxesBefore = await boxes.count();
  await view.getByRole('button', { name: 'Add a text box' }).click();
  await expect(view.getByTestId('deck-selection')).toHaveCount(1);
  await expect(boxes).toHaveCount(boxesBefore + 1);
  // A new text box opens in edit mode.
  await view.getByLabel('Edit the text of the shape').fill(SLIDE_TEXT);
  await page.keyboard.press('Escape');
  await expect(boxes.last()).toContainText(SLIDE_TEXT);
  await view.getByRole('button', { name: 'New slide after the current one' }).click();
  await expect(thumbs).toHaveCount(slides + 1);
  await savedBytes(page, 'Untitled slide deck.pptx', before);

  await reopen(page, 'Untitled slide deck');
  const again = page.getByTestId('deck-view');
  await expect(again.getByTestId('deck-thumb')).toHaveCount(slides + 1, { timeout: 30_000 });
  await again.getByTestId('deck-thumb').first().click();
  await expect(again.getByTestId('deck-stage')).toContainText(SLIDE_TEXT);
  expect(external).toEqual([]);
});

test('a drawing is created, gets a line from the command line, saves and is found again', async ({
  page,
}) => {
  const external = watchNetwork(page);
  await openVault(page, { 'Readme.md': '# Readme\n' });
  await palette(page, 'New technical drawing');
  const view = page.getByTestId('cad-view');
  await expect(view).toBeVisible({ timeout: 60_000 });
  expect(await readVaultFile(page, 'Untitled drawing.dxf')).not.toMatch(LINE);

  const command = view.getByLabel('Command line');
  await command.click();
  for (const input of ['L', '0,0', '100,50', '']) {
    await command.fill(input);
    await command.press('Enter');
  }
  await expect
    .poll(() => readVaultFile(page, 'Untitled drawing.dxf'), { timeout: 20_000 })
    .toMatch(LINE);

  await reopen(page, 'Untitled drawing');
  await expect(page.getByTestId('cad-view')).toBeVisible();
  const again = page.getByTestId('cad-view');
  await expect(again.getByRole('alert')).toHaveCount(0);
  // The editor shows the entity: a window around the whole drawing selects it and the properties name it.
  const canvas = again.locator('canvas').last();
  await expect(canvas).toBeVisible();
  const box = await canvas.boundingBox();
  if (!box) throw new Error('the drawing canvas has no box');
  // Right to left is a crossing window: it takes what it touches.
  await page.mouse.move(box.x + box.width - 4, box.y + box.height - 4);
  await page.mouse.down();
  await page.mouse.move(box.x + 4, box.y + 4, { steps: 5 });
  await page.mouse.up();
  await expect(again.getByTestId('cad-properties')).toContainText('LINE');
  // Opening again does not lose the line.
  expect(await readVaultFile(page, 'Untitled drawing.dxf')).toMatch(LINE);
  expect(external).toEqual([]);
});
