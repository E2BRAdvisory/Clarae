import { describe, expect, it } from 'vitest';
import { AGENTS, DEFAULT_MCP_URL, agentSnippets, mcpUrl } from './agentSnippets';

const byId = (url?: string) => new Map(agentSnippets(url).map((s) => [s.id, s]));

describe('agentSnippets', () => {
  it('uses the default address when none is given', () => {
    expect(DEFAULT_MCP_URL).toBe('http://127.0.0.1:2309/mcp');
    expect(byId().get('claude-code-cli')?.code).toBe(
      'claude mcp add --transport http clarae http://127.0.0.1:2309/mcp',
    );
  });

  it('writes the live address in every snippet', () => {
    const url = mcpUrl(4100);
    for (const s of agentSnippets(url)) {
      if (s.id === 'pi-install') continue;
      expect(s.code, s.id).toContain(url);
      expect(s.code, s.id).not.toContain('2309');
    }
  });

  it('produces the documented formats', () => {
    const s = byId('http://127.0.0.1:2309/mcp');
    const url = 'http://127.0.0.1:2309/mcp';
    expect(JSON.parse(s.get('claude-code-file')!.code)).toEqual({
      mcpServers: { clarae: { type: 'http', url } },
    });
    expect(JSON.parse(s.get('claude-desktop-file')!.code)).toEqual({
      mcpServers: { clarae: { command: 'npx', args: ['-y', 'mcp-remote', url] } },
    });
    expect(s.get('codex-cli')!.code).toBe(`codex mcp add clarae --url ${url}`);
    expect(s.get('codex-file')!.code).toBe(`[mcp_servers.clarae]\nurl = "${url}"`);
    expect(JSON.parse(s.get('opencode-file')!.code)).toEqual({
      $schema: 'https://opencode.ai/config.json',
      mcp: { clarae: { type: 'remote', url, enabled: true } },
    });
    expect(s.get('pi-install')!.code).toBe('pi install npm:pi-mcp-adapter');
    expect(JSON.parse(s.get('pi-file')!.code)).toEqual({ mcpServers: { clarae: { url } } });
    expect(s.get('generic-stdio')!.code).toBe(`npx -y mcp-remote ${url}`);
  });

  it('gives every agent at least one snippet, and every snippet a known agent and a unique id', () => {
    const all = agentSnippets();
    const ids = AGENTS.map((a) => a.id);
    for (const id of ids)
      expect(
        all.some((s) => s.agent === id),
        id,
      ).toBe(true);
    for (const s of all) expect(ids).toContain(s.agent);
    expect(new Set(all.map((s) => s.id)).size).toBe(all.length);
  });

  it('never lets an address with shell or quote characters through', () => {
    for (const bad of [
      'http://x/mcp; rm -rf ~',
      'http://x/"mcp"',
      "http://x/'mcp'",
      'http://x/$(id)',
    ]) {
      for (const s of agentSnippets(bad)) expect(s.code, bad).not.toMatch(/rm -rf|\$\(|'mcp'/);
    }
  });
});
