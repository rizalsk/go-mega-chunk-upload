package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const tempDir = "./uploads/temp/"
const finalDir = "./uploads/final/"

type UploadProgress struct {
	TotalChunks int
	Uploaded    map[int]bool
	LastChunk   int
	Error       string
	Done        bool
}

var (
	uploadSemaphore = make(chan struct{}, 5) // max 5 concurrent uploads
	progressMap     = make(map[string]*UploadProgress)
	mu              sync.Mutex
	maxChunkSize    int64 = 8 // 8 mb
)

func main() {
	app := fiber.New(fiber.Config{
		BodyLimit: 50 * 1024 * 1024, // max 50mb per upload
	})

	// Pastikan folder upload ada
	os.MkdirAll(tempDir, os.ModePerm)
	os.MkdirAll(finalDir, os.ModePerm)

	// Serve frontend
	app.Static("/", "./web")

	// API routes
	api := app.Group("/api")
	api.Post("/upload", uploadChunk)
	api.Get("/status/:fileId", getStatus)
	api.Get("/progress/:fileId", sseProgress)
	api.Post("/merge", mergeChunks)
	api.Get("/init", initUpload)

	app.Listen(":3001")
}

// InitUpload mengembalikan fileId baru
func initUpload(c *fiber.Ctx) error {
	id := uuid.New().String()
	return c.JSON(fiber.Map{
		"fileId": id,
	})
}

// UploadChunk menerima chunk file
func uploadChunk(c *fiber.Ctx) error {
	uploadSemaphore <- struct{}{}
	defer func() { <-uploadSemaphore }()

	fileId := c.FormValue("fileId")
	chunkIndex, _ := strconv.Atoi(c.FormValue("chunkIndex"))
	totalChunks, _ := strconv.Atoi(c.FormValue("totalChunks"))

	file, err := c.FormFile("chunk")
	if err != nil {
		return err
	}

	// Ambil atau buat progress
	mu.Lock()
	p, ok := progressMap[fileId]
	if !ok {
		p = &UploadProgress{
			TotalChunks: totalChunks,
			Uploaded:    make(map[int]bool),
		}
		progressMap[fileId] = p
	}
	mu.Unlock()

	// Skip jika chunk sudah ada
	mu.Lock()
	if p.Uploaded[chunkIndex] {
		mu.Unlock()
		return c.JSON(fiber.Map{"status": "skip"})
	}
	mu.Unlock()

	// Cek size 2mb
	if file.Size > maxChunkSize*1024*1024 {
		mu.Lock()
		p.Error = "chunk too large"
		mu.Unlock()
		return fiber.ErrBadRequest
	}

	// Simpan chunk
	path := fmt.Sprintf("%s%s_%d", tempDir, fileId, chunkIndex)
	if err := c.SaveFile(file, path); err != nil {
		mu.Lock()
		p.Error = err.Error()
		mu.Unlock()
		return err
	}

	// Update progress
	mu.Lock()
	p.Uploaded[chunkIndex] = true
	p.LastChunk = chunkIndex
	mu.Unlock()

	return c.JSON(fiber.Map{"status": "ok"})
}

// GetStatus mengembalikan status upload
func getStatus(c *fiber.Ctx) error {
	fileId := c.Params("fileId")

	mu.Lock()
	defer mu.Unlock()
	if p, ok := progressMap[fileId]; ok {
		return c.JSON(p)
	}

	return c.JSON(fiber.Map{
		"TotalChunks": 0,
		"Uploaded":    map[int]bool{},
	})
}

// SSE progress
func sseProgress(c *fiber.Ctx) error {
	fileId := c.Params("fileId")

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")

	ctx := c.Context() // simpan context sebelum SetBodyStreamWriter

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		var lastSentChunk = -1

		for {
			select {
			case <-ctx.Done(): // pakai ctx yang valid
				fmt.Println("Client disconnected")
				return
			default:
				mu.Lock()
				p, ok := progressMap[fileId]
				mu.Unlock()
				if !ok {
					time.Sleep(500 * time.Millisecond)
					continue
				}

				if p.Error != "" {
					fmt.Fprintf(w, "event: error\n")
					fmt.Fprintf(w, "data: %s\n\n", p.Error)
					w.Flush()
					return
				}

				if p.LastChunk != lastSentChunk {
					fmt.Fprintf(w, "event: chunk\n")
					fmt.Fprintf(w, "data: {\"chunk\": %d}\n\n", p.LastChunk)
					w.Flush()
					lastSentChunk = p.LastChunk
				}

				progress := float64(len(p.Uploaded)) / float64(p.TotalChunks) * 100
				fmt.Fprintf(w, "event: progress\n")
				fmt.Fprintf(w, "data: %.2f\n\n", progress)
				w.Flush()

				if p.Done {
					fmt.Fprintf(w, "event: done\n")
					fmt.Fprintf(w, "data: completed\n\n")
					w.Flush()

					mu.Lock()
					delete(progressMap, fileId)
					mu.Unlock()
					return
				}

				time.Sleep(500 * time.Millisecond)
			}
		}
	})

	return nil
}

// MergeChunks menggabungkan semua chunk
func mergeChunks(c *fiber.Ctx) error {
	var body struct {
		FileId      string
		TotalChunks int
		Filename    string
	}

	if err := c.BodyParser(&body); err != nil {
		return err
	}

	ext := filepath.Ext(body.Filename)
	newFileName := uuid.New().String() + ext
	finalPath := finalDir + newFileName

	out, err := os.Create(finalPath)
	if err != nil {
		return err
	}
	defer out.Close()

	for i := 0; i < body.TotalChunks; i++ {
		chunkPath := fmt.Sprintf("%s%s_%d", tempDir, body.FileId, i)

		in, err := os.Open(chunkPath)
		if err != nil {
			return err
		}

		_, err = io.Copy(out, in)
		in.Close()
		if err != nil {
			return err
		}

		os.Remove(chunkPath)
	}

	// Tandai Done dulu
	mu.Lock()
	if p, ok := progressMap[body.FileId]; ok {
		p.Done = true
	}
	mu.Unlock()

	return c.JSON(fiber.Map{"status": "merged"})
}
