let isPaused = false;
let controllers = [];
let currentFile = null;
let fileId = null;
const CHUNK_SIZE = 8; // 8 MB
const progressTextElm = document.getElementById("progress-text");
const progressBarElm = document.getElementById("progress-bar");

async function startUpload() {
  currentFile = document.getElementById("fileInput").files[0];
  
  progressTextElm.innerText = 0 + "%";
  progressBarElm.style.width = 0 + "%";

  const res = await fetch("/api/init");
  const data = await res.json();

  fileId = data.fileId;

  listenProgress(fileId);

  upload();
}

async function upload() {
  const file = currentFile;
  const chunkSize = CHUNK_SIZE * 1024 * 1024;
  const totalChunks = Math.ceil(file.size / chunkSize);

  const res = await fetch(`/api/status/${fileId}`);
  const status = await res.json();

  const uploaded = new Set(Object.keys(status.Uploaded || {}).map(Number));

  const tasks = [];

  for (let i = 0; i < totalChunks; i++) {
    if (uploaded.has(i)) continue;
    tasks.push(() => sendChunk(file, i, totalChunks, chunkSize));
  }
  await uploadWithLimit(tasks, 5);

  await fetch("/api/merge", {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({
      fileId,
      totalChunks,
      filename: file.name
    })
  });

  alert('Upload complete')
  console.log("Upload complete");
}

async function sendChunk(file, index, totalChunks, chunkSize) {
  if (isPaused) return;
  console.log("START chunk", index);
  const start = index * chunkSize;
  const end = Math.min(file.size, start + chunkSize);

  const chunk = file.slice(start, end);

  const fd = new FormData();
  fd.append("fileId", fileId);
  fd.append("chunkIndex", index);
  fd.append("totalChunks", totalChunks);
  fd.append("chunk", chunk);

  const controller = new AbortController();
  controllers.push(controller);

  await fetch("/api/upload", {
    method: "POST",
    body: fd,
    signal: controller.signal
  });
}

function pause() {
  isPaused = true;
  controllers.forEach(c => c.abort());
  controllers = [];
}

function resume() {
  isPaused = false;
  upload();
}

function listenProgress(fileId) {
  let evt;

  function connect() {
    evt = new EventSource(`/api/progress/${fileId}`);

    evt.addEventListener("progress", (e) => {
      const p = parseFloat(e.data);
      progressTextElm.innerText = p.toFixed(2) + "%";
      progressBarElm.style.width = p.toFixed(2) + "%";
    });

    evt.addEventListener("chunk", (e) => {
      const data = JSON.parse(e.data);
      console.log("Chunk uploaded:", data.chunk);
    });

    evt.addEventListener("done", () => {
      console.log("Upload complete");
      evt.close();
    });

    evt.addEventListener("error", (e) => {
      console.error("Error:", e.data);
      evt.close();
    });

    // auto reconnect
    evt.onerror = () => {
      console.log("Reconnecting SSE...");
      evt.close();
      setTimeout(connect, 1000);
    };
  }

  connect();
}

async function uploadWithLimit(tasks, limit = 5) {
  const results = [];
  const executing = [];

  for (const task of tasks) {
    const p = task().then((res) => {
      executing.splice(executing.indexOf(p), 1);
      return res;
    });

    results.push(p);
    executing.push(p);

    if (executing.length >= limit) {
      await Promise.race(executing);
    }
  }

  return Promise.all(results);
}