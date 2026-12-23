package settings_v1

import (
	"github.com/samber/lo"
	editorV1 "github.com/vlanse/glmr/internal/api/editor/v1"
	api "github.com/vlanse/glmr/internal/pb/settings/v1"
	"github.com/vlanse/glmr/internal/service/settings"
)

func configToPb(cfg settings.Config, configPath string) *api.Config {
	return &api.Config{
		ConfigPath: configPath,
		Gitlab: &api.Config_Gitlab{
			Url:   cfg.Gitlab.URL,
			Token: cfg.Gitlab.Token,
			Bots:  cfg.Gitlab.Bots,
		},
		Jira: &api.Config_Jira{Url: cfg.JIRA.URL},
		Editors: lo.Map(cfg.Editors, func(item settings.Editor, _ int) *api.Config_Editor {
			return &api.Config_Editor{
				Kind:    editorV1.KindToPb(item.Kind),
				Enabled: item.Enabled,
				Param:   item.Param,
			}
		}),
		ShowStarred: cfg.ShowStarred,
		Groups: lo.Map(cfg.Groups, func(item settings.Group, _ int) *api.Config_Group {
			return &api.Config_Group{
				Name: item.Name,
				Projects: lo.Map(item.Projects, func(item settings.Project, _ int) *api.Config_Project {
					return &api.Config_Project{
						Name:  item.Name,
						Id:    item.ID,
						Path:  item.Path,
						Attrs: item.LinkAttrs(),
					}
				}),
			}
		}),
		ProjectLinks: lo.Map(cfg.ProjectLinks, func(item settings.ProjectLink, _ int) *api.Config_ProjectLink {
			return &api.Config_ProjectLink{
				DisplayName: item.DisplayName,
				Template:    item.Template,
			}
		}),
	}
}

func configFromPb(req *api.Config) settings.Config {
	var cfg settings.Config

	cfg.Gitlab.URL = req.GetGitlab().GetUrl()
	cfg.Gitlab.Token = req.GetGitlab().GetToken()
	cfg.Gitlab.Bots = req.GetGitlab().GetBots()
	cfg.JIRA.URL = req.GetJira().GetUrl()
	cfg.Editors = lo.Map(req.GetEditors(), func(item *api.Config_Editor, _ int) settings.Editor {
		return settings.Editor{
			Kind:    editorV1.KindFromPb(item.GetKind()),
			Enabled: item.GetEnabled(),
			Param:   item.GetParam(),
		}
	})
	cfg.ShowStarred = req.GetShowStarred()

	cfg.Groups = lo.Map(req.GetGroups(), func(item *api.Config_Group, _ int) settings.Group {
		return settings.Group{
			Name: item.GetName(),
			Projects: lo.Map(item.GetProjects(), func(item *api.Config_Project, _ int) settings.Project {
				attrs := make(settings.Attrs, len(item.GetAttrs()))
				for k, v := range item.GetAttrs() {
					attrs[k] = v
				}
				return settings.Project{
					ID:    item.GetId(),
					Name:  item.GetName(),
					Path:  item.GetPath(),
					Attrs: attrs,
				}
			}),
		}
	})

	cfg.ProjectLinks = lo.Map(req.GetProjectLinks(), func(item *api.Config_ProjectLink, _ int) settings.ProjectLink {
		return settings.ProjectLink{
			DisplayName: item.GetDisplayName(),
			Template:    item.GetTemplate(),
		}
	})

	return cfg
}
