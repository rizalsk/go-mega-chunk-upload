# Chunked File Upload with Go Fiber

This project implements a **chunked file upload system** using **Go (Fiber)** for the backend and **JavaScript** for the frontend. It allows uploading large files in chunks with pause, resume, and progress tracking via **Server-Sent Events (SSE)**.

## Features

- Upload large files in chunks (default 8 MB per chunk) like youtube, google drive
- Pause and resume uploads
- Track upload progress in real-time via SSE
- Merge uploaded chunks into the final file on the server
- Limit concurrent uploads (default 5)

## Project Structure
~~~
├── main.go # Go Fiber backend
├── web/
│ ├── index.html # Frontend HTML
│ └── script.js # Frontend JS for chunk upload
├── uploads/
│ ├── temp/ # Temporary chunks
│ └── final/ # Final merged files
├── go.mod
├── go.sum
├── README.md
└── .gitignore
~~~

## Requirements

- Go 1.20+
- Node.js (optional, if using build tools for frontend)
- Fiber v2 (`github.com/gofiber/fiber/v2`)
- UUID library (`github.com/google/uuid`)

## Setup

1. Clone the repository:

~~~
git clone https://github.com/yourusername/chunk-upload.git
cd chunk-upload
~~~

2. Install dependencies:
~~~
go mod tidy
~~~

3. Create upload folders (if not already created):
~~~
mkdir -p uploads/temp uploads/final
~~~

4. Run the server:
~~~
go run main.go
~~~
The server will be running on http://localhost:3001.

### Usage
1. Open the frontend:
~~~
http://localhost:3001/
~~~

2. Select a file and click Upload.
3. The upload progress will be displayed in real-time.
4. You can pause and resume the upload at any time.
5. After all chunks are uploaded, the server will merge them into a final file.


### API Endpoints
| Endpoint                | Method | Description                               |
| ----------------------- | ------ | ----------------------------------------- |
| `/api/init`             | POST   | Initialize a new upload, returns `fileId` |
| `/api/upload`           | POST   | Upload a chunk                            |
| `/api/status/:fileId`   | GET    | Get uploaded chunk status                 |
| `/api/progress/:fileId` | GET    | SSE stream for real-time progress         |
| `/api/merge`            | POST   | Merge all uploaded chunks                 |


Notes:
~~~
Maximum chunk size: 8 MB
Maximum total upload size: 50 MB / upload
Concurrent upload limit: 5
~~~