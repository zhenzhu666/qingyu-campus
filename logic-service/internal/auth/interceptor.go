package auth

import (
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	pb "jobportal/api/v1"
	token "jobportal/internal/auth"
)

type principal struct{}

func Actor(ctx context.Context, role string) (token.Actor, error) {
	who, ok := ctx.Value(principal{}).(token.Actor)
	if !ok {
		return token.Actor{}, status.Error(codes.Unauthenticated, "missing identity")
	}
	if who.Role != role {
		return token.Actor{}, status.Error(codes.PermissionDenied, "wrong role")
	}
	return who, nil
}
func Interceptor(key []byte) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		switch info.FullMethod {
		case pb.Auth_Register_FullMethodName, pb.Auth_Login_FullMethodName, pb.Portal_Check_FullMethodName:
			return next(ctx, req)
		}
		verified, err := authenticated(ctx, key)
		if err != nil {
			return nil, err
		}
		return next(verified, req)
	}
}
func authenticated(ctx context.Context, key []byte) (context.Context, error) {
	headers := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(headers) != 1 {
		return nil, status.Error(codes.Unauthenticated, "missing token")
	}
	who, err := token.Bearer(key, headers[0])
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "bad token")
	}
	return context.WithValue(ctx, principal{}, who), nil
}

type identified struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *identified) Context() context.Context { return s.ctx }
func StreamInterceptor(key []byte) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		ctx, err := authenticated(ss.Context(), key)
		if err != nil {
			return err
		}
		return next(srv, &identified{ServerStream: ss, ctx: ctx})
	}
}
