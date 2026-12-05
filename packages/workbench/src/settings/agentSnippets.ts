// Configuration snippets for the agents that can talk to the MCP server (ADR-0079). A pure function of the
// server's address: the section of the settings shows them with a copy button. The formats are those the
// agents document today (they change often; each one is a few lines to adjust here and in the test).

/** The address of the server for a port: loopback only, the path the server answers on. */
export function mcpUrl(port: number): string {
  return `http://127.0.0.1:${port}/mcp`;
}

/** The address the section shows before the server runs (the default port). */
export const DEFAULT_MCP_URL = mcpUrl(2309);

export type AgentId = 'claude-code' | 'claude-desktop' | 'codex' | 'opencode' | 'pi' | 'generic';

/** The agents, in the order the section lists them. */
export const AGENTS: readonly { id: AgentId; name: string }[] = [
  { id: 'claude-code', name: 'Claude Code' },
  { id: 'claude-desktop', name: 'Claude Desktop' },
  { id: 'codex', name: 'Codex' },
  { id: 'opencode', name: 'opencode' },
  { id: 'pi', name: 'pi' },
  { id: 'generic', name: 'stdio-only clients' },
];

export interface AgentSnippet {
  id: string;
  agent: AgentId;
  /** A command or a file name: nothing to translate. */
  title: string;
  /** Where the code goes (a path), for a configuration file. */
  file?: string;
  language: 'bash' | 'json' | 'toml';
  code: string;
  /** Key of a note (i18n, `settings.` namespace) that explains a catch of this snippet. */
  noteKey?: string;
}

/** An address that is safe to paste into a shell and into JSON or TOML: no quote, space or shell character. */
const SAFE_URL = /^https?:\/\/[A-Za-z0-9._~:/\-[\]]+$/;

const json = (value: unknown): string => JSON.stringify(value, null, 2);

/**
 * The snippets that connect each agent to the server at `url`. An address that is not plain (it never is
 * the server's own) falls back to the default one rather than reaching a shell.
 */
export function agentSnippets(url: string = DEFAULT_MCP_URL): AgentSnippet[] {
  const u = SAFE_URL.test(url) ? url : DEFAULT_MCP_URL;
  return [
    {
      id: 'claude-code-cli',
      agent: 'claude-code',
      title: 'claude mcp add',
      language: 'bash',
      code: `claude mcp add --transport http clarae ${u}`,
    },
    {
      id: 'claude-code-file',
      agent: 'claude-code',
      title: '.mcp.json',
      file: '.mcp.json',
      language: 'json',
      code: json({ mcpServers: { clarae: { type: 'http', url: u } } }),
    },
    {
      // Claude Desktop starts only stdio servers from its file (an entry with a url is ignored), and its
      // connectors reach servers from the cloud, never the loopback: mcp-remote relays the local server.
      id: 'claude-desktop-file',
      agent: 'claude-desktop',
      title: 'claude_desktop_config.json',
      file: '~/Library/Application Support/Claude/claude_desktop_config.json',
      language: 'json',
      code: json({ mcpServers: { clarae: { command: 'npx', args: ['-y', 'mcp-remote', u] } } }),
      noteKey: 'mcpNoteClaudeDesktop',
    },
    {
      id: 'codex-cli',
      agent: 'codex',
      title: 'codex mcp add',
      language: 'bash',
      code: `codex mcp add clarae --url ${u}`,
    },
    {
      id: 'codex-file',
      agent: 'codex',
      title: 'config.toml',
      file: '~/.codex/config.toml',
      language: 'toml',
      code: `[mcp_servers.clarae]\nurl = "${u}"`,
    },
    {
      id: 'opencode-file',
      agent: 'opencode',
      title: 'opencode.json',
      file: 'opencode.json',
      language: 'json',
      code: json({
        $schema: 'https://opencode.ai/config.json',
        mcp: { clarae: { type: 'remote', url: u, enabled: true } },
      }),
      noteKey: 'mcpNoteOpencode',
    },
    {
      id: 'opencode-cli',
      agent: 'opencode',
      title: 'opencode mcp add',
      language: 'bash',
      code: `opencode mcp add clarae --url ${u}`,
    },
    {
      id: 'pi-install',
      agent: 'pi',
      title: 'pi install',
      language: 'bash',
      code: 'pi install npm:pi-mcp-adapter',
      noteKey: 'mcpNotePi',
    },
    {
      id: 'pi-file',
      agent: 'pi',
      title: 'mcp.json',
      file: '~/.pi/agent/mcp.json',
      language: 'json',
      code: json({ mcpServers: { clarae: { url: u } } }),
      noteKey: 'mcpNotePiFile',
    },
    {
      id: 'generic-stdio',
      agent: 'generic',
      title: 'mcp-remote',
      language: 'bash',
      code: `npx -y mcp-remote ${u}`,
      noteKey: 'mcpNoteGeneric',
    },
  ];
}
