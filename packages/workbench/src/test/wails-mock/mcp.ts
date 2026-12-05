// In-memory MCPAPI for Vitest and Playwright runs on the Wails mock (M38, ADR-0079): what the desktop
// core's MCP server tells the settings. It follows AppSettings.mcp as the core does (applyMCP): enabled
// starts a listener on the port, unless `busy` lists the port (mcp-port-in-use) or the profile turns the
// function off (mcp-disabled); the port is validated like normalizeMCP. A test sets `sessions` or `busy`
// and the mock publishes mcp:status, as the core does on every change.
import { Events } from '../../app/events';
import type { AppSettings, MCPStatus } from '../../app/api';

export interface MockMCP {
  status: MCPStatus;
  /** Ports another program holds. */
  busy: Set<number>;
  /** The profile's `features.mcp_server` is off. */
  disabledByProfile: boolean;
  /** Every settings.mcp the UI saved, in order. */
  saved: NonNullable<AppSettings['mcp']>[];
  /** Agents connected changes: the core publishes the new state. */
  setSessions: (n: number) => void;
}

export function createMCPMock(emit: (name: string, payload: unknown) => void) {
  const mock: MockMCP = {
    status: { running: false, port: 2309, url: '', error: '', sessions: 0 },
    busy: new Set(),
    disabledByProfile: false,
    saved: [],
    setSessions: (n) => {
      mock.status = { ...mock.status, sessions: n };
      emit(Events.mcpStatus, mock.status);
    },
  };
  /** The core applies new settings: validates, then starts, stops or restarts the listener. */
  const apply = (s: AppSettings): void => {
    const m = s.mcp;
    if (!m) return;
    const port = m.port || 2309;
    if (port < 1024 || port > 65535)
      throw new Error('mcp-invalid-port: the port must be between 1024 and 65535');
    if (m.vaults?.some((p) => !p.startsWith('/')))
      throw new Error('mcp-invalid-vault: a vault must be given by its absolute path');
    mock.saved.push({
      enabled: m.enabled,
      port,
      readOnly: m.readOnly,
      vaults: [...(m.vaults ?? [])],
    });
    let next: MCPStatus;
    if (!m.enabled) next = { running: false, port, url: '', error: '', sessions: 0 };
    else if (mock.disabledByProfile)
      next = { running: false, port, url: '', error: 'mcp-disabled', sessions: 0 };
    else if (mock.busy.has(port))
      next = { running: false, port, url: '', error: 'mcp-port-in-use', sessions: 0 };
    else
      next = {
        running: true,
        port,
        url: `http://127.0.0.1:${port}/mcp`,
        error: '',
        sessions: mock.status.sessions,
      };
    if (JSON.stringify(next) !== JSON.stringify(mock.status)) {
      mock.status = next;
      emit(Events.mcpStatus, next);
    }
  };
  return {
    mock,
    apply,
    api: { Status: (): Promise<MCPStatus> => Promise.resolve({ ...mock.status }) },
  };
}
