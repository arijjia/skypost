// Package registry — бизнес-логика реестра постов и gRPC-сервер
// PostRegistry. Хранилище и кэш передаются интерфейсами, поэтому логика
// проверяется без PostgreSQL и Redis.
package registry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// ErrNotFound — поста нет в хранилище.
var ErrNotFound = errors.New("пост не найден")

// Store — постоянное хранилище постов.
type Store interface {
	Get(ctx context.Context, id string) (*pb.Post, error)
	List(ctx context.Context) ([]*pb.Post, error)
	Upsert(ctx context.Context, p *pb.Post) (*pb.Post, error)
}

// Cache — кэш постов (Redis).
type Cache interface {
	Get(ctx context.Context, id string) (*pb.Post, bool, error)
	Set(ctx context.Context, p *pb.Post) error
	Delete(ctx context.Context, id string) error
}

// Server реализует PostRegistry.
type Server struct {
	pb.UnimplementedPostRegistryServer
	store Store
	cache Cache
	log   *slog.Logger
	now   func() time.Time
}

// NewServer создаёт сервер; log и now могут быть nil.
func NewServer(store Store, cache Cache, log *slog.Logger, now func() time.Time) *Server {
	if log == nil {
		log = slog.Default()
	}
	if now == nil {
		now = time.Now
	}
	return &Server{store: store, cache: cache, log: log, now: now}
}

// GetPost: сначала кэш, потом база. Сбой Redis не ломает запрос — пост
// просто читается из базы.
func (s *Server) GetPost(ctx context.Context, req *pb.GetPostRequest) (*pb.Post, error) {
	id := req.GetId()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "не указан id поста")
	}
	post, ok, err := s.cache.Get(ctx, id)
	if err != nil {
		s.log.Warn("кэш недоступен", "op", "get", "id", id, "err", err)
	}
	if ok {
		return post, nil
	}
	post, err = s.store.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "пост %q не найден", id)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "чтение поста: %v", err)
	}
	if err := s.cache.Set(ctx, post); err != nil {
		s.log.Warn("кэш недоступен", "op", "set", "id", id, "err", err)
	}
	return post, nil
}

// ListPosts возвращает все посты из базы.
func (s *Server) ListPosts(ctx context.Context, _ *pb.ListPostsRequest) (*pb.ListPostsResponse, error) {
	posts, err := s.store.List(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "список постов: %v", err)
	}
	return &pb.ListPostsResponse{Posts: posts}, nil
}

// UpsertPost проверяет пост, сохраняет его и сбрасывает кэш.
func (s *Server) UpsertPost(ctx context.Context, req *pb.UpsertPostRequest) (*pb.Post, error) {
	post := proto.Clone(req.GetPost()).(*pb.Post)
	if err := Validate(post); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	post.UpdatedUnixMs = s.now().UnixMilli()
	saved, err := s.store.Upsert(ctx, post)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "сохранение поста: %v", err)
	}
	if err := s.cache.Delete(ctx, post.GetId()); err != nil {
		// Без сброса старая калибровка проживёт в кэше до истечения TTL.
		s.log.Warn("кэш не сброшен", "id", post.GetId(), "err", err)
	}
	return saved, nil
}

// Validate проверяет, что пост можно использовать в геометрии.
func Validate(p *pb.Post) error {
	var problems []string
	if p == nil {
		return errors.New("пост не передан")
	}
	if strings.TrimSpace(p.GetId()) == "" {
		problems = append(problems, "пустой id")
	}
	if p.GetLatitude() < -90 || p.GetLatitude() > 90 {
		problems = append(problems, fmt.Sprintf("широта %v вне [-90, 90]", p.GetLatitude()))
	}
	if p.GetLongitude() < -180 || p.GetLongitude() > 180 {
		problems = append(problems, fmt.Sprintf("долгота %v вне [-180, 180]", p.GetLongitude()))
	}
	if c := p.GetCamera(); c != nil {
		if c.GetHfovDeg() <= 0 || c.GetHfovDeg() >= 180 {
			problems = append(problems, fmt.Sprintf("угол обзора %v вне (0, 180)", c.GetHfovDeg()))
		}
		if c.GetAzimuthDeg() < 0 || c.GetAzimuthDeg() >= 360 {
			problems = append(problems, fmt.Sprintf("азимут камеры %v вне [0, 360)", c.GetAzimuthDeg()))
		}
		if c.GetElevationDeg() < -90 || c.GetElevationDeg() > 90 {
			problems = append(problems, fmt.Sprintf("угол места камеры %v вне [-90, 90]", c.GetElevationDeg()))
		}
		if c.GetWidth() <= 0 || c.GetHeight() <= 0 {
			problems = append(problems, "размер кадра должен быть положительным")
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
