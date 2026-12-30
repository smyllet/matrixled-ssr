# Exemples de messages du plan de contrôle

Un message complet par fichier, enveloppe comprise, tel que spécifié dans
[PROTOCOL-CONTROL.md](../../docs/PROTOCOL-CONTROL.md). La spec reste la référence : un exemple qui la contredit est faux.

| Fichier | Émetteur | Ce que les tests vérifient |
|---------|----------|----------------------------|
| `renderer_hello.json` | renderer | Le renderer l'émet avec ces champs, Adonis l'accepte |
| `sync_full.json` | Adonis | Adonis l'émet avec ces champs, le renderer l'applique |

Les deux devices de `sync_full.json` ont chacun un token, à présenter dans `DEVICE_HELLO`. Ces tokens sont publics et ne
servent qu'aux tests :

| Device | Token |
|--------|-------|
| `1f0e4c52-6a0b-4d3f-9a55-0b6d3c1a7e01` | `mxd_0123456789ab_a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1` |
| `1f0e4c52-6a0b-4d3f-9a55-0b6d3c1a7e02` | `mxd_ba9876543210_b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2` |
