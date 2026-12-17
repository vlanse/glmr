package mr_v1

import (
	"context"
	"fmt"
	"time"

	"github.com/samber/lo"
	api "github.com/vlanse/glmr/internal/pb/mr/v1"
	"github.com/vlanse/glmr/internal/service/linker"
	"github.com/vlanse/glmr/internal/service/mr"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) GetMergeRequests(ctx context.Context, req *api.GetMergeRequestsRequest) (*api.GetMergeRequestsResponse, error) {
	mrg, err := s.mrSvc.GetMergeRequests(ctx, mr.Filter{
		SkipApprovedByMe: req.GetFilter().GetSkipApprovedByMe(),
		ButStillShowMine: req.GetFilter().GetButStillShowMine(),
		ShowOnlyMine:     req.GetFilter().GetShowOnlyMine(),
		DoNotShowDrafts:  req.GetFilter().GetDoNotShowDrafts(),
	})
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}

	res := &api.GetMergeRequestsResponse{
		Groups: lo.Map(mrg, func(item mr.MergeRequestsGroup, _ int) *api.GetMergeRequestsResponse_Group {
			return &api.GetMergeRequestsResponse_Group{
				Name: item.GroupName,
				Summary: &api.GetMergeRequestsResponse_Group_Summary{
					Total:          int32(item.Summary.Total),
					Visible:        int32(item.Summary.Visible),
					Overdue:        int32(item.Summary.Overdue),
					OverdueVisible: int32(item.Summary.OverdueVisible),
					Draft:          int32(item.Summary.Draft),
					DraftVisible:   int32(item.Summary.DraftVisible),
				},
				MergeRequests: lo.Map(
					item.MergeRequests,
					func(item mr.MergeRequest, _ int) *api.GetMergeRequestsResponse_MergeRequest {
						return &api.GetMergeRequestsResponse_MergeRequest{
							// the proto field is historically named "description",
							// but it carries the MR title (the FE depends on this)
							Description: item.Title,
							Iid:         item.IID,
							Project: &api.GetMergeRequestsResponse_MergeRequest_Project{
								Id:   item.Project.ID,
								Name: item.Project.Name,
								Url:  item.Project.WebURL,
							},
							Url: item.URL,
							Author: &api.GetMergeRequestsResponse_MergeRequest_User{
								Username:  item.Author.Username,
								AvatarUrl: item.Author.AvatarURL,
								Url:       item.Author.WebURL,
								IsMe:      item.Author.IsMe,
							},
							ApprovedBy: lo.Map(item.Approvals, func(item mr.Approval, _ int) *api.GetMergeRequestsResponse_MergeRequest_User {
								return &api.GetMergeRequestsResponse_MergeRequest_User{
									Username:  item.User.Username,
									AvatarUrl: item.User.AvatarURL,
									Trusted:   item.User.IsOwner,
									Url:       item.User.WebURL,
									IsMe:      item.User.IsMe,
								}
							}),
							Status: &api.GetMergeRequestsResponse_MergeRequest_Status{
								PipelineFailed:  item.Status.PipelineFailed,
								Conflict:        item.Status.Conflict,
								Ready:           item.Status.Ready,
								Outdated:        item.Status.Outdated,
								Pending:         item.Status.Pending,
								EditorAvailable: s.editorSvc.IsProjectConfigured(item.Project.ID),
							},
							Comments: &api.GetMergeRequestsResponse_MergeRequest_Comments{
								ResolvedCount:      int32(item.CommentStats.ResolvedCount),
								UnresolvedCount:    int32(item.CommentStats.UnresolvedCount),
								OwnResolvedCount:   int32(item.CommentStats.OwnResolvedCount),
								OwnUnresolvedCount: int32(item.CommentStats.OwnUnresolvedCount),
							},
							Age:            fmt.Sprintf("%dd", int(time.Since(item.CreatedAt).Hours()/24)),
							ApprovedBefore: item.ApprovedBefore,
							Issues: lo.Map(item.Issues, func(item mr.Issue, _ int) *api.GetMergeRequestsResponse_MergeRequest_Issue {
								return &api.GetMergeRequestsResponse_MergeRequest_Issue{
									Key: item.Key,
									Url: item.URL,
								}
							}),
							DiffStatsSummary: &api.GetMergeRequestsResponse_MergeRequest_DiffStatsSummary{
								Additions: item.DiffStatsSummary.Additions,
								Deletions: item.DiffStatsSummary.Deletions,
								FileCount: item.DiffStatsSummary.FileCount,
							},
							HeadPipeline: &api.GetMergeRequestsResponse_MergeRequest_Pipeline{
								WebUrl: item.Pipeline.WebURL,
							},
							Links: lo.Map(s.linkerSvc.GetProjectLinks(item.Project.ID),
								func(item linker.Link, _ int) *api.GetMergeRequestsResponse_MergeRequest_Link {
									return &api.GetMergeRequestsResponse_MergeRequest_Link{
										DisplayName: item.DisplayName,
										Url:         item.Link,
									}
								},
							),
						}
					},
				),
			}
		}),
	}

	return res, nil
}
