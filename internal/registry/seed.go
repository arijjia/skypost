package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// SeedFile загружает посты из JSON-массива (поля как в proto Post) через
// UpsertPost: с той же проверкой и сбросом кэша.
func SeedFile(ctx context.Context, srv *Server, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for _, item := range raw {
		var post pb.Post
		if err := protojson.Unmarshal(item, &post); err != nil {
			return err
		}
		if _, err := srv.UpsertPost(ctx, &pb.UpsertPostRequest{Post: &post}); err != nil {
			return fmt.Errorf("пост %s: %w", post.GetId(), err)
		}
	}
	return nil
}
