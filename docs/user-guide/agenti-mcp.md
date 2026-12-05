# Agenti AI e MCP

Clarae notanda può far lavorare sui vostri vault un **agente AI** esterno, come Claude Code, Codex, opencode o pi. Il collegamento usa il **Model Context Protocol** (MCP): l'app apre una porta sul vostro computer e l'agente, con i suoi strumenti, elenca i vault che avete consentito, legge e cerca nei file, ne crea, li modifica, li rinomina, li sposta e li cancella.

Esiste **solo nel client desktop** (macOS, Windows, Linux). Il workbench web non ha il server MCP, perché una pagina web non può aprire una porta locale. Ogni operazione dell'agente passa dalle stesse regole dell'interfaccia: protezione contro le sovrascritture, link riscritti, cestino, vault in sola lettura.

> **Attenzione: non c'è autenticazione.** Finché il server è acceso, **qualsiasi programma in esecuzione sul vostro computer** può leggere e modificare i vault che avete consentito: non solo l'agente che avete configurato. Il server ascolta soltanto su questo computer (`127.0.0.1`) e rifiuta le richieste che arrivano da una pagina web, quindi un sito aperto nel browser non può usarlo. Per questo il server è **spento** finché non lo accendete, vede **solo i vault che consentite** e ha un interruttore di **sola lettura**. Consentite solo vault di cui accettate che un programma locale possa cambiare tutto.

## Accendere il server

1. Aprite le impostazioni (`Mod+,`) e scegliete la sezione **Agenti (MCP)**. La sezione compare solo nel client desktop e solo se l'amministratore non ha spento la funzione.
2. In **Vault accessibili** spuntate i vault che l'agente può usare. Senza nessun vault spuntato l'agente vede un elenco vuoto.
3. Accendete **Server MCP attivo**. La riga **Stato** diventa «In ascolto su http://127.0.0.1:2309/mcp» e indica quanti agenti sono collegati.

Il server si ferma con lo stesso interruttore e quando chiudete l'app: le sessioni degli agenti terminano e i vault che tenevano aperti tornano a essere gestiti da voi. All'avvio successivo si riaccende da solo, se lo avevate lasciato acceso.

## Porta e stato

