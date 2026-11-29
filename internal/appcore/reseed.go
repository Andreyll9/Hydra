package appcore

import "fmt"

// ExportReseed отключён (Hydra работает напрямую через VPS E2EE Relay без I2P).
func (a *AppCore) ExportReseed() (string, error) {
	return "", fmt.Errorf("I2P отключён в Hydra")
}

// ImportReseed отключён (Hydra работает напрямую через VPS E2EE Relay без I2P).
func (a *AppCore) ImportReseed(zipPath string) error {
	return fmt.Errorf("I2P отключён в Hydra")
}
