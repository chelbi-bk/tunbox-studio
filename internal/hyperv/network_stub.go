//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

type SwitchInfo struct {
	Name       string `json:"name"`
	SwitchType string `json:"switch_type"`
	Adapter    string `json:"adapter"`
}

type HostAdapterInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type NetworkInfo struct {
	Switches []SwitchInfo      `json:"switches"`
	Adapters []HostAdapterInfo `json:"adapters"`
}

func ListNetworkInfo() NetworkInfo {
	return NetworkInfo{Switches: []SwitchInfo{}, Adapters: []HostAdapterInfo{}}
}
