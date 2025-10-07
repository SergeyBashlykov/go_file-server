package main

import (
	"file-service/internal/service"
	"file-service/proto"
	"log"
	"net"
	"os"

	"google.golang.org/grpc"
)

func main() {
	uploadDir := "uploads"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		log.Fatalf("Failed to create upload directory: %v", err)
	}

	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	fileService := service.NewFileService(uploadDir)

	grpcServer := grpc.NewServer()
	proto.RegisterFileServiceServer(grpcServer, fileService)

	log.Println("Server started on port 50051")
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
