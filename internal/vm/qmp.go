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

// QMPExecute exécute une commande JSON sur le socket QMP de la VM.
func QMPExecute(port int, command string) (json.RawMessage, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 600*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("el VM we9fa walla QMP ma yjawebch")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	reader := bufio.NewReader(conn)

	// 1. Lire la bannière QMP
	if _, err := reader.ReadString('\n'); err != nil {
		return nil, fmt.Errorf("ghalta fi QMP greeting: %w", err)
	}

	// 2. Activer les capacités QMP
	if _, err := conn.Write([]byte("{\"execute\":\"qmp_capabilities\"}\n")); err != nil {
		return nil, err
	}
	if _, err := readQMPResult(reader); err != nil {
		return nil, err
	}

	// 3. Exécuter la commande demandée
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

// QueryVMState interroge QMP pour obtenir l'état réel de la VM.
func QueryVMState(port int) (label string, code string) {
	raw, err := QMPExecute(port, "query-status")
	if err != nil {
		return "We9ef", "stopped"
	}
	var st struct {
		Running bool   `json:"running"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return "Ye5dem", "running"
	}
	if st.Running {
		return "Ye5dem", "running"
	}
	if st.Status == "paused" || st.Status == "suspended" {
		return "M3alla9", "paused"
	}
	return "We9ef", "stopped"
}
