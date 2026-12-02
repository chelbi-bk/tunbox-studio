//go:build windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// SwitchInfo décrit un Virtual Switch Hyper-V existant.
type SwitchInfo struct {
	Name       string `json:"name"`
	SwitchType string `json:"switch_type"` // "External", "Internal", "Private"
	Adapter    string `json:"adapter"`
}

// HostAdapterInfo décrit une carte réseau physique Windows (Wi-Fi / Ethernet).
type HostAdapterInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// NetworkInfo regroupe les switches Hyper-V et les cartes réseau physiques de l'hôte.
type NetworkInfo struct {
	Switches []SwitchInfo      `json:"switches"`
	Adapters []HostAdapterInfo `json:"adapters"`
}

var (
	netCacheMu  sync.Mutex
	netCacheVal NetworkInfo
	netCacheAt  time.Time
)

func invalidateNetCache() {
	netCacheMu.Lock()
	netCacheAt = time.Time{}
	netCacheMu.Unlock()
}

// ListNetworkInfo liste tous les Virtual Switches Hyper-V et les cartes Wi-Fi/Ethernet physiques.
func ListNetworkInfo() NetworkInfo {
	netCacheMu.Lock()
	if !netCacheAt.IsZero() && time.Since(netCacheAt) < 12*time.Second {
		v := netCacheVal
		netCacheMu.Unlock()
		return v
	}
	netCacheMu.Unlock()

	script := `
$sw = @(Get-VMSwitch -ErrorAction SilentlyContinue | ForEach-Object {
  [PSCustomObject]@{
    name        = [string]$_.Name
    switch_type = [string]$_.SwitchType
    adapter     = [string]$_.NetAdapterInterfaceDescription
  }
})
$ad = @(Get-NetAdapter -Physical -ErrorAction SilentlyContinue | Where-Object { $_.Status -ne 'Not Present' } | ForEach-Object {
  [PSCustomObject]@{
    name        = [string]$_.Name
    description = [string]$_.InterfaceDescription
    status      = [string]$_.Status
  }
})
[PSCustomObject]@{ switches = $sw; adapters = $ad } | ConvertTo-Json -Depth 4 -Compress
`
	out, err := runPS(script)
	res := NetworkInfo{Switches: []SwitchInfo{}, Adapters: []HostAdapterInfo{}}
	if err == nil && strings.TrimSpace(out) != "" {
		_ = json.Unmarshal([]byte(out), &res)
	}
	if res.Switches == nil {
		res.Switches = []SwitchInfo{}
	}
	if res.Adapters == nil {
		res.Adapters = []HostAdapterInfo{}
	}
	netCacheMu.Lock()
	netCacheVal = res
	netCacheAt = time.Now()
	netCacheMu.Unlock()
	return res
}

func cleanMAC(mac string) string {
	mac = strings.ToUpper(strings.TrimSpace(mac))
	mac = strings.ReplaceAll(mac, ":", "")
	mac = strings.ReplaceAll(mac, "-", "")
	mac = strings.ReplaceAll(mac, " ", "")
	if len(mac) != 12 {
		return ""
	}
	for _, r := range mac {
		if !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'F')) {
			return ""
		}
	}
	return mac
}

