//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

import (
	"context"
	"fmt"
	"net/http"
)

type InputEvent struct {
	Type      string  `json:"type"`
	NX        float64 `json:"nx"`
	NY        float64 `json:"ny"`
	DX        int     `json:"dx"`
	DY        int     `json:"dy"`
	Button    int     `json:"button"`
	DeltaY    int     `json:"delta_y"`
	VK        int     `json:"vk"`
	Key       string  `json:"key"`
	Code      string  `json:"code"`
	Scancodes []int   `json:"scancodes"`
	Text      string  `json:"text"`
}

type InputStatus struct {
	Ready         bool   `json:"ready"`
	KeyboardOK    bool   `json:"keyboard_ok"`
	MouseOK       bool   `json:"mouse_ok"`
	AbsoluteMouse bool   `json:"absolute_mouse"`
	LastError     string `json:"last_error"`
}

func StreamMJPEG(ctx context.Context, w http.ResponseWriter, ism string, maxWidth int, targetFPS int) error {
	return fmt.Errorf("Hyper-V display streaming is Windows-only")
}
func GetInputStatus(ism string) InputStatus { return InputStatus{} }
func CloseInputWorker(ism string)           {}
func SendInput(ism string, ev InputEvent) error {
	return fmt.Errorf("Hyper-V input is Windows-only")
}

func StopAllWorkers() {}
