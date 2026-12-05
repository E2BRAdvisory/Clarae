# ADR-0079 — Server MCP integrato nel client desktop

|                       |                                                                                                                                                                                                                  |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Stato**             | proposta (2026-12-04)                                                                                                                                                                                            |
| **Data**              | 2026-12-04                                                                                                                                                                                                       |
| **Riferimenti spec**  | V-02/D-01 (architettura chiusa), D-06 (perimetro per-vault), §2.2.1, §2.5, §2.6.6 (Config Profile), §3.7, C.2; [ADR-0064](0064-terminale-integrato-e-finestra-separata.md) come modello di funzione solo desktop |
| **Devia dallo spec?** | sì: una nuova interfaccia esterna del client (riga nuova di §2.2.1, §2.5 e C.2; flag `features.mcp_server` in §2.6.6). Serve l'aggiornamento di `Specifications.md` da parte dell'owner.                         |
| **Superfici**         | solo desktop (capability `mcpServer`); workbench web e console no, eccezione di parità («una pagina non può aprire una porta locale»); voce `mcp-server`                                                         |

## Contesto

Richiesta dell'owner del 2026-12-04: agenti AI esterni (Claude Code, Codex, opencode, pi e simili) devono poter lavorare sui vault di Clarae notanda tramite il Model Context Protocol (MCP). Un agente elenca i vault, ne seleziona uno e ci fa tutte le operazioni CRUD su file e cartelle: elenco e albero; creazione, lettura, scrittura, rinomina, spostamento e cancellazione di note, disegni, canvas, basi e documenti della suite (ADR-0074).

Il server si accende e si spegne dalle impostazioni, su una porta configurabile (default **2309**). La pagina delle impostazioni mostra gli snippet di configurazione dei principali agenti.

Oggi gli agenti possono già modificare i file del vault direttamente sul disco, perché il vault è una cartella di file ordinari. Così però ignorano le regole del core:

- l'hash atteso, per non sovrascrivere modifiche esterne;
- la riscrittura dei link al rename;
- il cestino;
- i vault in sola lettura;
- l'identità dei file per il sync (`sync.Renamed`).

Inoltre non vedono i vault condivisi montati nella data dir. Un server MCP nel core fa passare le operazioni dagli stessi binding della UI.

Il tag di build `mcp` di Wails v3 (server di debug su :9099) resta vietato nei binari di rilascio (`internal/shell/buildtags.go`, `scripts/release/check-build-tags.sh`). Questa decisione non lo usa e non lo riguarda.

Decisioni dell'owner (2026-12-04):

- nessuna autenticazione;
- cancellazione solo nel cestino;
- lista consentita dei vault esposti;
- nessuna conferma in app, con un interruttore di sola lettura.

## Decisione

1. **Server.**
   - SDK ufficiale `github.com/modelcontextprotocol/go-sdk` (v1.8.0), trasporto Streamable HTTP con stato su `http://127.0.0.1:<porta>/mcp`.
   - Pacchetto `apps/desktop/internal/mcpserver`, solo nella build nativa (`!js`). Dipende da un'interfaccia `Core` implementata nel pacchetto `app` sopra i binding esistenti (`VaultAPI`, `LinksAPI`, `SearchAPI`, `TemplatesAPI`, `BasesAPI`, `OfficeAPI`).
   - Il server appartiene al core, non alla finestra: si avvia in `App.Startup` se è acceso e si ferma in `App.Shutdown`.
2. **Impostazioni a livello di app.**
   - `AppSettings.MCP = {enabled, port, readOnly, vaults[]}`: spento di default, porta 2309 (validata fra 1024 e 65535), lista consentita vuota.
   - Un cambio di impostazioni avvia, ferma o riavvia il listener.
   - Una porta occupata non blocca l'app e compare nello stato (`MCPAPI.Status`, evento `mcp:status`).
   - Flag del Config Profile `features.mcp_server` (default acceso), con cui l'amministratore può spegnere la funzione.
