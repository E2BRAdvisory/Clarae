// Settings › Agents (MCP) (ADR-0079): turns the MCP server for external agents on and off, chooses its
// port and the vaults agents may use, shows what the server is doing and the snippets that connect each
// agent. The server follows AppSettings.mcp (the core applies it on Set); its state arrives from
// MCPAPI.Status and the mcp:status event. Shown only where the core has the server (capability mcpServer).
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { CloudMount } from '@clarae/cloud-features/port';
import { api, type AppSettings, type MCPSettings, type MCPStatus } from '../app/api';
import { Events } from '../app/events';
import { useRecentVaults } from '../state/queries';
import { useAppStore } from '../state/store';
import { useMounts } from '../sharing/queries';
import { featureOn, useManaged } from '../state/managed';
import { Icon } from '../shell/icons';
import { CopyButton } from '../ui/CopyButton';
import { errorMessage } from '../util/errors';
import { AGENTS, agentSnippets, mcpUrl, type AgentId } from './agentSnippets';

export const DEFAULT_MCP_PORT = 2309;
export const MCP_MIN_PORT = 1024;
export const MCP_MAX_PORT = 65535;

/** The settings as the core keeps them before the user touches them. */
export function mcpOf(s: Pick<AppSettings, 'mcp'>): MCPSettings {
  return {
    enabled: s.mcp?.enabled ?? false,
    port: s.mcp?.port || DEFAULT_MCP_PORT,
    readOnly: s.mcp?.readOnly ?? false,
    vaults: s.mcp?.vaults ?? [],
  };
}

/** The port a text field says, or null when it is not an integer in the range the core accepts. */
export function parsePort(text: string): number | null {
  if (!/^\d{1,5}$/.test(text.trim())) return null;
  const n = Number(text);
  return n >= MCP_MIN_PORT && n <= MCP_MAX_PORT ? n : null;
}

interface VaultChoice {
  path: string;
  name: string;
  kind: 'local' | 'shared' | 'missing';
}

/** Recent vaults and mounted shares, then the allowed paths that are neither any more (so they can be removed). */
function choices(
  recent: readonly { name: string; path: string }[],
  mounts: readonly CloudMount[],
  allowed: readonly string[],
): VaultChoice[] {
  const out = new Map<string, VaultChoice>();
  for (const m of mounts) {
    const l = m.local;
    if (l?.mounted && !l.revoked && l.path)
      out.set(l.path, { path: l.path, name: m.display_name, kind: 'shared' });
  }
  for (const v of recent)
    if (v.path && !out.has(v.path)) out.set(v.path, { path: v.path, name: v.name, kind: 'local' });
  for (const p of allowed)
    if (!out.has(p))
      out.set(p, { path: p, name: p.split(/[\\/]/).filter(Boolean).pop() ?? p, kind: 'missing' });
  return [...out.values()];
}

function Line({
  label,
  htmlFor,
  children,
}: {
  label: string;
  htmlFor?: string;
  children: ReactNode;
}) {
  return (
    <div className="row">
      <label htmlFor={htmlFor}>{label}</label>
      <div className="row-controls">{children}</div>
    </div>
  );
}

