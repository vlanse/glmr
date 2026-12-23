package editor_v1

import (
	api "github.com/vlanse/glmr/internal/pb/editor/v1"
	"github.com/vlanse/glmr/internal/service/editor"
)

func KindToPb(kind string) api.EditorKind {
	switch kind {
	case editor.KindBasic:
		return api.EditorKind_EDITOR_KIND_BASIC
	case editor.KindJetBrainsBridge:
		return api.EditorKind_EDITOR_KIND_JETBRAINS_BRIDGE
	}
	return api.EditorKind_EDITOR_KIND_UNSPECIFIED
}

func KindFromPb(kind api.EditorKind) string {
	switch kind {
	case api.EditorKind_EDITOR_KIND_BASIC:
		return editor.KindBasic
	case api.EditorKind_EDITOR_KIND_JETBRAINS_BRIDGE:
		return editor.KindJetBrainsBridge
	}
	return ""
}
