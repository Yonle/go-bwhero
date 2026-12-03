package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
)

var semaphore_anim = make(chan struct{}, runtime.NumCPU())

func wait(ctx context.Context) bool {
	select {
	case semaphore_anim <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func process_anim(
	ctx context.Context,
	w io.Writer,
	body io.Reader,
	format string,
	thumbWidth,
	quality,
	grayscale int,
) error {
	if !wait(ctx) {
		return context.Canceled
	}
	defer func() { <-semaphore_anim }()

	filters := ffmpegFilterBuilder(grayscale, thumbWidth, false)

	var buf bytes.Buffer

	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-loglevel", "warning",
		"-f", format,
		"-i", "pipe:0",
		"-pix_fmt", "yuva420p",
		"-vf", filters,
		"-c:v", "libwebp",
		"-loop", "0",
		"-q:v", strconv.Itoa(quality),
		"-compression_level", "2",
		"-f", "webp",
		"pipe:1",
	)

	cmd.Stdin = body
	cmd.Stdout = &buf
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return err
	}

	data := buf.Bytes()

	if len(data) < 12 ||
		string(data[:4]) != "RIFF" ||
		string(data[8:12]) != "WEBP" {
		return errors.New("invalid WebP RIFF header")
	}

	if uint64(len(data)-8) > uint64(^uint32(0)) {
		return errors.New("WebP exceeds RIFF size limit")
	}

	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))

	_, err := w.Write(data)
	return err
}