3. **Sicurezza senza autenticazione.**
   - Il listener ascolta solo su `127.0.0.1`.
   - Protezione DNS-rebinding dell'SDK attiva (Host non locale → 403).
   - Ogni richiesta con un header `Origin` è rifiutata, così una pagina del browser non può chiamare il server.
   - Limite al corpo delle richieste e alle dimensioni in lettura (testo 4 MiB, binari 32 MiB come `MaxBinaryBytes`).
   - Ogni chiamata va nel log, senza contenuti.
   - Senza vault nella lista consentita l'agente non vede nulla.
   - La pagina delle impostazioni dice in chiaro che ogni programma locale dell'utente può accedere ai vault consentiti.
4. **Vault.**
   - `list_vaults` restituisce i vault della lista consentita fra recenti, mount condivisi e aperti.
   - `open_vault` apre un vault, se serve, e lo seleziona per la sessione MCP: ogni sessione ha il suo vault.
   - I vault aperti hanno un **conteggio dei possessori** (`ui`, `mcp:<sessione>`): la UI che cambia vault non chiude un vault usato da un agente, e viceversa.
   - Un vault privato bloccato rifiuta le operazioni (`vault-locked`); un vault in sola lettura per l'utente rifiuta le scritture (`read-only`).
5. **Tool.**
   - Lettura: `list_vaults`, `open_vault`, `current_vault`, `list_tree`, `list_files` (per tipo), `stat`, `read_file`, `search`, `get_links`.
   - Scrittura: `create_folder`, `create_file` (vuoto per tipo, con contenuto o da template), `write_file` (con `expected_hash`), `rename`, `move` (con riscrittura dei link di default), `delete` (solo cestino, secondo `TrashMode`).
   - `.clarae/` e `.trash/` restano fuori dagli elenchi e sono rifiutati in scrittura.
   - Con la sola lettura accesa i tool di scrittura non si registrano e le sessioni ricevono `tools/list_changed`.
   - Gli errori portano i codici dei binding (`conflict`, `exists`, `not-found`, `invalid-path`, …).
6. **UI.**
   - Sezione «Agenti (MCP)» delle impostazioni, visibile solo con la capability `mcpServer`: interruttore, porta, stato, sola lettura, vault consentiti.
   - Snippet con un pulsante «Copia» per Claude Code, Codex, opencode, pi (con adattatore MCP) e per i client che supportano solo stdio (`mcp-remote`).
   - Un evento `vault:paths-renamed` aggiorna tab, segnalibri e icone dopo rinomine e cancellazioni fatte dall'agente.

## Alternative considerate

- **Server MCP stdio separato** (un eseguibile lanciato dall'agente) che legge il vault su disco: scartato. Duplica il core (indice, link, sync), non vede i vault aperti né i mount, e scrive in concorrenza con l'app senza le sue regole.
- **Autenticazione con bearer token** nel keychain: proposta e non scelta dall'owner, che preferisce la semplicità di configurazione. Il rischio residuo è un processo locale dell'utente che legge e scrive i vault consentiti; è mitigato dallo spegnimento di default, dalla lista consentita e dalla sola lettura. Si può aggiungere in seguito senza cambiare i tool.
- **Conferma in app per ogni operazione distruttiva**: scartata. Blocca gli agenti autonomi, e le operazioni sono già recuperabili (cestino, storico).
- **Cancellazione definitiva**: scartata (D-04, nessuna perdita silenziosa).
- **Riuso del dispatcher `rpc` come tool generici** (`call(service, method, args)`): scartato. Espone l'intera superficie dei binding senza schemi utili all'agente e senza le regole di perimetro.

## Conseguenze

- Il client desktop apre una porta locale per scelta dell'utente: la cosa va dichiarata nella guida utente e in quella dell'amministratore (flag `features.mcp_server`).
- Nuova dipendenza Go (`go-sdk`) nel modulo desktop, assente dal core WebAssembly.
- Il conteggio dei possessori dei vault aperti cambia `CloseVault` e va coperto dai test di `openvault_test.go`.
- Gli snippet degli agenti seguono formati che cambiano spesso: si verificano a ogni rilascio e sono testati come funzione pura.
- Da riconsiderare: un token facoltativo, se un giorno il server dovrà ascoltare oltre il loopback (oggi escluso); le risorse MCP (`resources/`) e i prompt, oggi non previsti.
