# Ricerca: Design di una CLI Agent-Friendly per Osirion Fortnite API

Sintesi progettuale basata esclusivamente su fonti primarie per la realizzazione di una CLI orientata agli agenti LLM sopra la **Osirion Fortnite Public API** (`v0.5.30`) [O1], integrando i principi di tool design di **Anthropic** [A1] e i pattern architetturali di **Google Workspace CLI (`gws`)** [G1, G2, G3].

---

## 1. Fonti Primarie

- **[A1]** Anthropic Engineering, *"Writing effective tools for agents — with agents"* (11 settembre 2025) — <https://www.anthropic.com/engineering/writing-tools-for-agents>
- **[G1]** Google Workspace CLI (`googleworkspace/cli`), `README.md` — <https://github.com/googleworkspace/cli/blob/main/README.md> (con riferimenti alla guida ufficiale `gwscli`: <https://developers.google.com/workspace/guides/workspace-cli>)
- **[G2]** Google Workspace CLI (`googleworkspace/cli`), `AGENTS.md` — <https://github.com/googleworkspace/cli/blob/main/AGENTS.md>
- **[G3]** Google Workspace CLI (`googleworkspace/cli`), `skills/gws-shared/SKILL.md` (`v0.22.5`) — <https://github.com/googleworkspace/cli/blob/main/skills/gws-shared/SKILL.md>
- **[O1]** *Osirion Fortnite Public API* — specifica OpenAPI `3.0.3` (`v0.5.30`), <https://fnapi.osirion.gg/openapi.json>.

---

## 2. Evidenze Chiave dalle Fonti

### 2.1 Anthropic: Tool Ergonomici per Sistemi Non-Deterministici [A1]

1. **Workflow ad alto impatto invece di soli thin wrapper 1:1**: gli agenti hanno una *context window* limitata, a differenza della memoria economica del software tradizionale [A1]. Esporre endpoint che restituiscono intere collezioni costringe il modello a scansioni brute-force token-per-token; è preferibile consolidare operazioni multi-step frequenti e privilegiare la ricerca mirata rispetto al listing integrale [A1].
2. **Namespacing esplicito**: raggruppare i comandi per servizio e risorsa con prefissi/gerarchie coerenti riduce gli errori di selezione quando l'agente opera con decine di strumenti [A1].
3. **Contesto ad alto segnale e controllo della verbosità**: gli LLM ragionano meglio su nomi leggibili ed etichette semantiche che su UUID o hash opachi [A1]. Quando gli ID tecnici servono a chiamate successive, conviene offrire un selettore di densità (es. `concise` vs `detailed`, che nei benchmark interni Slack di Anthropic riduce il consumo da 206 a 72 token, circa un terzo) [A1].
4. **Efficienza dei token e troncamento guidato**: combinare filtri, paginazione, selezione di range e limiti di default (Claude Code tronca gli output dei tool a 25.000 token di default) [A1]. Ogni risposta troncata o errore di validazione deve istruire l'agente su come affinare la chiamata successiva anziché restituire codici opachi o stack trace [A1].
5. **Descrizioni e parametri non ambigui, validati tramite eval**: documentare formati di query, vincoli impliciti e relazioni tra risorse come per un nuovo membro del team (es. `account_id` invece di `user`), verificando le scelte con valutazioni multi-step realistiche [A1].

### 2.2 Google Workspace CLI (`gws`): Pattern Operativi di una CLI per Agenti [G1, G2, G3]

1. **Superficie guidata dallo schema + comandi helper `+`**: `gws` costruisce dinamicamente l'albero `clap` dal Discovery Document di Google [G1, G2] e affianca comandi curati ad alto livello con prefisso `+` (`+triage`, `+agenda`, `+standup-report`, `+send`) che non collidono mai con i metodi generati dall'API [G1]. La nuova CLI ufficiale Google (`gwscli`) spinge ulteriormente questo principio esponendo direttamente un set curato di comandi pensati per agenti invece di un comando per ogni metodo REST [G1].
2. **Contratto JSON-first e separazione `stdout`/`stderr`**: `stdout` emette JSON strutturato di default (`--format json`, con `table`, `yaml`, `csv` opzionali) per successi, errori e metadati [G1, G3]; log diagnostici e suggerimenti operativi (es. URL di attivazione API su `403`) vanno su `stderr` per non rompere il parsing [G1, G2].
3. **Introspezione runtime dello schema**: `gws schema <metodo>` permette all'agente di ispezionare parametri e payload on-demand senza caricare l'intera specifica nel prompt iniziale [G1, G2].
4. **Paginazione streaming protetta**: `--page-all` emette NDJSON (una pagina JSON per riga) con guardrail `--page-limit <N>` (default `10`) e `--page-delay <MS>` (default `100` ms) [G1, G3].
5. **Exit code semantici, `--dry-run` e `SKILL.md`**: codici di uscita tipizzati (`0` successo, `1` API error, `2` auth, `3` validazione argomenti, `4` discovery/schema, `5` errore interno) evitano il parsing fragile dei messaggi d'errore [G1]; `--dry-run` valida localmente la richiesta prima dell'invio [G1, G3]; credenziali risolte con precedenza deterministica via env/file senza blocchi interattivi e pacchetti `SKILL.md` forniscono regole di sicurezza ed escaping shell [G1, G3].

