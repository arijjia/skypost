package fusion

import (
	"context"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// GRPCRegistry приспосабливает клиент PostRegistry к RegistryClient.
type GRPCRegistry struct{ Client pb.PostRegistryClient }

// GetPost запрашивает пост у registry.
func (g GRPCRegistry) GetPost(ctx context.Context, id string) (*pb.Post, error) {
	return g.Client.GetPost(ctx, &pb.GetPostRequest{Id: id})
}
