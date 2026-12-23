package main

import (
	"context"
	"fmt"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	editorV1 "github.com/vlanse/glmr/internal/api/editor/v1"
	mrV1 "github.com/vlanse/glmr/internal/api/mr/v1"
	settingsV1 "github.com/vlanse/glmr/internal/api/settings/v1"
	versionV1 "github.com/vlanse/glmr/internal/api/version/v1"
	"github.com/vlanse/glmr/internal/service/editor"
	"github.com/vlanse/glmr/internal/service/gitlab"
	"github.com/vlanse/glmr/internal/service/linker"
	"github.com/vlanse/glmr/internal/service/mr"
	"github.com/vlanse/glmr/internal/service/settings"
	"github.com/vlanse/glmr/internal/util/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	configFilename = "glmr-config.yaml"
)

type App struct {
	grpcServer *grpc.Server
	mux        *runtime.ServeMux

	settingsSvc *settings.Service

	gitlabSvc *gitlab.Service
	mrSvc     *mr.Service
	editorSvc *editor.Service
	linkerSvc *linker.Service
}

func NewApp() *App {
	return &App{}
}

func (a *App) Run(ctx context.Context) error {
	initializers := []func(ctx context.Context) error{
		a.initServices,
		a.initAPI,
		a.startBackgroundWorkers,
	}

	for _, initializer := range initializers {
		if err := initializer(ctx); err != nil {
			return err
		}
	}

	return nil
}

func (a *App) initServices(_ context.Context) error {
	provider, err := config.MakeProvider[settings.Config](configFilename)
	if err != nil {
		return err
	}
	cfg := provider.GetConfig()

	a.gitlabSvc = gitlab.NewService(gitlab.Settings{
		BaseURL: cfg.Gitlab.URL,
		Token:   cfg.Gitlab.Token,
	})

	a.mrSvc = mr.NewService(a.gitlabSvc)

	a.editorSvc = editor.NewService(pluginRepositoryURL)

	a.linkerSvc = linker.NewService()

	a.settingsSvc = settings.New(provider, a.gitlabSvc, a.mrSvc, a.editorSvc, a.linkerSvc)

	return nil
}

func (a *App) initAPI(ctx context.Context) error {
	a.grpcServer = grpc.NewServer()
	a.mux = runtime.NewServeMux()

	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}

	if err := mrV1.New(a.mrSvc, a.editorSvc, a.linkerSvc).
		Register(ctx, a.grpcServer, a.mux, grpcServerEndpoint, opts); err != nil {
		return fmt.Errorf("init mr v1 API: %w", err)
	}

	if err := versionV1.New().Register(ctx, a.grpcServer, a.mux, grpcServerEndpoint, opts); err != nil {
		return fmt.Errorf("init version v1 API: %w", err)
	}

	if err := editorV1.New(a.editorSvc).Register(ctx, a.grpcServer, a.mux, grpcServerEndpoint, opts); err != nil {
		return fmt.Errorf("init editor v1 API: %w", err)
	}

	if err := settingsV1.New(a.settingsSvc).Register(ctx, a.grpcServer, a.mux, grpcServerEndpoint, opts); err != nil {
		return fmt.Errorf("init settings v1 API: %w", err)
	}

	return nil
}

func (a *App) startBackgroundWorkers(_ context.Context) error {
	fmt.Printf("Web interface available at http://%s\n", httpServerEndpoint)
	return runServer(a.grpcServer, a.mux)
}
