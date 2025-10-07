package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"file-service/proto"
)

type FileService struct {
	proto.UnimplementedFileServiceServer
	uploadDir   string
	mu          sync.RWMutex
	uploadSem   chan struct{}
	downloadSem chan struct{}
	listSem     chan struct{}
}

func NewFileService(uploadDir string) *FileService {
	return &FileService{
		uploadDir:   uploadDir,
		uploadSem:   make(chan struct{}, 10),
		downloadSem: make(chan struct{}, 10),
		listSem:     make(chan struct{}, 100),
	}
}

func (s *FileService) UploadFile(stream proto.FileService_UploadFileServer) error {
	s.uploadSem <- struct{}{}
	defer func() { <-s.uploadSem }()

	var fileData []byte
	var filename string

	for {
		req, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		switch data := req.Data.(type) {
		case *proto.UploadRequest_Info:
			filename = data.Info.Filename
		case *proto.UploadRequest_Chunk:
			fileData = append(fileData, data.Chunk...)
		}
	}

	if filename == "" {
		return fmt.Errorf("filename not provided")
	}

	filePath := filepath.Join(s.uploadDir, filename)

	if err := os.WriteFile(filePath, fileData, 0644); err != nil {
		return err
	}

	return stream.SendAndClose(&proto.UploadResponse{
		Filename: filename,
		Size:     uint32(len(fileData)),
		Message:  "File uploaded successfully",
	})
}

func (s *FileService) DownloadFile(req *proto.DownloadRequest, stream proto.FileService_DownloadFileServer) error {
	s.downloadSem <- struct{}{}
	defer func() { <-s.downloadSem }()

	filePath := filepath.Join(s.uploadDir, req.Filename)

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	buffer := make([]byte, 1024*32)

	for {
		n, err := file.Read(buffer)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		if err := stream.Send(&proto.DownloadResponse{
			Chunk: buffer[:n],
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *FileService) ListFiles(ctx context.Context, req *proto.ListRequest) (*proto.ListResponse, error) {
	s.listSem <- struct{}{}
	defer func() { <-s.listSem }()

	files, err := os.ReadDir(s.uploadDir)
	if err != nil {
		return nil, err
	}

	var fileList []*proto.File
	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filePath := filepath.Join(s.uploadDir, file.Name())
		info, err := os.Stat(filePath)
		if err != nil {
			continue
		}

		fileList = append(fileList, &proto.File{
			Filename:  file.Name(),
			CreatedAt: info.ModTime().Format(time.RFC3339),
			UpdatedAt: info.ModTime().Format(time.RFC3339),
		})
	}

	return &proto.ListResponse{Files: fileList}, nil
}
