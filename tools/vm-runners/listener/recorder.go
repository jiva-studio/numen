package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const frameInterval = 500 * time.Millisecond

// Capturer takes a picture of the screen of a guest from the host.
type Capturer interface {
	CaptureScreen(ctx context.Context, instance Instance, file string) error
}

// Recorder films the screen of a guest from the host, for a guest that cannot film itself.
// A guest asks it over HTTP, and it tells guests apart by their address.
type Recorder struct {
	Capturer Capturer
	FFmpeg   string
	Dir      string

	mutex      sync.Mutex
	instances  map[string]Instance
	recordings map[string]*filmSession
}

type filmSession struct {
	folder string
	cancel context.CancelFunc
	done   chan struct{}
}

func (r *Recorder) Add(instance Instance) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.instances == nil {
		r.instances = map[string]Instance{}
	}
	r.instances[instance.Host] = instance
}

func (r *Recorder) Remove(instance Instance) {
	r.mutex.Lock()
	delete(r.instances, instance.Host)
	running := r.recordings[instance.Host]
	delete(r.recordings, instance.Host)
	r.mutex.Unlock()
	if running != nil {
		running.cancel()
		<-running.done
		_ = os.RemoveAll(running.folder)
	}
}

func (r *Recorder) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil || request.Method != http.MethodPost {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	switch request.URL.Path {
	case "/start":
		err = r.start(host)
	case "/stop":
		var file string
		if file, err = r.stop(request.Context(), host); err == nil {
			defer func() { _ = os.RemoveAll(filepath.Dir(file)) }()
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeFile(w, request, file)
			return
		}
	default:
		http.NotFound(w, request)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
	}
}

func (r *Recorder) start(host string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	instance, known := r.instances[host]
	if !known {
		return fmt.Errorf("no guest has the address %s", host)
	}
	if r.recordings[host] != nil {
		return fmt.Errorf("the guest %s is recording already", instance.Name)
	}
	folder, err := os.MkdirTemp(r.Dir, instance.Name+"-")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	running := &filmSession{folder: folder, cancel: cancel, done: make(chan struct{})}
	if r.recordings == nil {
		r.recordings = map[string]*filmSession{}
	}
	r.recordings[host] = running
	go r.captureFrames(ctx, instance, running)
	return nil
}

func (r *Recorder) captureFrames(ctx context.Context, instance Instance, running *filmSession) {
	defer close(running.done)
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	for frame := 0; ctx.Err() == nil; frame++ {
		_ = r.Capturer.CaptureScreen(ctx, instance, filepath.Join(running.folder, fmt.Sprintf("%06d.png", frame)))
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (r *Recorder) stop(ctx context.Context, host string) (string, error) {
	r.mutex.Lock()
	running := r.recordings[host]
	delete(r.recordings, host)
	r.mutex.Unlock()
	if running == nil {
		return "", fmt.Errorf("the guest %s is not recording", host)
	}
	running.cancel()
	<-running.done
	file := filepath.Join(running.folder, "screen.mp4")
	err := run(ctx, r.FFmpeg, "-y", "-framerate", "2", "-i", filepath.Join(running.folder, "%06d.png"),
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", file)
	if err != nil {
		_ = os.RemoveAll(running.folder)
		return "", fmt.Errorf("encode the video: %w", err)
	}
	return file, nil
}

func (p Parallels) CaptureScreen(ctx context.Context, instance Instance, file string) error {
	return exec.CommandContext(ctx, "prlctl", "capture", instance.Name, "--file", file).Run()
}

func startRecorder(ctx context.Context, o options, logger *slog.Logger) *Recorder {
	if o.recordAddr == "" {
		return nil
	}
	dir, err := os.MkdirTemp("", "numen-recording-")
	if err != nil {
		logger.Error("make the recording folder", "error", err)
		return nil
	}
	recorder := &Recorder{Capturer: Parallels{}, FFmpeg: o.ffmpeg, Dir: dir}
	server := &http.Server{Addr: o.recordAddr, Handler: recorder, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("serve the recordings", "error", err)
		}
	}()
	go func() {
		<-ctx.Done()
		_ = server.Shutdown(context.WithoutCancel(ctx))
		_ = os.RemoveAll(dir)
	}()
	return recorder
}
