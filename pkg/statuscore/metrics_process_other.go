//go:build !darwin

package statuscore

import "errors"

func collectNativeProcesses(processNameNeeds) (processSample, error) {
	return processSample{}, errors.New("native process reader is darwin-only")
}
