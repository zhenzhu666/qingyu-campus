package main

import (
	"context"
	"google.golang.org/grpc"
	pb "jobportal/api/v1"
	"jobportal/internal/config"
	"jobportal/logic-service/internal/analysis"
	"jobportal/logic-service/internal/applications"
	"jobportal/logic-service/internal/auth"
	"jobportal/logic-service/internal/db"
	"jobportal/logic-service/internal/jobs"
	"jobportal/logic-service/internal/resume"
	"jobportal/logic-service/internal/storage"
	"log"
	"net"
)

type portal struct{ pb.UnimplementedPortalServer }

func (portal) Check(context.Context, *pb.CheckRequest) (*pb.CheckResponse, error) {
	return &pb.CheckResponse{Status: "SERVING"}, nil
}
func main() {
	sql, err := db.Open()
	if err != nil {
		log.Fatal("database unavailable, check DB_ADDR and application credentials")
	}
	listener, err := net.Listen("tcp", config.Env("LOGIC_ADDR", "127.0.0.1:50051"))
	if err != nil {
		log.Fatal(err)
	}
	key := []byte(config.Secret("jwt"))
	store, err := storage.Open()
	if err != nil {
		log.Fatal("invalid storage configuration")
	}
	server := grpc.NewServer(grpc.UnaryInterceptor(auth.Interceptor(key)), grpc.StreamInterceptor(auth.StreamInterceptor(key)))
	matcher, name, err := configuredModel()
	if err != nil {
		log.Fatal(err)
	}
	pb.RegisterAnalysesServer(server, &analysis.Service{DB: sql, Model: matcher, Name: name})
	pb.RegisterApplicationsServer(server, &applications.Service{DB: sql, Store: store})
	pb.RegisterResumesServer(server, &resume.Service{DB: sql, Store: store})
	pb.RegisterAuthServer(server, &auth.Service{DB: sql, Key: key})
	pb.RegisterPortalServer(server, portal{})
	pb.RegisterJobsServer(server, &jobs.Service{DB: sql})
	log.Printf("logic listening on %s", listener.Addr())
	log.Fatal(server.Serve(listener))
}