export function AgentsSection({
  settings,
  update,
}: {
  settings: AppSettings;
  update: (patch: Partial<AppSettings>) => Promise<void>;
}) {
  const { t } = useTranslation();
  const allowedByAdmin = useManaged((m) => featureOn(m.features, 'mcp_server'));
  const mcp = mcpOf(settings);
  const [status, setStatus] = useState<MCPStatus | null>(null);
  const [error, setError] = useState('');
  // What the user is typing in the port field; null while the field shows the saved port.
  const [portDraft, setPortDraft] = useState<string | null>(null);
  const portText = portDraft ?? String(mcp.port);
  const [portError, setPortError] = useState(false);
  const [agent, setAgent] = useState<AgentId>('claude-code');
  const heard = useRef(false);

  // The state: read once, then pushed. An event that arrives before the read ends wins over it.
  useEffect(() => {
    heard.current = false;
    let alive = true;
    const off = api.on(Events.mcpStatus, (s) => {
      heard.current = true;
      setStatus(s);
    });
    api.mcp
      .status()
      .then((s) => {
        if (alive && !heard.current) setStatus(s);
      })
      .catch((e: unknown) => alive && setError(errorMessage(e)));
    return () => {
      alive = false;
      off();
    };
  }, []);

  const recent = useRecentVaults();
  const mounts = useMounts();
  const list = choices(recent.data ?? [], mounts.data ?? [], mcp.vaults);

  // Saves a change of the settings; the core refuses an invalid one and the saved values come back.
  const save = async (patch: Partial<MCPSettings>): Promise<void> => {
    setError('');
    try {
      await update({ mcp: { ...mcp, ...patch } });
    } catch (e) {
      setError(errorMessage(e));
      try {
        useAppStore.getState().setSettings(await api.settings.get());
      } catch {
        /* the message above says what failed */
      }
    }
  };

  const commitPort = (): void => {
    const port = parsePort(portText);
    if (port === null) {
      setPortError(true);
      return;
    }
    setPortError(false);
    setPortDraft(null);
    if (port !== mcp.port) void save({ port });
  };

  const toggleVault = (path: string, on: boolean): void => {
    const vaults = on ? [...mcp.vaults, path] : mcp.vaults.filter((p) => p !== path);
    void save({ vaults });
  };

  const url = status?.running && status.url ? status.url : mcpUrl(mcp.port);
  const snippets = agentSnippets(url).filter((s) => s.agent === agent);

  let statusText: string;
  if (status?.error) statusText = errorMessage(new Error(`${status.error}: `));
  else if (status?.running)
    statusText = t('settings.mcpListening', { url: status.url, count: status.sessions });
  else if (mcp.enabled) statusText = t('settings.mcpStarting');
  else statusText = t('settings.mcpOff');

  return (
    <>
      <p className="mcp-warning small" role="note">
        {t('settings.mcpWarning')}
      </p>
      {!allowedByAdmin && (
        <p className="muted small managed-note">
          <Icon name="lock" size={14} /> {t('settings.managedByAdmin')}{' '}
          {t('settings.mcpManagedOff')}
        </p>
      )}
      <fieldset className="mcp-controls" disabled={!allowedByAdmin}>
        <Line label={t('settings.mcpEnabled')} htmlFor="mcpEnabled">
          <input
            id="mcpEnabled"
            type="checkbox"
            checked={mcp.enabled && allowedByAdmin}
            onChange={(e) => void save({ enabled: e.target.checked })}
          />
        </Line>
        <Line label={t('settings.mcpPort')} htmlFor="mcpPort">
          <input
            id="mcpPort"
            type="number"
            inputMode="numeric"
            min={MCP_MIN_PORT}
            max={MCP_MAX_PORT}
            value={portText}
            aria-invalid={portError}
            aria-describedby={portError ? 'mcpPortError' : undefined}
            onChange={(e) => {
              setPortDraft(e.target.value);
              setPortError(false);
            }}
            onBlur={commitPort}
            onKeyDown={(e) => {
              if (e.key === 'Enter') commitPort();
              if (e.key === 'Escape') {
                setPortDraft(null);
                setPortError(false);
              }
            }}
          />
          {portError && (
            <span id="mcpPortError" className="error small" role="alert">
              {t('settings.mcpPortInvalid', { min: MCP_MIN_PORT, max: MCP_MAX_PORT })}
            </span>
          )}
        </Line>
        <Line label={t('settings.mcpStatus')}>
          <span
            className={`mcp-status${status?.error ? ' error' : ' muted'}`}
            role="status"
            data-testid="mcp-status"
          >
            {statusText}
          </span>
        </Line>
        <Line label={t('settings.mcpReadOnly')} htmlFor="mcpReadOnly">
          <input
            id="mcpReadOnly"
            type="checkbox"
            checked={mcp.readOnly}
            aria-describedby="mcpReadOnlyHint"
            onChange={(e) => void save({ readOnly: e.target.checked })}
          />
          <span id="mcpReadOnlyHint" className="muted small">
            {t('settings.mcpReadOnlyHint')}
          </span>
        </Line>
        {error && (
          <p className="error small" role="alert">
            {error}
          </p>
        )}
        <div className="row mcp-vaults">
          <span id="mcpVaultsLabel">{t('settings.mcpVaults')}</span>
          <ul className="mcp-vault-list" aria-labelledby="mcpVaultsLabel">
            {list.length === 0 && <li className="muted small">{t('settings.mcpNoVaults')}</li>}
            {list.map((v, i) => (
              <li key={v.path}>
                <input
                  id={`mcpVault${i}`}
                  type="checkbox"
                  checked={mcp.vaults.includes(v.path)}
                  aria-describedby={`mcpVaultInfo${i}`}
                  onChange={(e) => toggleVault(v.path, e.target.checked)}
                />
                <label htmlFor={`mcpVault${i}`}>{v.name}</label>
                <span id={`mcpVaultInfo${i}`} className="muted small">
                  {t(`settings.mcpKind_${v.kind}`)} · <span className="mcp-path">{v.path}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
        {mcp.enabled && mcp.vaults.length === 0 && (
          <p className="muted small">{t('settings.mcpNoneAllowed')}</p>
        )}
      </fieldset>

      <h4 className="mcp-heading">{t('settings.mcpConnect')}</h4>
      <Line label={t('settings.mcpAgent')} htmlFor="mcpAgent">
        <select id="mcpAgent" value={agent} onChange={(e) => setAgent(e.target.value as AgentId)}>
          {AGENTS.map((a) => (
            <option key={a.id} value={a.id}>
              {a.id === 'generic' ? t('settings.mcpAgentGeneric') : a.name}
            </option>
          ))}
        </select>
      </Line>
      {snippets.map((s) => (
        <div key={s.id} className="agent-snippet" data-testid={`snippet-${s.id}`}>
          <div className="agent-snippet-head">
            <strong>{s.title}</strong>
            {s.file && s.file !== s.title && <span className="muted small">{s.file}</span>}
            <CopyButton
              text={s.code}
              label={t('settings.mcpCopy')}
              copiedLabel={t('settings.mcpCopied')}
              ariaLabel={t('settings.mcpCopyFor', { title: s.title })}
            />
          </div>
          <pre className="agent-code" tabIndex={0} aria-label={s.title}>
            <code>{s.code}</code>
          </pre>
          {s.noteKey && <p className="muted small">{t(`settings.${s.noteKey}`)}</p>}
        </div>
      ))}
    </>
  );
}
