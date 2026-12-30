# ADR-0028 — Le firmware vérifie TLS avec les autorités de Mozilla, sans repli sur `ws://`

**Statut** : Accepté — 2026-12-30

## Contexte

Le device envoie son token à la plateforme, puis au renderer. En `https://` et `wss://`, le chiffrement ne protège ce
token que si le device vérifie à qui il parle. [ADR-0016](0016-transports-declares-par-le-renderer.md) préfère `wss://`
à `ws://`, sans dire comment le firmware vérifie le certificat, ni ce qu'il fait quand la connexion échoue.

## Décision

**Le firmware vérifie le certificat avec les autorités de Mozilla**, fournies par le framework Arduino. Il contrôle la
chaîne et le nom d'hôte. Un certificat auto-signé est refusé, chez la plateforme comme chez le renderer.

**Dès qu'une adresse `wss://` figure dans la liste, aucune adresse `ws://` n'est essayée**, même si toutes les adresses
`wss://` échouent ou sont inutilisables.

## Alternatives écartées

**Une autorité compilée dans `settings.h`.** Elle permettrait un certificat privé. Mais l'utilisateur devrait la fournir,
et la remplacer par un flash avant son expiration. Et le renderer peut changer sans reflash : son autorité aussi.

**Une connexion chiffrée sans vérification.** Tout fonctionnerait, y compris l'auto-signé. Mais n'importe qui sur le
chemin pourrait se faire passer pour le serveur et recevoir le token.

**Se rabattre sur `ws://` quand `wss://` échoue.** Le device s'allumerait plus souvent. Mais il suffirait de bloquer
`wss://` pour obtenir le token en clair.

**Épingler l'empreinte du certificat**, déjà écarté par l'[ADR-0016](0016-transports-declares-par-le-renderer.md).

## Conséquences

- Un renderer sans certificat reconnu doit déclarer `ws://` seulement. S'il déclare les deux, un device ne s'y connecte
  pas.
- **Les dates des certificats ne sont pas vérifiées** : l'option est désactivée dans le framework précompilé, et le device
  n'a pas l'heure au démarrage. Un certificat expiré est accepté.
- La liste des autorités suit la version du framework : elle ne change que par un flash.
- La bibliothèque WebSocket accepte tout certificat, sans le dire, quand on ne lui donne pas d'autorités. Toute connexion
  `wss://` doit passer par `RendererSocket::open`, qui les donne.
- À revoir si le firmware est compilé avec ESP-IDF, ou si un renderer auto-hébergé doit chiffrer sur le réseau local.
