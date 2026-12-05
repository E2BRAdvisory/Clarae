import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { expect, openVault, skipOnWeb, test } from './support';

// Settings › Agents (MCP) (M38, ADR-0079) on the Wails mock: the server's switch, its port, its state,
// the vaults agents may use, read-only, and the snippets with their copy button. The server itself is
// covered by the Go tests (apps/desktop/internal/mcpserver); the browser has no such server (registry
// exception: a page cannot open a local port).

interface MockWindow {
  __mock: {
    mcp: {
      saved: { enabled: boolean; port: number; readOnly: boolean; vaults: string[] }[];
      busy: Set<number>;
      setSessions(n: number): void;
    };
  };
}

async function openAgents(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Agents (MCP)' }).click();
  await expect(page.getByLabel('MCP server on')).toBeVisible();
}
const saved = (page: Page) =>
  page.evaluate(() => (window as unknown as MockWindow).__mock.mcp.saved.at(-1));

test.describe('on the desktop', () => {
  skipOnWeb('mcp-server', 'a page cannot open a local port: the workbench has no MCP server');

  test('turns the server on and off, shows the state and the number of agents', async ({
    page,
  }) => {
    await openVault(page);
    await openAgents(page);
    const status = page.getByTestId('mcp-status');
    await expect(status).toHaveText('Off');
    await page.getByLabel('MCP server on').check();
    await expect(status).toHaveText('Listening on http://127.0.0.1:2309/mcp · 0 agents connected');
    expect(await saved(page)).toMatchObject({ enabled: true, port: 2309 });
    await page.evaluate(() => (window as unknown as MockWindow).__mock.mcp.setSessions(2));
    await expect(status).toContainText('2 agents connected');
    await page.getByLabel('MCP server on').uncheck();
    await expect(status).toHaveText('Off');
  });

  test('changes the port, refuses a wrong one and says when the port is in use', async ({
    page,
  }) => {
    await openVault(page);
    await openAgents(page);
    const port = page.getByLabel('Port', { exact: true });
    await port.fill('99');
    await port.press('Enter');
    await expect(page.getByRole('alert')).toContainText('1024 to 65535');
    expect(await saved(page)).toBeUndefined();
    await page.evaluate(() => (window as unknown as MockWindow).__mock.mcp.busy.add(4100));
    await port.fill('4100');
    await port.press('Enter');
    await expect(page.getByRole('alert')).toHaveCount(0);
    await page.getByLabel('MCP server on').check();
    await expect(page.getByTestId('mcp-status')).toContainText('port is in use');
    await port.fill('4200');
    await port.press('Enter');
    await expect(page.getByTestId('mcp-status')).toContainText('127.0.0.1:4200/mcp');
  });

  test('lists the vaults, saves the allowed ones and the read-only switch', async ({ page }) => {
    await openVault(page);
    await openAgents(page);
    const boxes = page.locator('.mcp-vault-list input[type="checkbox"]');
    await expect(boxes.first()).toBeVisible();
    await boxes.first().check();
    await page.getByLabel('Read-only').check();
    await expect.poll(async () => (await saved(page))?.vaults.length).toBe(1);
    expect(await saved(page)).toMatchObject({ readOnly: true });
    await expect(page.getByRole('note')).toContainText('no authentication');
  });

  test('shows the snippets of each agent with the live address and copies them', async ({
    page,
    context,
  }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await openVault(page);
    await openAgents(page);
    const cli = page.getByTestId('snippet-claude-code-cli');
    await expect(cli).toContainText(
      'claude mcp add --transport http clarae http://127.0.0.1:2309/mcp',
    );
    await cli.getByRole('button').click();
    await expect(cli.getByRole('button')).toHaveText('Copied');
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
      'claude mcp add --transport http clarae http://127.0.0.1:2309/mcp',
    );
    await page.getByLabel('Agent', { exact: true }).selectOption('codex');
    await expect(page.getByTestId('snippet-codex-file')).toContainText('[mcp_servers.clarae]');
    await page.getByLabel('Agent', { exact: true }).selectOption('opencode');
    await expect(page.getByTestId('snippet-opencode-file')).toContainText('"type": "remote"');
  });

  test("is locked, with the administrator's note, when the profile turns the function off", async ({
    page,
  }) => {
    await openVault(page, {}, {}, { features: ['-mcp_server'] });
    await openAgents(page);
    await expect(page.getByLabel('MCP server on')).toBeDisabled();
    await expect(page.getByText('Your administrator turned the MCP server off.')).toBeVisible();
  });

  test('has no accessibility violations', async ({ page }) => {
    await openVault(page);
    await openAgents(page);
    const r = await new AxeBuilder({ page }).include('.settings-body').analyze();
    expect(r.violations).toEqual([]);
  });
});
