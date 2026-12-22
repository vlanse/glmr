package settings_v1

import (
	"context"
	"errors"

	api "github.com/vlanse/glmr/internal/pb/settings/v1"
	"github.com/vlanse/glmr/internal/service/settings"
	"github.com/vlanse/glmr/internal/util/config"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) UpdateSettings(_ context.Context, req *api.Config) (*api.UpdateSettingsResponse, error) {
	err := s.settingsSvc.Update(configFromPb(req))
	if err != nil {
		if errors.Is(err, settings.ErrNotApplied) || errors.Is(err, config.ErrInvalidFile) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, err
	}

	return nil, nil
}
