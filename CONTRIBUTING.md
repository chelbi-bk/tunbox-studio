# Contribuer à TunBox Studio v4.0

**Mar7ba bik !** Les retours de bugs, idées d'évolution, tests matériels et Pull Requests de la communauté GitHub sont les bienvenus.

---

## 1. Comment participer

- **Signaler un bug / proposer une idée :** ouvre une *Issue* en précisant ta version de Windows (`10/11`, Home ou Pro), le moteur utilisé (Hyper-V, QEMU ou TunCore WHPX) et les étapes pour reproduire.
- **Améliorer le code ou la traduction (Derja / FR / EN) :**
  1. Fork le dépôt `chelbi-bk/tunbox-studio`.
  2. Crée une branche claire (`fix/mouse-hid`, `feat/network-vlan`, etc.).
  3. Teste la compilation sous Windows avec `scripts\build_windows.bat` (`CGO_ENABLED=0`).
  4. Ouvre une *Pull Request* vers `main`.

---

## 2. Accord de Contribution (Double Licence)

TunBox Studio est distribué sous **double licence** (gratuite pour usage non commercial selon [`LICENSE`](LICENSE), et commerciale selon [`COMMERCIAL_LICENSE.md`](COMMERCIAL_LICENSE.md)).

En soumettant une Pull Request ou tout correctif sur ce dépôt, vous confirmez :
1. Que vous êtes l'auteur original de votre contribution et disposez du droit légal de la soumettre.
2. Que vous accordez à l'auteur de TunBox Studio (**chelbi-bk**) une licence mondiale, perpétuelle, irrévocable et libre de redevances permettant de distribuer votre contribution sous les deux licences du projet (Non-Commerciale et Commerciale), tout en conservant votre crédit d'auteur dans l'historique Git.