func resolveOrCreateSwitch(mode, requestedSwitch, physAdapter string) (string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "nat"
	}
	if mode == "aucun" || mode == "none" || mode == "blech" {
		return "", nil
	}

	info := ListNetworkInfo()
	switch mode {
	case "nat":
		if requestedSwitch != "" {
			return requestedSwitch, nil
		}
		for _, sw := range info.Switches {
			if strings.EqualFold(sw.Name, "Default Switch") {
				return sw.Name, nil
			}
		}
		if capSw := CheckCapability().DefaultSwitch; capSw != "" {
			return capSw, nil
		}
		if len(info.Switches) > 0 {
			return info.Switches[0].Name, nil
		}
		return "Default Switch", nil

	case "bridged":
		if requestedSwitch != "" {
			for _, sw := range info.Switches {
				if strings.EqualFold(sw.Name, requestedSwitch) && strings.EqualFold(sw.SwitchType, "External") {
					return sw.Name, nil
				}
			}
		}
		targetAdapter := strings.TrimSpace(physAdapter)
		if targetAdapter == "" {
			for _, sw := range info.Switches {
				if strings.EqualFold(sw.SwitchType, "External") {
					return sw.Name, nil
				}
			}
			for _, ad := range info.Adapters {
				if strings.EqualFold(ad.Status, "Up") {
					targetAdapter = ad.Name
					break
				}
			}
			if targetAdapter == "" && len(info.Adapters) > 0 {
				targetAdapter = info.Adapters[0].Name
			}
		}
		if targetAdapter == "" {
			return "", fmt.Errorf("ma l9itech carte réseau physique (Wi-Fi / Ethernet) lel mode Pont (Bridged)")
		}
		swName := "TunBox-Bridged-" + targetAdapter
		script := fmt.Sprintf(`
$ad = Get-NetAdapter -Name %s -ErrorAction Stop
$existing = Get-VMSwitch -SwitchType External -ErrorAction SilentlyContinue | Where-Object { $_.NetAdapterInterfaceDescription -eq $ad.InterfaceDescription } | Select-Object -First 1
if ($null -ne $existing) {
  Write-Output $existing.Name
} else {
  $created = New-VMSwitch -Name %s -NetAdapterName $ad.Name -AllowManagementOS $true -ErrorAction Stop
  Write-Output $created.Name
}
`, psQuote(targetAdapter), psQuote(swName))
		out, err := runPS(script)
		if err != nil {
			return "", fmt.Errorf("création switch Pont (Bridged) 3la '%s' échouée: %w", targetAdapter, err)
		}
		invalidateNetCache()
		return strings.TrimSpace(out), nil

	case "hostonly":
		swName := requestedSwitch
		if swName == "" {
			swName = "TunBox-HostOnly"
		}
		script := fmt.Sprintf(`
$sw = Get-VMSwitch -Name %s -ErrorAction SilentlyContinue
if ($null -eq $sw) {
  New-VMSwitch -Name %s -SwitchType Internal -ErrorAction Stop | Out-Null
}
`, psQuote(swName), psQuote(swName))
		if _, err := runPS(script); err != nil {
			return "", fmt.Errorf("création switch Host-Only '%s' échouée: %w", swName, err)
		}
		invalidateNetCache()
		return swName, nil

	case "internal":
		swName := requestedSwitch
		if swName == "" {
			swName = "TunBox-Private"
		}
		script := fmt.Sprintf(`
$sw = Get-VMSwitch -Name %s -ErrorAction SilentlyContinue
if ($null -eq $sw) {
  New-VMSwitch -Name %s -SwitchType Private -ErrorAction Stop | Out-Null
}
`, psQuote(swName), psQuote(swName))
		if _, err := runPS(script); err != nil {
			return "", fmt.Errorf("création switch Interne '%s' échouée: %w", swName, err)
		}
		invalidateNetCache()
		return swName, nil

	default:
		if requestedSwitch != "" {
			return requestedSwitch, nil
		}
		return CheckCapability().DefaultSwitch, nil
	}
}

func writeNetworkPS(sb *strings.Builder, swName string, vlanID int, macAddr string, macSpoofing bool) {
	if swName == "" {
		sb.WriteString("Get-VMNetworkAdapter -VMName $name -ErrorAction SilentlyContinue | Disconnect-VMNetworkAdapter -ErrorAction SilentlyContinue\n")
		return
	}
	sb.WriteString("$nic = Get-VMNetworkAdapter -VMName $name -ErrorAction SilentlyContinue | Select-Object -First 1\n")
	sb.WriteString("if ($null -eq $nic) { $nic = Add-VMNetworkAdapter -VMName $name -Passthru }\n")
	fmt.Fprintf(sb, "Connect-VMNetworkAdapter -VMNetworkAdapter $nic -SwitchName %s -ErrorAction Stop\n", psQuote(swName))

	if vlanID > 0 && vlanID <= 4094 {
		fmt.Fprintf(sb, "Set-VMNetworkAdapterVlan -VMNetworkAdapter $nic -Access -VlanId %d -ErrorAction SilentlyContinue\n", vlanID)
	} else {
		sb.WriteString("Set-VMNetworkAdapterVlan -VMNetworkAdapter $nic -Untagged -ErrorAction SilentlyContinue\n")
	}

	if cleaned := cleanMAC(macAddr); cleaned != "" {
		fmt.Fprintf(sb, "Set-VMNetworkAdapter -VMNetworkAdapter $nic -StaticMacAddress %s -ErrorAction SilentlyContinue\n", psQuote(cleaned))
	} else {
		sb.WriteString("Set-VMNetworkAdapter -VMNetworkAdapter $nic -DynamicMacAddress -ErrorAction SilentlyContinue\n")
	}

	if macSpoofing {
		sb.WriteString("Set-VMNetworkAdapter -VMNetworkAdapter $nic -MacAddressSpoofing On -ErrorAction SilentlyContinue\n")
	} else {
		sb.WriteString("Set-VMNetworkAdapter -VMNetworkAdapter $nic -MacAddressSpoofing Off -ErrorAction SilentlyContinue\n")
	}
}

func parseResolution(res string) (int, int) {
	switch strings.ToLower(strings.TrimSpace(res)) {
	case "1024x768":
		return 1024, 768
	case "1366x768":
		return 1366, 768
	case "1600x900":
		return 1600, 900
	case "1920x1080":
		return 1920, 1080
	default:
		return 1280, 720
	}
}
