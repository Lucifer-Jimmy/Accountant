package store

import (
	"context"
	"testing"
)

// Keeping no automatic backups is not an option: the setting used to accept 0,
// which the settings page showed as "keep 0" while it meant "keep them all".
func TestSettingsKeepAtLeastOneAutomaticBackup(t *testing.T) {
	st, _ := openTemp(t)
	service := NewSettingsService(st)
	ctx := context.Background()
	settings := Settings{Theme: string(ThemeSystem)}

	settings.AutoBackupKeep = 0
	if _, err := service.Set(ctx, settings); err == nil {
		t.Error("Set accepted keeping 0 automatic backups")
	}
	settings.AutoBackupKeep = 1
	got, err := service.Set(ctx, settings)
	if err != nil || got.AutoBackupKeep != 1 {
		t.Errorf("Set(keep 1) = %+v, %v; want it saved", got, err)
	}
}
