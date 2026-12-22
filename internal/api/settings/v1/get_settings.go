package settings_v1

import (
	"context"

	api "github.com/vlanse/glmr/internal/pb/settings/v1"
)

func (s *Service) GetSettings(_ context.Context, _ *api.GetSettingsRequest) (*api.Config, error) {
	return configToPb(s.settingsSvc.GetWithSecretsMasked(), s.settingsSvc.ConfigFilePath()), nil
}
