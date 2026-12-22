package settings_v1

import (
	"context"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	api "github.com/vlanse/glmr/internal/pb/settings/v1"
	"github.com/vlanse/glmr/internal/service/settings"
	"google.golang.org/grpc"
)

type Service struct {
	api.UnsafeSettingsServer

	settingsSvc *settings.Service
}

func New(settingsSvc *settings.Service) *Service {
	return &Service{
		settingsSvc: settingsSvc,
	}
}

func (s *Service) Register(
	ctx context.Context,
	srv *grpc.Server,
	mux *runtime.ServeMux,
	endpoint string,
	opts []grpc.DialOption,
) error {
	api.RegisterSettingsServer(srv, s)
	return api.RegisterSettingsHandlerFromEndpoint(ctx, mux, endpoint, opts)
}
