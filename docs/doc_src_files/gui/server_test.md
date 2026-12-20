# Tests unitaires du serveur HTTP/SSE (`src/gui/server_test.go`)

Fichier source associé : `src/gui/server_test.go`

## Description

Suite de tests unitaires Go ciblant le routeur HTTP `buildHTTPHandler`, le flux Server-Sent Events (`/api/events`), la sérialisation `writeJSON`, le décodage d'arguments `decodeArg` et l'ensemble des méthodes RPC exposées par `dispatchAppCall`.
Le processus de test utilise un expéditeur de notifications inoffensif pour éviter les notifications de bureau, y compris lorsque certains tests activent cette préférence.

## Cas couverts

- `TestHTTPHandlerHealthStaticAndErrors` : `/api/health`, fichiers statiques (`fstest.MapFS`), codes HTTP `405` (méthode non-POST), `404` (méthode vide ou contenant `/`), `400` (JSON malformé) et `500` (méthode RPC inconnue).
- `TestHTTPHandlerSSEEvents` : garde `http.Flusher` absent (`500`) et flux SSE nominal recevant un événement `generation:progress` puis se terminant proprement sur annulation de contexte.
- `TestHTTPServerUsesNoopNotificationSender` : vérifie que le mode serveur E2E ne transmet pas les notifications système, même lorsque le réglage est activé.
- `TestDispatchAppCallAllMethodsAndDecodeErrors` : exécution de toutes les méthodes RPC de `dispatchAppCall` ainsi que la validation des erreurs de typage `decodeArg` sur chaque paramètre.
