package editor

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/samber/lo"
)

var ErrUnknownKind = errors.New("unknown kind of editor integration")

type Service struct {
	mx       sync.RWMutex
	settings Settings

	integrations map[string]func(Integration) integration
}

func NewService(pluginRepositoryURL string) *Service {
	return &Service{integrations: newIntegrations(pluginRepositoryURL, lo.RangeFrom(ideFirstPort, idePortCount))}
}

func newIntegrations(pluginRepositoryURL string, ports []int) map[string]func(Integration) integration {
	return map[string]func(Integration) integration{
		KindBasic: newBasic,
		KindJetBrainsBridge: func(settings Integration) integration {
			return newJetbrains(settings, pluginRepositoryURL, ports)
		},
	}
}

func (s *Service) UpdateSettings(settings Settings) {
	s.mx.Lock()
	defer s.mx.Unlock()

	s.settings = settings
}

func (s *Service) getSettings() Settings {
	s.mx.RLock()
	defer s.mx.RUnlock()

	return s.settings
}

func (s *Service) OpenProject(ctx context.Context, id, iid int64) error {
	settings := s.getSettings()

	active, ok := activeIntegration(settings)
	if !ok {
		return errors.New("no editor integration is enabled")
	}

	project, ok := findProject(settings, id)
	if !ok {
		return fmt.Errorf("path to project with ID %d not specified", id)
	}

	editorIntegration, err := s.integration(active)
	if err != nil {
		return err
	}
	return editorIntegration.openMR(ctx, project, iid)
}

func (s *Service) GetStatus(ctx context.Context, kind string) error {
	editorIntegration, err := s.integration(Integration{Kind: kind})
	if err != nil {
		return err
	}
	return editorIntegration.status(ctx)
}

func (s *Service) IsProjectConfigured(id int64) bool {
	settings := s.getSettings()

	if _, ok := activeIntegration(settings); !ok {
		return false
	}
	_, ok := findProject(settings, id)
	return ok
}

func (s *Service) integration(settings Integration) (integration, error) {
	newIntegration, ok := s.integrations[settings.Kind]
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrUnknownKind, settings.Kind)
	}
	return newIntegration(settings), nil
}

func activeIntegration(settings Settings) (Integration, bool) {
	return lo.Find(settings.Integrations, func(item Integration) bool {
		return item.Enabled
	})
}

func findProject(settings Settings, id int64) (Project, bool) {
	return lo.Find(settings.Projects, func(item Project) bool {
		return item.ID == id
	})
}
