package settings

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/vlanse/glmr/internal/service/editor"
	"github.com/vlanse/glmr/internal/service/gitlab"
	"github.com/vlanse/glmr/internal/service/linker"
	"github.com/vlanse/glmr/internal/service/mr"
	"github.com/vlanse/glmr/internal/util/config"
	"github.com/vlanse/glmr/internal/util/yamlpatch"
	"go.yaml.in/yaml/v4"
)

var ErrNotApplied = errors.New("settings could not be applied to the config file")

type Service struct {
	cfgProvider *config.Provider[Config]

	gitlabSvc *gitlab.Service
	mrSvc     *mr.Service
	editorSvc *editor.Service
	linkerSvc *linker.Service

	mx                 sync.Mutex
	lastGitlabSettings gitlab.Settings
}

func New(
	provider *config.Provider[Config],
	gitlabSvc *gitlab.Service,
	mrSvc *mr.Service,
	editorSvc *editor.Service,
	linkerSvc *linker.Service,
) *Service {
	s := &Service{
		cfgProvider: provider,
		gitlabSvc:   gitlabSvc,
		mrSvc:       mrSvc,
		editorSvc:   editorSvc,
		linkerSvc:   linkerSvc,
	}
	s.cfgProvider.SetChangeCallback(s.propagateConfigurationUpdates)
	s.propagateConfigurationUpdates(s.cfgProvider.GetConfig())

	return s
}

func (s *Service) GetWithSecretsMasked() Config {
	cfg := masked(s.cfgProvider.GetConfig())
	cfg.Editors = cfg.editors()
	return cfg
}

func (s *Service) Update(cfg Config) error {
	_, err := s.cfgProvider.ApplyChanges(func(current *yaml.Node) error {
		return applyConfig(current, cfg)
	})
	return err
}

func (s *Service) ConfigFilePath() string {
	return s.cfgProvider.EffectivePath()
}

func (s *Service) propagateConfigurationUpdates(cfg Config) {
	s.mx.Lock()
	defer s.mx.Unlock()

	gitlabSettings := cfg.gitlabSettings()
	if gitlabSettings != s.lastGitlabSettings {
		s.mrSvc.ResetCache()
	}
	s.lastGitlabSettings = gitlabSettings

	s.mrSvc.UpdateSettings(cfg.mrSettings())
	s.editorSvc.UpdateSettings(cfg.editorSettings())
	s.gitlabSvc.UpdateSettings(gitlabSettings)
	s.linkerSvc.UpdateSettings(cfg.linkerSettings())
}

func masked(cfg Config) Config {
	if cfg.Gitlab.Token != "" {
		cfg.Gitlab.Token = secretMask(cfg.Gitlab.Token)
	}
	return cfg
}

func secretMask(token string) string {
	return strings.Map(func(rune) rune { return '*' }, token)
}

func applyConfig(currentDoc *yaml.Node, cfg Config) error {
	var current Config
	if err := currentDoc.Decode(&current); err != nil {
		return fmt.Errorf("%w: the config file can't be decoded: %v", ErrNotApplied, err)
	}

	if !isTokenSet(cfg.Gitlab.Token) {
		cfg.Gitlab.Token = current.Gitlab.Token
	}

	if len(cfg.Editors) == 0 {
		cfg.Editors = current.Editors
		cfg.LegacyEditor = current.LegacyEditor
	}

	for g := range cfg.Groups {
		for p := range cfg.Groups[g].Projects {
			cfg.Groups[g].Projects[p].Attrs = cfg.Groups[g].Projects[p].customAttrs()
		}
	}

	if err := yamlpatch.Patch(currentDoc, cfg); err != nil {
		return fmt.Errorf("%w: %w", ErrNotApplied, err)
	}

	return nil
}

func isTokenSet(token string) bool {
	return strings.Trim(token, "*") != ""
}
