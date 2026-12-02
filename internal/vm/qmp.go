// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package vm

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

type qmpResponse struct {
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Class string `json:"class"`
		Desc  string `json:"desc"`
	} `json:"error"`
}

func QMPExecute(port int, command string) (json.RawMessage, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 600*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("el VM we9fa walla QMP ma yjawebch")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	reader := bufio.NewReader(conn)
	if _, err := reader.ReadString('\n'); err != nil {
		return nil, fmt.Errorf("ghalta fi QMP greeting: %w", err)
	}
	if _, err := conn.Write([]byte("{\"execute\":\"qmp_capabilities\"}\n")); err != nil {
		return nil, err
	}
	if _, err := readQMPResult(reader); err != nil {
		return nil, err
	}
	payload := fmt.Sprintf("{\"execute\":%q}\n", command)
	if _, err := conn.Write([]byte(payload)); err != nil {
		return nil, err
	}
	return readQMPResult(reader)
}

func readQMPResult(reader *bufio.Reader) (json.RawMessage, error) {
	for i := 0; i < 12; i++ {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(line, &probe); err != nil {
			continue
		}
		if _, isEvent := probe["event"]; isEvent {
			continue
		}
		var resp qmpResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			return nil, err
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("QMP %s: %s", resp.Error.Class, resp.Error.Desc)
		}
		return resp.Return, nil
	}
	return nil, fmt.Errorf("QMP ma rajja3ch natija")
}

func QueryVMState(port int) (label string, code string) {
	raw, err := QMPExecute(port, "query-status")
	if err != nil {
		return "We9fa", "stopped"
	}
	var st struct {
		Running bool   `json:"running"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return "Te5dem", "running"
	}
	if st.Running {
		return "Te5dem", "running"
	}
	if st.Status == "paused" || st.Status == "suspended" {
		return "M3all9a", "paused"
	}
	return "We9fa", "stopped"
}
