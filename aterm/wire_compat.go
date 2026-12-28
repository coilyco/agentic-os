package main

import "encoding/json"

// The flag was kai_drafting before COI-4182. A daemon sends both names and a reader takes
// either, until no daemon or client older than the rename remains (hosts upgrade singly).
type (
	// These drop the methods so the codec below cannot recurse.
	sessionViewWire   sessionView
	sessionStatusWire sessionStatus
)

func (v sessionView) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		sessionViewWire
		Legacy bool `json:"kai_drafting"`
	}{sessionViewWire(v), v.Drafted})
}

func (v *sessionView) UnmarshalJSON(raw []byte) error {
	aux := struct {
		*sessionViewWire
		Legacy bool `json:"kai_drafting"`
	}{sessionViewWire: (*sessionViewWire)(v)}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	v.Drafted = v.Drafted || aux.Legacy
	return nil
}

func (s sessionStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		sessionStatusWire
		Legacy bool `json:"kai_drafting"`
	}{sessionStatusWire(s), s.Drafted})
}

func (s *sessionStatus) UnmarshalJSON(raw []byte) error {
	aux := struct {
		*sessionStatusWire
		Legacy bool `json:"kai_drafting"`
	}{sessionStatusWire: (*sessionStatusWire)(s)}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	s.Drafted = s.Drafted || aux.Legacy
	return nil
}
