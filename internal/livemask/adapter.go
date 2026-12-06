package livemask

import "errors"

// Adapter supplies immediate diagnostic masking to the relay client.
// Recording fields are collected directly by livecapture.
type Adapter struct{ Masker *Masker }

func (a *Adapter) Text(p []byte) []byte { return []byte(a.Masker.Live(string(p))) }
func (a *Adapter) Err() error {
	if a.Masker == nil {
		return errors.New("nil live masker")
	}
	return nil
}
