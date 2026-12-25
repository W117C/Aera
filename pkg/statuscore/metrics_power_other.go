//go:build !darwin || !arm64

package statuscore

func readSMCDesktopPower() float64 { return 0 }
