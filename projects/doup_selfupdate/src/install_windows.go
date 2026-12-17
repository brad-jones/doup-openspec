//go:build windows

package src

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

const exeSuffix = ".exe"

// replace swaps newExe in for exe. A running executable can be renamed but not deleted or overwritten, so exe is first
// moved aside to a hidden `.doup-old-<random>.exe`, which CleanUp deletes later, & moved back if newExe can't take its
// place.
func replace(exe, newExe string) error {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return err
	}
	old := filepath.Join(filepath.Dir(exe), ".doup-old-"+hex.EncodeToString(random)+".exe")
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newExe, exe); err != nil {
		if restoreErr := os.Rename(old, exe); restoreErr != nil {
			return fmt.Errorf("%w (& failed to move the old executable back from %s: %v)", err, old, restoreErr)
		}
		return err
	}
	return nil
}

func isBusy(error) bool {
	return false
}