- **Porta:** 2309 di default; si può cambiare con un numero intero da 1024 a 65535. Cambiandola mentre il server è acceso, il server si riavvia sulla nuova porta e gli agenti già configurati vanno aggiornati (gli snippet della sezione mostrano l'indirizzo giusto).
- **Porta già in uso:** se un altro programma, o un'altra istanza di Clarae notanda, ha la porta, il server non parte e l'app continua a funzionare. La sezione mostra l'errore «La porta è usata da un altro programma o da un'altra istanza dell'applicazione: scegline un'altra.» Scegliete un'altra porta.
- **Il server non riesce a mettersi in ascolto** per un altro motivo: la sezione rimanda al log.
- **Funzione spenta dall'amministratore:** la sezione mostra «L'amministratore ha spento il server MCP.» e l'interruttore non si può usare (vedi [Profili, quote e audit](../admin-guide/profili-quote-audit.md)).

## Vault accessibili e sola lettura

L'elenco **Vault accessibili** contiene i vault recenti e i vault condivisi con voi aperti come cartella (mount). Ogni riga dice se il vault è una cartella di questo computer o un vault condiviso. Una voce che non è più tra i recenti resta spuntata, con l'etichetta «Non più nell'elenco», finché non la togliete.

- Togliere un vault dall'elenco mentre un agente lo sta usando **interrompe subito** l'accesso di quella sessione: il vault non è più selezionato (`no-vault-selected`) e `open_vault` non lo trova più (`vault-not-found`).
- **Sola lettura:** l'interruttore toglie all'agente gli strumenti che creano, modificano, spostano o eliminano file. Chi è già collegato riceve l'avviso che l'elenco degli strumenti è cambiato.
- Un vault condiviso con voi come **lettore** è sempre in sola lettura per l'agente (`read-only`).
- Un **vault privato bloccato** (la passphrase non è stata inserita) non si può usare: l'agente riceve `vault-locked` e dovete sbloccarlo voi nell'app. I vault privati sbloccati si usano come gli altri.

## Gli strumenti dell'agente

L'agente sceglie **un vault per sessione** con `open_vault`; tutti gli altri strumenti lavorano su quel vault. I percorsi sono relativi alla radice del vault e usano `/`.

**Lettura** (sempre disponibili):

| Strumento        | Che cosa fa                                                                                                                                                           |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `list_vaults`    | Elenca i vault consentiti: `id`, nome, tipo (`local`, `private`, `shared`), sola lettura, bloccato, aperto, selezionato.                                              |
| `open_vault`     | Seleziona il vault della sessione (lo apre se serve); `vault` è l'id o il nome. Richiamarlo per cambiare vault.                                                       |
| `current_vault`  | Dice quale vault ha selezionato la sessione e il suo stato.                                                                                                           |
| `list_tree`      | Elenca le cartelle sotto `path` fino a `depth` livelli (3 di default, al massimo 10), con il numero di file e sottocartelle.                                          |
| `list_files`     | Elenca i file, filtrabili per `kind` (nota, disegno, canvas, base, foglio, documento, presentazione, cad, webapp, allegato, altro), cartella e `recursive`; a pagine. |
| `stat`           | Tipo, dimensione, data di modifica e hash di un file o di una cartella.                                                                                               |
| `read_file`      | Legge un file: testo fino a 4 MiB, gli altri formati in base64 fino a 32 MiB; restituisce l'hash da passare a `write_file`.                                           |
| `search`         | Ricerca nel vault con la sintassi dell'app (parole, «frasi», `OR`, `-esclusione`, `file:`, `path:`, `tag:`, …); restituisce i file con un estratto.                   |
| `get_links`      | Link in uscita di una nota (con quelli non risolti) e backlink.                                                                                                       |
| `list_templates` | Elenca i template del vault; il `ref` di uno si passa a `create_file`.                                                                                                |

**Scrittura** (non disponibili con la sola lettura accesa):

| Strumento       | Che cosa fa                                                                                                                                                                                                             |
| --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `create_folder` | Crea una cartella con le cartelle mancanti; se esiste già non è un errore.                                                                                                                                              |
| `create_file`   | Crea un file nuovo e non ne sovrascrive mai uno esistente (`exists`). Vuoto per tipo (nota, disegno, canvas, base, kanban, foglio, documento, presentazione, cad), con `content`, con `content_base64` o da `template`. |
| `write_file`    | Sostituisce il contenuto di un file esistente; richiede `expected_hash`. Per i disegni e i canvas il contenuto deve essere JSON valido.                                                                                 |
| `rename`        | Rinomina un file o una cartella (`new_name`, senza cartelle); un file conserva l'estensione se il nuovo nome non ne ha una.                                                                                             |
| `move`          | Sposta un file o una cartella in `to_folder` (creata se manca; vuoto = radice).                                                                                                                                         |
| `delete`        | Sposta un file o una cartella nel cestino.                                                                                                                                                                              |

## Come si comporta

- **Cancellare significa cestino.** `delete` non elimina mai definitivamente: il file va nel cestino di sistema o nella cartella `.trash/` del vault, come avete scelto in _Impostazioni → File e link_, e si può ripristinare.
- **Nessuna sovrascrittura silenziosa.** `write_file` vuole l'hash che `read_file` ha restituito. Se il file è cambiato nel frattempo (lo state modificando voi, o è arrivato dalla sincronizzazione) la scrittura fallisce con `conflict` e non scrive nulla: l'agente deve rileggere e unire.
- **Link riscritti.** `rename` e `move` riscrivono i link delle altre note che puntano al file, a meno che l'agente passi `update_links: false`. L'esito dice quanti file sono stati aggiornati.
- **Cartelle dell'app escluse.** `.clarae/` e `.trash/` non compaiono negli elenchi e le scritture lì sono rifiutate (`invalid-path`).
- **«Cartelle da nascondere» non si applica.** L'impostazione _Cartelle da nascondere_ vale solo per l'esplora file: l'agente vede e può modificare anche quelle cartelle.
- **Errori con un codice.** Ogni errore comincia con un codice (`conflict`, `exists`, `not-found`, `read-only`, `vault-locked`, `vault-not-allowed`, `invalid-path`, `too-large`, …).
- **L'interfaccia segue.** Esplora file, schede aperte, segnalibri e icone si aggiornano mentre l'agente lavora. Se l'agente rinomina o sposta un file aperto in una scheda, la scheda segue il nuovo percorso; se lo cancella, la scheda si chiude. Vale per il vault che avete in primo piano.
- **Più agenti, più vault.** Ogni sessione ha il suo vault selezionato. Un vault usato da un agente non si chiude se cambiate vault nell'interfaccia, e viceversa. Gli agenti non cambiano l'ordine dei vault recenti.
- **Un registro senza contenuti.** Ogni chiamata è annotata nel log dell'app (strumento, vault, esito, durata), senza percorsi né contenuti.

## Configurare un agente

La sezione **Agenti (MCP)** mostra, per ogni agente, gli snippet con il pulsante **Copia**: usano l'indirizzo effettivo del server. I formati degli agenti cambiano spesso: se uno snippet non funziona, controllate la documentazione dell'agente. Con la porta predefinita:

**Claude Code**

```bash
claude mcp add --transport http clarae http://127.0.0.1:2309/mcp
```

Oppure un file `.mcp.json` nella cartella del progetto:

```json
{
  "mcpServers": {
    "clarae": {
      "type": "http",
      "url": "http://127.0.0.1:2309/mcp"
    }
  }
}
```

**Claude Desktop**

Claude Desktop avvia dal suo file di configurazione solo server con un comando: una voce con `type` e `url` viene ignorata, con l'avviso «Impossibile caricare alcuni server MCP». I connettori delle impostazioni di Claude raggiungono i server dal cloud, quindi non vedono `127.0.0.1`. Serve il ponte `mcp-remote` (richiede Node.js). Il file è `~/Library/Application Support/Claude/claude_desktop_config.json` su macOS e `%APPDATA%\Claude\claude_desktop_config.json` su Windows:

```json
{
  "mcpServers": {
    "clarae": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "http://127.0.0.1:2309/mcp"]
    }
  }
}
```

Dopo la modifica uscite da Claude e riapritelo.

**Codex**

```bash
codex mcp add clarae --url http://127.0.0.1:2309/mcp
```

Oppure in `~/.codex/config.toml`:

```toml
[mcp_servers.clarae]
url = "http://127.0.0.1:2309/mcp"
```

**opencode**, in `opencode.json`:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "clarae": {
      "type": "remote",
      "url": "http://127.0.0.1:2309/mcp",
      "enabled": true
    }
  }
}
```

Oppure da riga di comando (in alcune versioni il comando è interattivo):

```bash
opencode mcp add clarae --url http://127.0.0.1:2309/mcp
```

Le versioni recenti di opencode possono annidare i server sotto `mcp` → `servers`: se la voce non viene letta, controllate la documentazione di opencode.

**pi** richiede l'estensione adattatore MCP (le versioni recenti, dalla 0.99, leggono nativamente i file MCP):

```bash
pi install npm:pi-mcp-adapter
```

poi `~/.pi/agent/mcp.json` (oppure `.mcp.json` nella cartella del progetto):

```json
{
  "mcpServers": {
    "clarae": {
      "url": "http://127.0.0.1:2309/mcp"
    }
  }
}
```

**Client che parlano solo stdio:** `mcp-remote` inoltra il server HTTP su stdio.

```bash
npx -y mcp-remote http://127.0.0.1:2309/mcp
```

Poi chiedete all'agente, per esempio, «elenca i miei vault di Clarae notanda e apri quello che si chiama Demo».

## Limiti noti

- **Nessuna autenticazione.** Vedi l'avvertenza all'inizio: ogni programma locale può usare il server mentre è acceso.
- **Il tempo massimo di una chiamata (2 minuti) è indicativo:** le operazioni già avviate sul vault non si interrompono allo scadere.
- **File aperto con modifiche non salvate.** Se un agente rinomina, sposta o cancella un file aperto in una scheda con modifiche non salvate, l'editor può riscriverlo con il vecchio percorso: il caso non è gestito. Salvate o chiudete i file su cui l'agente sta per lavorare.
- **Viste che si aggiornano in ritardo.** Ricerca, tag e backlink mostrano subito le note `.md` nuove, ma non i file di altro tipo (fogli, documenti, presentazioni e altri) creati da un agente: compaiono alla modifica successiva.
- **Vault condivisi (mount) senza rete.** Un vault condiviso (mount) aperto da un agente viene aperto come cartella locale, senza collegarsi alla rete.
- **Vault privati.** L'elenco dei vault consentiti non distingue i vault privati: quelli tra i recenti compaiono come cartelle locali.
- **Una sessione, un vault** alla volta; protocolli MCP senza sessione (2026-07-28 e successivi) non sono supportati.
