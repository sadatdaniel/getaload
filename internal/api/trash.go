package api

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/sadatdaniel/getaload/internal/fsapi"
)

type trashOut struct {
	Days  int             `json:"days" doc:"how long deleted files stay; less when a download needs the room"`
	Items []fsapi.Trashed `json:"items" doc:"last deleted first; path is where it was"`
}

type trashID struct {
	Trash string `json:"trash" doc:"what /v1/trash/restore takes; empty when it was deleted for good"`
}

func (s *server) trashRoutes(api huma.API) {
	huma.Register(api, op("fs-delete", "DELETE", "/v1/fs", "write", "Move a file or folder to the trash, or delete it for good"),
		func(ctx context.Context, in *struct {
			Path    string `query:"path" required:"true"`
			Forever bool   `query:"forever" doc:"delete for good; 422 without it means the trash can't take this"`
		}) (*struct{ Body trashID }, error) {
			f, err := s.fs(ctx)
			if err != nil {
				return nil, err
			}
			var id string
			if in.Forever {
				err = f.Remove(in.Path)
			} else {
				id, err = f.Trash(in.Path)
			}
			if err != nil {
				return nil, fsErr(err)
			}
			return body(trashID{id}), nil
		})
	huma.Register(api, op("trash-list", "GET", "/v1/trash", "read", "Deleted files that can still come back"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body trashOut }, error) {
			f, err := s.fs(ctx)
			if err != nil {
				return nil, err
			}
			items, err := f.Trashed()
			return body(trashOut{Days: int(fsapi.TrashKeep.Hours() / 24), Items: items}), err
		})
	huma.Register(api, op("trash-restore", "POST", "/v1/trash/restore", "write", "Put a deleted file or folder back where it was (never overwrites: it gets another name)"),
		func(ctx context.Context, in *struct {
			Body struct {
				ID string `json:"id" minLength:"1"`
			}
		}) (*struct {
			Body struct {
				Path string `json:"path" doc:"where it is now"`
			}
		}, error) {
			f, err := s.fs(ctx)
			if err != nil {
				return nil, err
			}
			p, err := f.Restore(in.Body.ID)
			if err != nil {
				return nil, fsErr(err)
			}
			out := &struct {
				Body struct {
					Path string `json:"path" doc:"where it is now"`
				}
			}{}
			out.Body.Path = p
			return out, nil
		})
	huma.Register(api, op("trash-empty", "DELETE", "/v1/trash", "write", "Delete for good what is in the trash: one deletion, or all"),
		func(ctx context.Context, in *struct {
			ID string `query:"id" doc:"one deletion; without it, everything"`
		}) (*struct{}, error) {
			f, err := s.fs(ctx)
			if err != nil {
				return nil, err
			}
			if err := f.EmptyTrash(in.ID); err != nil {
				return nil, fsErr(err)
			}
			return nil, nil
		})
}
