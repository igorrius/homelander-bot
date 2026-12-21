package httpapi

import "time"

// SetExtPing sets how often event streams are pinged (and their token checked again) and returns the undo.
func SetExtPing(d time.Duration) func() {
	was := extPing
	extPing = d
	return func() { extPing = was }
}
