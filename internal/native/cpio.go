// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"bytes"
	"fmt"
)

func appendCPIOEntry(buf *bytes.Buffer, name string, data []byte, mode uint32) {
	nameBytes := append([]byte(name), 0)
	hdr := fmt.Sprintf(
		"070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
		1, mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(nameBytes), 0,
	)
	buf.WriteString(hdr)
	buf.Write(nameBytes)
	for buf.Len()%4 != 0 {
		buf.WriteByte(0)
	}
	buf.Write(data)
	for buf.Len()%4 != 0 {
		buf.WriteByte(0)
	}
}

// BuildTunBoxInitOverlay génère une petite archive CPIO newc contenant /tunbox-init.
// Linux supporte nativement la concaténation de plusieurs archives initramfs alignées sur 4 octets.
func BuildTunBoxInitOverlay() []byte {
	script := `#!/bin/sh
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export TERM=xterm
if [ -x /bin/busybox ]; then
  /bin/busybox --install -s /bin 2>/dev/null
fi
mkdir -p /proc /sys /dev /tmp /etc /root
mount -t proc proc /proc 2>/dev/null
mount -t sysfs sysfs /sys 2>/dev/null
mount -t devtmpfs devtmpfs /dev 2>/dev/null
hostname tunbox-native 2>/dev/null
echo ""
echo "=============================================================="
echo "   TunBox Linux v2.1 — 100% Natif WHPX (0% QEMU !)"
echo "   Mar7ba bik west noyau Linux reel 3al moteur TunCore"
echo "=============================================================="
uname -a
echo ""
echo "Commandes utiles : cat /proc/cpuinfo | free -m | ls / | poweroff -f"
echo ""
while true; do
  /bin/sh
  echo "[TunCore] Shell ferme (tapez 'poweroff -f' ou cliquez Wa99ef pour arreter)."
  sleep 1
done
`
	var buf bytes.Buffer
	appendCPIOEntry(&buf, "tunbox-init", []byte(script), 0o100755)
	appendCPIOEntry(&buf, "TRAILER!!!", nil, 0)
	return buf.Bytes()
}

// CombineInitramfs concatène un initramfs existant avec l'overlay /tunbox-init.
func CombineInitramfs(base []byte, injectShell bool) []byte {
	if !injectShell {
		return base
	}
	overlay := BuildTunBoxInitOverlay()
	pad := (4 - (len(base) % 4)) % 4
	out := make([]byte, 0, len(base)+pad+len(overlay))
	out = append(out, base...)
	for i := 0; i < pad; i++ {
		out = append(out, 0)
	}
	out = append(out, overlay...)
	return out
}
