package settings

import (
	"slices"

	"github.com/samber/lo"
	"github.com/spf13/cast"
	"github.com/vlanse/glmr/internal/service/editor"
	"github.com/vlanse/glmr/internal/service/gitlab"
	"github.com/vlanse/glmr/internal/service/linker"
	"github.com/vlanse/glmr/internal/service/mr"
)

var reservedProjectAttrs = []string{"id", "name", "path"}

type Attrs map[string]any

type Project struct {
	Attrs Attrs  `yaml:",inline"`
	ID    int64  `yaml:"id"`
	Name  string `yaml:"name"`
	Path  string `yaml:"path"`
}

func (p Project) customAttrs() Attrs {
	res := make(Attrs, len(p.Attrs))
	for k, v := range p.Attrs {
		if k == "" || slices.Contains(reservedProjectAttrs, k) {
			continue
		}
		res[k] = v
	}
	return res
}

func (p Project) LinkAttrs() map[string]string {
	custom := p.customAttrs()

	res := make(map[string]string, len(custom))
	for k, v := range custom {
		res[k] = cast.ToString(v)
	}
	return res
}

type Group struct {
	Name     string    `yaml:"name"`
	Projects []Project `yaml:"projects"`
}

type ProjectLink struct {
	DisplayName string `yaml:"display_name"`
	Template    string `yaml:"template"`
}

type Config struct {
	Gitlab struct {
		URL   string   `yaml:"url"`
		Token string   `yaml:"token"`
		Bots  []string `yaml:"bots"`
	} `yaml:"gitlab"`

	JIRA struct {
		URL string `yaml:"url"`
	} `yaml:"jira"`

	Editor struct {
		Cmd string `yaml:"cmd"`
	}

	ShowStarred bool `yaml:"show_starred"`

	Groups []Group `yaml:"groups"`

	ProjectLinks []ProjectLink `yaml:"project_links"`
}

func (c Config) gitlabSettings() gitlab.Settings {
	return gitlab.Settings{
		BaseURL: c.Gitlab.URL,
		Token:   c.Gitlab.Token,
	}
}

func (c Config) mrSettings() mr.Settings {
	return mr.Settings{
		JIRA: mr.JIRA{
			URL: c.JIRA.URL,
		},
		Groups: lo.Map(c.Groups, func(item Group, _ int) mr.ProjectGroupSettings {
			return mr.ProjectGroupSettings{
				Name: item.Name,
				Projects: lo.Map(item.Projects, func(item Project, _ int) mr.ProjectSettings {
					return mr.ProjectSettings{
						Name: item.Name,
						ID:   item.ID,
					}
				}),
			}
		}),
		ShowStarred: c.ShowStarred,
		Bots:        c.Gitlab.Bots,
	}
}

func (c Config) editorSettings() editor.Settings {
	settings := editor.Settings{
		Cmd: c.Editor.Cmd,
	}
	for _, p := range c.allProjects() {
		if len(p.Path) > 0 {
			settings.Projects = append(settings.Projects, editor.Project{
				ID:   p.ID,
				Path: p.Path,
			})
		}
	}
	return settings
}

func (c Config) linkerSettings() linker.Settings {
	settings := linker.Settings{
		Templates: lo.Map(c.ProjectLinks, func(item ProjectLink, _ int) linker.Link {
			return linker.Link{
				DisplayName: item.DisplayName,
				Link:        item.Template,
			}
		}),
	}
	for _, p := range c.allProjects() {
		settings.Projects = append(settings.Projects, linker.Project{
			ID:    p.ID,
			Attrs: p.Attrs,
		})
	}
	return settings
}

func (c Config) allProjects() []Project {
	var res []Project
	for _, g := range c.Groups {
		res = append(res, g.Projects...)
	}
	return res
}
