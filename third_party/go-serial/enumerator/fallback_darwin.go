//go:build !cgo

package enumerator

import "errors"

func nativeGetDetailedPortsList(_ func(vid, pid string) bool) ([]*PortDetails, error) {
	return nil, errors.New("USB enumeration requires cgo")
}
