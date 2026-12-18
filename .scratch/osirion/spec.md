# Osirion per agenti

## Problema
Un agente che interroga Fortnite deve conoscere parametri e formati diversi e può saturare il contesto scaricando interi cataloghi.

## Soluzione
Una CLI Go con Cobra incorpora uno snapshot del contratto ufficiale. L'aiuto è leggibile nel terminale e disponibile in JSON con --json. I comandi producono un documento JSON su stdout o un errore JSON su stderr con exit code stabile.

## Storie utente
- Come agente voglio elencare le operazioni e scoprirne input e campi di risposta senza rete.
- Voglio verificare una query JSON e la sua URL prima di spendere quota.
- Voglio interrogare ciascuna delle 33 GET, gestire il rate limit e distinguere gli errori correggibili.
- Voglio estrarre pochi record e campi da un risultato esteso.

## Decisioni
Comandi list, schema e get con percorsi relativi a v1. Parametri JSON da --params o stdin con --params -, --dry-run locale. Origine fissa HTTPS, timeout, una pagina per chiamata. --select segue chiavi separate da punti, --limit limita array, --fields proietta campi di oggetti. Dati integrali per default.

## Test
Verificare il processo CLI da argv e stdin a stdout, stderr e stato. Simulare solo il trasporto HTTP nei test offline e provare richieste pubbliche reali.

## Fuori ambito
Scritture, paginazione automatica e credenziali future. La beta è pubblica.
