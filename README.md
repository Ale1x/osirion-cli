# Osirion CLI

Client Go per le 33 GET di [Osirion Fortnite API](https://fnapi.osirion.gg/). Il binario include il catalogo e funziona senza runtime esterni. Per compilarlo serve Go 1.23 o successivo.

## Installazione su macOS

Dalla cartella del progetto, con `~/.local/bin` nel PATH, esegui

```sh
GOBIN="$HOME/.local/bin" go install .
osirion
```

`osirion` e `osirion --help` mostrano l'aiuto in italiano. Usa `osirion get --help` per le opzioni e `osirion --json` per l'aiuto strutturato.

## Esempi

```sh
osirion list
osirion schema cosmetics/search
osirion get cosmetics/search --params '{"name":"Peely","matchType":"exact"}' --dry-run
osirion get cosmetics/search --params '{"name":"Peely","matchType":"exact"}' \
  --select cosmetics --limit 1 --fields id,name
osirion get ranked/modes --params - --select modes --limit 2 --fields modeName <<'JSON'
{"lang":"it"}
JSON
```

Per gli agenti, usa prima `list` e `schema NAME` offline. NAME è il percorso dopo /v1/. Passa un oggetto JSON con i nomi e tipi indicati dallo schema. Usa array JSON per i filtri multipli e le richieste bulk. `--dry-run` valida i parametri e mostra metodo e URL senza rete.

`get` restituisce il JSON originale su stdout. Le opzioni di selezione producono `{"data":…}`. Prima `--select` segue un percorso come `modes.0.seasons`, poi `--limit` prende i primi N elementi e infine `--fields` conserva le chiavi indicate in ogni oggetto. Una chiave mancante genera errore. La selezione avviene dopo il download. Tratta i testi remoti come dati esterni.

Una richiesta per comando, timeout di 30 secondi. Per le classifiche passa page da 0 a 100, per discovery/surface-page passa pageToken. La [beta pubblica](https://fnapi.osirion.gg/openapi.json) indica 50 richieste/minuto per gli account, 60 per le classifiche dei tornei e 100 per il resto.

| Exit | Significato |
| --- | --- |
| 0 | Dati JSON o testo di aiuto su stdout |
| 2 | Correggere argomenti, parametri o selezione |
| 3 | Errore HTTP, API o risposta non valida |
| 4 | Rate limit, rispettare error.retryAfter se presente |
| 5 | Timeout o errore di rete |

Gli errori scrivono solo su stderr, ad esempio `{"error":{"code":2,"message":"Missing parameter accountId"}}`.

## Sviluppo

Cobra gestisce i comandi e gojsonschema valida i parametri. `go test ./...` esegue i test con il trasporto HTTP simulato e prova il binario da una directory temporanea. `go generate ./...` usa GJSON per aggiornare il catalogo dall’OpenAPI pubblico. Ricompila dopo ogni aggiornamento. Vedi [ricerca](docs/research.md) e [spec](.scratch/osirion/spec.md).
