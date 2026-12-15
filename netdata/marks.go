package netdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
)

// mark is what people decided about one alert. The state file is
// {"alerts": {"<alert name>.<chart>": {"acked": true, "untilTs": <unix ms>}}, ...}; other keys are kept.
type mark struct {
	Acked   bool  `json:"acked,omitempty"`
	UntilTs int64 `json:"untilTs,omitempty"`
}

func markKey(a contract.Alert) string { return a.Name + "." + a.Subject }

// readMarks loads the alert marks; no state file means none.
func (n *Netdata) readMarks() (map[string]json.RawMessage, map[string]mark, error) {
	whole := map[string]json.RawMessage{}
	marks := map[string]mark{}
	if n.cfg.State == "" {
		return whole, marks, nil
	}
	b, err := os.ReadFile(n.cfg.State)
	if errors.Is(err, fs.ErrNotExist) {
		return whole, marks, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &whole)
	}
	if err == nil && whole["alerts"] != nil {
		err = json.Unmarshal(whole["alerts"], &marks)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("netdata: alert state: %w", err)
	}
	return whole, marks, nil
}

// applyMarks sets each alert's ack and silence from the state file.
func (n *Netdata) applyMarks(alerts []contract.Alert) {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, marks, err := n.readMarks()
	if err != nil {
		return
	}
	now := time.Now()
	for i := range alerts {
		m := marks[markKey(alerts[i])]
		alerts[i].Acked = m.Acked
		if until := time.UnixMilli(m.UntilTs); m.UntilTs > 0 && until.After(now) {
			u := until.UTC()
			alerts[i].SilencedUntil = &u
		}
	}
}

// update acks or silences a raised alert and saves the state file.
func (n *Netdata) update(alerts []contract.Alert, p contract.AlertUpdateParams) error {
	if n.cfg.State == "" {
		return errors.New("netdata: set netdata.state to keep acks and silences")
	}
	var a *contract.Alert
	for i := range alerts {
		if alerts[i].ID == p.ID {
			a = &alerts[i]
		}
	}
	if a == nil {
		return fmt.Errorf("netdata: no raised alert %q", p.ID)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	whole, marks, err := n.readMarks()
	if err != nil {
		return err
	}
	m := marks[markKey(*a)]
	if p.Ack != nil {
		m.Acked = *p.Ack
	}
	if p.SilenceHours != nil {
		h := min(max(*p.SilenceHours, 0), 7*24)
		m.UntilTs = 0
		if h > 0 {
			m.UntilTs = time.Now().Add(time.Duration(h) * time.Hour).UnixMilli()
		}
	}
	marks[markKey(*a)] = m
	return n.saveMarks(whole, marks)
}

// clear forgets every ack and silence, keeping the rest of the state file.
func (n *Netdata) clear() error {
	if n.cfg.State == "" {
		return errors.New("netdata: set netdata.state to keep acks and silences")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	whole, _, err := n.readMarks()
	if err != nil {
		return err
	}
	return n.saveMarks(whole, map[string]mark{})
}

// saveMarks writes marks into the state file, whole, by renaming a new one over it.
func (n *Netdata) saveMarks(whole map[string]json.RawMessage, marks map[string]mark) error {
	var err error
	if whole["alerts"], err = json.Marshal(marks); err != nil {
		return err
	}
	b, err := json.MarshalIndent(whole, "", " ")
	if err != nil {
		return err
	}
	tmp := n.cfg.State + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, n.cfg.State)
}