### 2.3 Fatti Tecnici della Osirion Fortnite Public API (`v0.5.30`) [O1]

- **Superficie**: **33 endpoint**, tutti **`GET` read-only** su `https://fnapi.osirion.gg/v1/...`, suddivisi in **17 tag** (`Accounts`, `Stats`, `Ranked`, `Cosmetics`, `Shop`, `Tournaments`, `Discovery`, `Links`, `News`, `Season Passes`, `Maps`, `Quests`, `Weapons`, `Augments`, `Playlists`, `Affiliates`, `AES`) e **146 schemi** (`114 KB` di JSON) [O1]. Tutti i parametri sono in `query` [O1].
- **Stato Beta, Auth e Latenza**: attualmente aperta senza autenticazione obbligatoria (`security` assente), ma `components.securitySchemes.api_key` predispone già l'header `api_key` (*"API keys are not available yet"*) per rate limit superiori e futuro gating degli endpoint account; i tempi di risposta lenti sono documentati come collo di bottiglia noto in beta [O1].
- **Rate limit per categoria**: **50 req/min** sugli endpoint account, **60 req/min** sulle leaderboard tornei, **100 req/min** su tutti gli altri endpoint [O1].
- **Envelope ed errori**: tutte le risposte `200` restituiscono `{ "success": true, ... }`; gli errori restituiscono `ApiErrorResponse` `{ "success": false, "errorCode", "errorMessage" }` con `ApiErrorCode` in `["VALIDATION_ERROR", "NOT_FOUND", "RATELIMITED", "INTERNAL_QUERY_ERROR", "INTERNAL_ERROR"]` [O1].
- **Attriti specifici per un agente**:
  - **Rischio di context bloat**: cataloghi monolitici non paginati lato server (`/v1/cosmetics`, `/v1/weapons`, `/v1/quests`, `/v1/shop/item-shop`, `/v1/tournaments`, `/v1/maps`) contengono oggetti annidati pesanti (es. `Cosmetic` include `shopHistory` dal 2025, `variants`, `gameplayTags`, `path` e URL multipli) [O1].
  - **Dipendenza da ID opachi**: `/v1/stats/account` e `/v1/ranked/account-ranks` richiedono `accountId` esadecimale a 32 caratteri (`^([a-f0-9]{32}|epic)$`), ottenibile anche risolvendo il nome tramite `/v1/accounts/lookup-by-display-name` [O1].
  - **Campi deprecati**: in `AccountLookupByDisplayNameDataResponse`, `accountId` e `accountDetails` top-level sono `deprecated: true` a favore dell'array `accounts` [O1].
  - **Serializzazione query e paginazione eterogenee**: i bulk endpoint `/v1/accounts/lookup-by-account-id-bulk` (max `100`) e `/v1/links/lookup-bulk` (max `25`) usano `style: form, explode: false` (CSV), mentre `/v1/cosmetics/search` usa `style: form, explode: true` (parametri ripetuti); la paginazione usa `pageToken` su `/v1/discovery/surface-page` ma un indice `page` (`0..100`, default `0`) su `/v1/tournaments/leaderboard` [O1].
  - **Vincoli condizionali**: `playerPageId` è obbligatorio su `/v1/discovery/surface` quando `surfaceType=PLAYER_PAGE`; `linkCode` su `/v1/news` è valido solo con `mode=creative`; `lang` (enum a 18 lingue, default `en`, incluso `it`) è supportato su 26 dei 33 endpoint [O1].

---

## 3. Scelte per Osirion

### Scoprire il comando con poco contesto
Un agente che vuole il nome di una modalità può partire dal catalogo, poi chiedere solo lo schema di ranked/modes. La CLI di Google Workspace espone introspezione dei metodi e anteprima delle richieste. Per Osirion lo snapshot locale rende entrambe disponibili anche offline. [Google Workspace CLI](https://github.com/googleworkspace/cli)

### Misurare il costo della risposta
Anthropic raccomanda di valutare consumo di token, numero di chiamate ed errori su compiti reali. Qui il caso di prova è ottenere un solo nome senza trasferire al modello tutta la cronologia delle stagioni. Il limite lato client riduce il testo nel contesto, mentre il trasferimento HTTP resta completo. [Anthropic, Writing effective tools for agents](https://www.anthropic.com/engineering/writing-tools-for-agents)

### Serializzare e gestire le quote
Osirion espone 33 GET. Il parametro name di cosmetics/search accetta più valori ripetuti. linkCodes e accountIds usano invece liste CSV con massimi rispettivamente di 25 e 100. La beta pubblica distingue tre fasce di quota. Per questo la CLI effettua una chiamata per volta e comunica Retry-After al chiamante quando disponibile. [OpenAPI di Osirion](https://fnapi.osirion.gg/openapi.json) · [OpenAPI, serializzazione dei parametri](https://spec.openapis.org/oas/v3.0.3#parameter-object)
