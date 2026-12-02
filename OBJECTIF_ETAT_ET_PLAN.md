# TunBox Studio — objectif, état réel et plan d’exécution

## Objectif produit

Construire un hyperviseur/orchestrateur Windows natif, avec le strict minimum de dépendances côté hôte, capable de lancer des VM Linux et Windows et d’intégrer leur affichage et leurs entrées directement dans l’interface TUNBOX.

Le mot « natif » doit être précisé : TunBox peut appeler directement les API Windows nécessaires (`WinHvPlatform.dll`, Hyper-V, Win32/WebView2), mais il ne peut pas supprimer les composants de virtualisation fournis par Windows. QEMU est optionnel pour le moteur général, mais il n’est pas requis par le runtime Linux WHPX ciblé ici.

## État après cette itération

### Fonctionnel ou démontré

- Runtime Linux x86_64 personnalisé en Go appelant directement WHPX.
- Boot réel d’un kernel Alpine `bzImage` et de son initramfs.
- Une partition WHPX, un vCPU, RAM mappée et console COM1.
- PIT/PIC/RTC et fallback `clocksource=jiffies`.
- Découverte Linux explicite du périphérique VirtIO-MMIO à `0xD0000000`.
- Correction du décodage `WHV_MEMORY_ACCESS_CONTEXT`, qui bloquait les accès VirtIO avec de fausses adresses GPA.
- Disque VirtIO-Blk persistant côté hôte avec validation de descripteurs.
- Framebuffer linéaire 800×600×32 à `0xE0000000`.
- Flux MJPEG framebuffer vers l’interface TUNBOX.
- Activation automatique du flux au démarrage Linux.
- Entrées clavier PS/2 press/release et souris PS/2 via l’interface WebView2.
- API locale protégée par token/cookie et contrôles Origin.
- Tests Go, build Windows cross-target et `go vet` validés dans le sandbox.

### Ce qui reste à prouver sur Windows

- Le guest doit atteindre `/tunbox-init`, afficher le shell et exécuter le self-test.
- Linux doit enregistrer `virtio_blk` et exposer `/dev/vda`.
- Le guest doit écrire réellement dans le framebuffer pour que l’image affichée soit celle du guest, et non le banner initial.
- Les événements clavier/souris doivent être validés avec une commande interactive dans le guest.
- Le shutdown/reset propre doit être testé.

## Écart avec l’objectif hyperviseur complet

Le runtime actuel est un **micro-hyperviseur Linux spécialisé**, pas encore un hyperviseur général complet :

1. Il ne gère qu’un vCPU dans le chemin Linux natif.
2. Il ne fournit pas encore une plateforme complète (PCI/ACPI, réseau, stockage multi-queue, USB, GPU accéléré, snapshots, migration, isolation multi-VM).
3. L’émulation VirtIO actuelle est MMIO ciblée et doit être durcie par des tests guest read/write.
4. Le chemin Windows doit passer par Hyper-V/les API Windows avec un affichage intégré et un cycle d’installation/boot dédié ; le chemin Linux WHPX ne démarre pas directement un kernel Windows.
5. Le framebuffer est une sortie linéaire software ; ce n’est pas encore un GPU virtuel accéléré.

## Ordre d’exécution recommandé

### Phase A — validation guest complète (en cours)

Lancer `scripts/validate_windows.ps1 -DownloadAssets -BootSeconds 60` et exiger les marqueurs : shell, self-test, `virtio_blk`/`/dev/vda`, absence de fausse GPA MMIO, et arrêt propre.

### Phase B — Linux intégré utilisable

Ajouter une image guest Linux graphique minimale contrôlée par TunBox, valider le framebuffer guest réel, améliorer le mapping des dimensions, puis ajouter copier/coller, wheel, capture clavier et redimensionnement contrôlé.

### Phase C — plateforme VM Linux sérieuse

Ajouter plusieurs vCPU, horloge/APIC cohérente, VirtIO-Net, console virtio/serial, sauvegarde d’état, limites mémoire/CPU, logs structurés et tests de fuzzing des files VirtIO.

### Phase D — Windows guest intégré

Créer un chemin Hyper-V natif séparé : création/configuration de VM, VHDX, ISO d’installation, vTPM/UEFI selon les exigences de Windows, réseau, et affichage via une interface supportée (RDP/Enhanced Session ou protocole framebuffer adapté). Le runtime WHPX Linux ne doit pas être présenté comme capable de booter Windows.

### Phase E — qualité produit

Signer les binaires, produire des builds reproductibles, vérifier les dépendances et licences, ajouter CI Windows réelle, tests de démarrage sur plusieurs versions Windows, diagnostic exportable, rollback et politique de sécurité des images disque.

## Conclusion honnête

La base native WHPX et l’intégration écran/entrée sont désormais réelles et avancées. Le prochain jalon mesurable est la validation Windows du guest jusqu’à `/dev/vda` et au framebuffer écrit par Linux. Après ce jalon, TunBox aura un chemin Linux natif intégré ; il faudra encore construire séparément le chemin Windows Hyper-V et élargir l’émulation pour atteindre l’objectif d’hyperviseur général professionnel.
