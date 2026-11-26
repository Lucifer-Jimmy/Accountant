package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"accountant/internal/store/sqlcdb"
)

// Settings keys. Keys are snake_case; the frontend never sees them.
const (
	SettingTheme = "theme"
	// SettingOverviewExcludeFixedAssets is the overview's "exclude fixed
	// assets" switch: a view setting, not a change to any figure.
	SettingOverviewExcludeFixedAssets = "overview_exclude_fixed_assets"
)

// Theme is the colour scheme the user picked.
type Theme string

// The three theme choices.
const (
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
	ThemeSystem Theme = "system"
)

// Settings is what the settings page shows. Defaults apply while a key is
// missing, so an untouched database still behaves.
type Settings struct {
	AutoBackupKeep     int64  `json:"autoBackupKeep"`
	Theme              string `json:"theme"`
	ExcludeFixedAssets bool   `json:"excludeFixedAssets"`
}

// SettingsService is the frontend's entry point for the settings page.
type SettingsService struct {
	st *Store
}

// NewSettingsService wires the service to the store.
func NewSettingsService(st *Store) *SettingsService { return &SettingsService{st: st} }

// Get returns the settings with the defaults filled in.
func (s *SettingsService) Get(ctx context.Context) (Settings, error) {
	settings := Settings{
		AutoBackupKeep:     DefaultAutoBackupKeep,
		Theme:              string(ThemeSystem),
		ExcludeFixedAssets: false,
	}
	rows, err := s.st.Queries().ListSettings(ctx)
	if err != nil {
		return settings, fmt.Errorf("无法读取设置：%w", err)
	}
	for _, row := range rows {
		switch row.Key {
		case SettingAutoBackupKeep:
			if value, err := strconv.ParseInt(strings.TrimSpace(row.Value), 10, 64); err == nil && value >= 0 {
				settings.AutoBackupKeep = value
			}
		case SettingTheme:
			if Theme(row.Value).valid() {
				settings.Theme = row.Value
			}
		case SettingOverviewExcludeFixedAssets:
			settings.ExcludeFixedAssets = strings.TrimSpace(row.Value) == "1"
		}
	}
	return settings, nil
}

// Set validates and saves the settings.
func (s *SettingsService) Set(ctx context.Context, settings Settings) (Settings, error) {
	if settings.AutoBackupKeep < 1 || settings.AutoBackupKeep > 999 {
		return Settings{}, errors.New("自动备份保留数量应在 1–999 份之间")
	}
	if !Theme(settings.Theme).valid() {
		return Settings{}, errors.New("请选择外观：浅色、深色或跟随系统")
	}
	exclude := "0"
	if settings.ExcludeFixedAssets {
		exclude = "1"
	}
	values := map[string]string{
		SettingAutoBackupKeep:             strconv.FormatInt(settings.AutoBackupKeep, 10),
		SettingTheme:                      settings.Theme,
		SettingOverviewExcludeFixedAssets: exclude,
	}
	err := s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		for key, value := range values {
			if err := q.UpsertSetting(ctx, sqlcdb.UpsertSettingParams{Key: key, Value: value}); err != nil {
				return fmt.Errorf("无法保存设置：%w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Get(ctx)
}

func (t Theme) valid() bool {
	return t == ThemeLight || t == ThemeDark || t == ThemeSystem
}
