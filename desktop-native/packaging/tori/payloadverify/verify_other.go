//go:build !linux

package payloadverify

import "errors"

// The current independently reviewed stage-v2 filesystem contract is
// Linux-only. Other hosts have no verified link/reparse/ownership adapter.
func Verify(Request) (Report, error) {
	return Report{}, errors.New("Tori private native payload verification currently requires Linux")
}
