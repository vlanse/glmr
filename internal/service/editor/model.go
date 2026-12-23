package editor

import "context"

const (
	KindBasic           = "basic"
	KindJetBrainsBridge = "jetbrains-bridge"
)

const (
	ParamCmd      = "cmd"
	ParamCheckout = "checkout"
)

type Project struct {
	ID   int64
	Path string
}

type Integration struct {
	Kind    string
	Enabled bool
	Param   map[string]string
}

type Settings struct {
	Integrations []Integration
	Projects     []Project
}

type integration interface {
	openMR(ctx context.Context, project Project, iid int64) error
	status(ctx context.Context) error
}
