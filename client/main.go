package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"file-service/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := proto.NewFileServiceClient(conn)

	fmt.Println("=== File Service Client ===")
	fmt.Println("Connected to server localhost:50051")

	scanner := bufio.NewScanner(os.Stdin)

	for {
		showMenu()
		fmt.Print("Select option: ")

		if !scanner.Scan() {
			break
		}

		choice := strings.TrimSpace(scanner.Text())

		switch choice {
		case "1":
			listFiles(client)
		case "2":
			uploadFileInteractive(client, scanner)
		case "3":
			downloadFileInteractive(client, scanner)
		case "4":
			fmt.Println("Goodbye!")
			return
		default:
			fmt.Println("Invalid option. Please try again.")
		}

		fmt.Println()
	}
}

func showMenu() {
	fmt.Println("\n--- Available Operations ---")
	fmt.Println("1. List files on server")
	fmt.Println("2. Upload file to server")
	fmt.Println("3. Download file from server")
	fmt.Println("4. Exit")
}

func listFiles(client proto.FileServiceClient) {
	fmt.Println("\nGetting file list from server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resp, err := client.ListFiles(ctx, &proto.ListRequest{})
	if err != nil {
		log.Printf("Failed to get file list: %v", err)
		return
	}

	if len(resp.Files) == 0 {
		fmt.Println("No files found on server")
		return
	}

	fmt.Printf("Found %d files on server:\n", len(resp.Files))
	for i, file := range resp.Files {
		fmt.Printf("   %d. %s\n", i+1, file.Filename)
		fmt.Printf("      Created: %s\n", formatTime(file.CreatedAt))
		fmt.Printf("      Updated: %s\n", formatTime(file.UpdatedAt))
	}
}

func uploadFileInteractive(client proto.FileServiceClient, scanner *bufio.Scanner) {
	fmt.Println("\n File Upload")

	fmt.Println("Local files in current directory:")
	localFiles := listLocalFiles()
	if len(localFiles) == 0 {
		fmt.Println("   No files found in current directory")
		return
	}

	fmt.Print("Enter filename to upload: ")
	if !scanner.Scan() {
		return
	}
	filename := strings.TrimSpace(scanner.Text())

	if !fileExists(filename) {
		fmt.Printf("File '%s' not found\n", filename)
		fmt.Println("Available files:", strings.Join(localFiles, ", "))
		return
	}

	fmt.Printf("Uploading '%s'...\n", filename)
	if err := uploadFile(client, filename); err != nil {
		log.Printf("Upload failed: %v", err)
	} else {
		fmt.Printf("File '%s' uploaded successfully\n", filename)
	}
}

func downloadFileInteractive(client proto.FileServiceClient, scanner *bufio.Scanner) {
	fmt.Println("\nFile Download")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resp, err := client.ListFiles(ctx, &proto.ListRequest{})
	if err != nil {
		log.Printf("Failed to get file list: %v", err)
		return
	}

	if len(resp.Files) == 0 {
		fmt.Println("No files available for download")
		return
	}

	fmt.Println("Files available on server:")
	for i, file := range resp.Files {
		fmt.Printf("   %d. %s\n", i+1, file.Filename)
	}

	fmt.Print("Enter filename to download: ")
	if !scanner.Scan() {
		return
	}
	filename := strings.TrimSpace(scanner.Text())

	fileExistsOnServer := false
	for _, file := range resp.Files {
		if file.Filename == filename {
			fileExistsOnServer = true
			break
		}
	}

	if !fileExistsOnServer {
		fmt.Printf("File '%s' not found on server\n", filename)
		return
	}

	fmt.Print("Enter local filename to save as (press Enter for same name): ")
	if !scanner.Scan() {
		return
	}
	saveFilename := strings.TrimSpace(scanner.Text())
	if saveFilename == "" {
		saveFilename = filename
	}

	fmt.Printf("Downloading '%s' as '%s'...\n", filename, saveFilename)
	if err := downloadFile(client, filename, saveFilename); err != nil {
		log.Printf("Download failed: %v", err)
	} else {
		fmt.Printf("File downloaded successfully as '%s'\n", saveFilename)
	}
}

func listLocalFiles() []string {
	var files []string

	entries, err := os.ReadDir(".")
	if err != nil {
		return files
	}

	for _, entry := range entries {
		if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			if !isExecutable(entry.Name()) && !isHidden(entry.Name()) {
				info, err := entry.Info()
				if err == nil && info.Size() > 0 {
					files = append(files, entry.Name())
				}
			}
		}
	}
	return files
}

func isExecutable(filename string) bool {
	return strings.HasSuffix(filename, ".exe") ||
		strings.HasSuffix(filename, ".bin") ||
		strings.HasSuffix(filename, ".out")
}

func isHidden(filename string) bool {
	return strings.HasPrefix(filename, ".")
}

func fileExists(filename string) bool {
	info, err := os.Stat(filename)
	if os.IsNotExist(err) {
		return false
	}
	return !info.IsDir()
}

func uploadFile(client proto.FileServiceClient, filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("cannot open file: %v", err)
	}
	defer file.Close()

	fileInfo, _ := file.Stat()
	fileSize := fileInfo.Size()
	fmt.Printf("   File size: %d bytes\n", fileSize)

	stream, err := client.UploadFile(context.Background())
	if err != nil {
		return fmt.Errorf("cannot create upload stream: %v", err)
	}

	if err := stream.Send(&proto.UploadRequest{
		Data: &proto.UploadRequest_Info{
			Info: &proto.FileInfo{Filename: filename},
		},
	}); err != nil {
		return fmt.Errorf("cannot send file info: %v", err)
	}

	buffer := make([]byte, 32*1024)
	totalSent := 0

	for {
		n, err := file.Read(buffer)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("cannot read file: %v", err)
		}

		if err := stream.Send(&proto.UploadRequest{
			Data: &proto.UploadRequest_Chunk{
				Chunk: buffer[:n],
			},
		}); err != nil {
			return fmt.Errorf("cannot send chunk: %v", err)
		}

		totalSent += n
		progress := float64(totalSent) / float64(fileSize) * 100
		fmt.Printf("   Progress: %d/%d bytes (%.1f%%)\r", totalSent, fileSize, progress)
	}

	fmt.Println()

	resp, err := stream.CloseAndRecv()
	if err != nil {
		return fmt.Errorf("cannot receive response: %v", err)
	}

	fmt.Printf("   Server response: %s\n", resp.Message)
	return nil
}

func downloadFile(client proto.FileServiceClient, filename, savePath string) error {
	stream, err := client.DownloadFile(context.Background(), &proto.DownloadRequest{
		Filename: filename,
	})
	if err != nil {
		return fmt.Errorf("cannot create download stream: %v", err)
	}

	file, err := os.Create(savePath)
	if err != nil {
		return fmt.Errorf("cannot create file: %v", err)
	}
	defer file.Close()

	totalReceived := 0
	startTime := time.Now()

	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("cannot receive chunk: %v", err)
		}

		n, err := file.Write(resp.Chunk)
		if err != nil {
			return fmt.Errorf("cannot write chunk: %v", err)
		}

		totalReceived += n
		elapsed := time.Since(startTime).Seconds()
		speed := float64(totalReceived) / elapsed / 1024

		fmt.Printf("  Downloaded: %d bytes (%.1f KB/s)\r", totalReceived, speed)
	}

	fmt.Printf("   Download complete: %d bytes total\n", totalReceived)
	return nil
}

func formatTime(timestamp string) string {
	t, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return timestamp
	}
	return t.Format("2006-01-02 15:04:05")
}
