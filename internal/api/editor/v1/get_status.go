package editor_v1

import (
	"context"
	"errors"

	api "github.com/vlanse/glmr/internal/pb/editor/v1"
	"github.com/vlanse/glmr/internal/service/editor"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) GetStatus(ctx context.Context, req *api.GetStatusRequest) (*api.GetStatusResponse, error) {
	err := s.editorSvc.GetStatus(ctx, KindFromPb(req.GetKind()))
	switch {
	case err == nil:
		return nil, nil
	case errors.Is(err, editor.ErrUnknownKind):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return nil, status.Error(codes.FailedPrecondition, err.Error())
}
