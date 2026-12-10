package formats

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoFFmpeg is returned by the mp3 exporter when the machine has no ffmpeg.
// Wisp is dependency-free by design, so mp3 is an optional export that names
// the missing piece instead of writing a file that is not an mp3.
var ErrNoFFmpeg = errors.New("mp3 export needs ffmpeg: set WISP_FFMPEG to its path, or put it on PATH")

// FFmpeg locates a usable ffmpeg binary: WISP_FFMPEG, the usual install spots,
// then PATH. The order matches what the packaging scripts look for.
func FFmpeg() string {
	if p := strings.TrimSpace(os.Getenv("WISP_FFMPEG")); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	var candidates []string
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, "Tools", "ffmpeg", "bin", "ffmpeg.exe"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Microsoft", "WinGet", "Links", "ffmpeg.exe"))
	}
	candidates = append(candidates, `C:\ffmpeg\bin\ffmpeg.exe`)
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

// ToMP3 transcodes a rendered wav into mp3. The wav stays the source of truth
// for the mix; mp3 is only ever a delivered copy.
func ToMP3(wavPath, mp3Path string) error {
	ff := FFmpeg()
	if ff == "" {
		return ErrNoFFmpeg
	}
	cmd := exec.Command(ff, "-y", "-loglevel", "error", "-i", wavPath,
		"-vn", "-codec:a", "libmp3lame", "-b:a", "192k", mp3Path)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg transcode: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if st, err := os.Stat(mp3Path); err != nil || st.Size() == 0 {
		return fmt.Errorf("ffmpeg wrote no mp3 to %s", mp3Path)
	}
	return nil
}
