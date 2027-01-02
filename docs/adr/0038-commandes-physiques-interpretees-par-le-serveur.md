# ADR-0038 — Le device envoie les commandes physiques brutes, le serveur décide de leur effet

**Statut** : Accepté — 2027-01-02. Pas encore implémenté.

## Contexte

Un encodeur et des boutons doivent agir sur ce qui est affiché. Aucun message du protocole ne transporte encore une interaction.

## Décision

**Le device envoie l'événement brut** : tel bouton appuyé, tel encodeur tourné de tant de crans. **Le serveur décide de
l'effet**, réglé par device dans le dashboard, avec des effets par défaut. Une scène pourra plus tard le remplacer.

**Sans connexion, une commande est perdue**, jamais mise en attente. Seule exception : un appui long ouvre la
reconfiguration, sans serveur.

## Alternatives écartées

**L'effet choisi dans la carte.** Il serait immédiat et marcherait hors ligne. Mais chaque nouvel effet demanderait une mise à
jour du firmware, et un firmware personnel devrait tous les réécrire.

**Mettre les commandes en attente.** Aucun appui ne serait perdu. Mais un appui appliqué dix minutes plus tard surprend.

**Un potentiomètre.** Sa position absolue contredit la valeur dès qu'elle change depuis le dashboard.

## Conséquences

- L'effet arrive après un aller-retour réseau. Ce délai est à mesurer.
- Le protocole device reçoit un nouveau message montant, que le simulateur envoie aussi avec des commandes virtuelles.
- Le renderer et la plateforme doivent se partager le traitement : à spécifier avec l'implémentation.
