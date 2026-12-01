// internal/share/video.go
package share

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ksauraj/shellrecap/internal/render"
)

// The video is the Recap GIF at full HD, for where GIFs aren't taken or
// get squashed: Instagram, LinkedIn and TikTok want video
var videoSize = size{1920, 1080}

const (
	// videoSlideFrames is how long each slide stays up, at fps frames a
	// second, and videoRevealFrames how long its numbers count up for
	videoSlideFrames  = 30
	videoRevealFrames = 11
	// videoFPS is the frame rate the video is written at; frames repeat
	// to fill it, since platforms turn down slide-show frame rates
	videoFPS = 30
)

// findFFmpeg is where ffmpeg is, swapped out in tests
var findFFmpeg = func() (string, error) { return exec.LookPath("ffmpeg") }

// ErrNoFFmpeg is returned when there's no ffmpeg to write the video with
var ErrNoFFmpeg = fmt.Errorf("making the video needs ffmpeg")

// recapFrames are the Recap slides animated, cols wide on a canvas of sz:
// how many frames there are, and how to draw each
func recapFrames(r Recap, sz size, cols, perSlide, reveal int) (int, func(i int) *image.RGBA, error) {
	recapScene := func(card string) scene {
		return scene{header: r.brand(), content: card, footer: credit(), center: true}
	}
	final := r.slides(cols, render.Anim{Progress: 1})
	if len(final) == 0 {
		return 0, nil, fmt.Errorf("there are no slides to share")
	}
	var scenes []scene
	for _, card := range final {
		scenes = append(scenes, recapScene(card))
	}
	rend := newRenderer(fitCell(cols, tallest(scenes), sz))
	return perSlide * len(final), func(i int) *image.RGBA {
		slide, tick := i/perSlide, i%perSlide
		card := r.slides(cols, render.Anim{Progress: ease(tick, reveal), Frame: i})[slide]
		return rend.paint(sz, cols, recapScene(card))
	}, nil
}

// videoArgs are ffmpeg's arguments for raw frames on stdin, written as an
// MP4 that plays everywhere: H.264 in yuv420p, with the index first so it
// starts playing before it's all downloaded. Only encoder differs between
// tries.
func videoArgs(out string, encoder []string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", videoSize.w, videoSize.h),
		"-framerate", fmt.Sprint(fps), "-i", "-", "-an"}
	args = append(args, encoder...)
	return append(args, "-pix_fmt", "yuv420p", "-r", fmt.Sprint(videoFPS), "-movflags", "+faststart", out)
}

// videoEncoders are tried in order: x264 where ffmpeg has it, then the
// MPEG-4 encoder every ffmpeg has
var videoEncoders = [][]string{
	{"-c:v", "libx264", "-preset", "medium", "-crf", "20"},
	{"-c:v", "mpeg4", "-q:v", "3"},
}

// WriteRecapVideo writes the Recap slides as an MP4 at path, with ffmpeg.
// Frames are streamed to it as they're drawn, since a full HD video's
// worth of them would take gigabytes.
func WriteRecapVideo(path string, r Recap) error {
	useShareStyle()
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return ErrNoFFmpeg
	}
	n, frame, err := recapFrames(r, videoSize, gifSlideCols, videoSlideFrames, videoRevealFrames)
	if err != nil {
		return err
	}

	// Written next to path and moved into place, like the images
	tmp := filepath.Join(filepath.Dir(path), ".shellrecap-video-"+filepath.Base(path))
	defer os.Remove(tmp)
	var failures []string
	for _, encoder := range videoEncoders {
		if err := encode(ffmpeg, videoArgs(tmp, encoder), n, frame); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", encoder[1], err))
			continue
		}
		if err := os.Chmod(tmp, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, path)
	}
	return fmt.Errorf("ffmpeg couldn't write the video: %s", strings.Join(failures, "; "))
}

// encode runs ffmpeg and feeds it n frames
func encode(ffmpeg string, args []string, n int, frame func(int) *image.RGBA) error {
	cmd := exec.Command(ffmpeg, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	var writeErr error
	for i := 0; i < n && writeErr == nil; i++ {
		// A failed write means ffmpeg gave up, and says why when it exits
		_, writeErr = stdin.Write(frame(i).Pix)
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(stderr.String()))
	}
	return writeErr
}
