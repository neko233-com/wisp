package formats

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// wavTone writes a 0.5 s mono 16-bit wav without pulling the audio package in:
// the exporter only cares that ffmpeg reads a real file.
func wavTone(t *testing.T, path string) {
	t.Helper()
	const sr = 44100
	const n = sr / 2
	data := make([]byte, n*2)
	for i := 0; i < n; i++ {
		v := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/sr))
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(36+len(data)))
	buf.WriteString("WAVEfmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint32(sr))
	binary.Write(&buf, binary.LittleEndian, uint32(sr*2))
	binary.Write(&buf, binary.LittleEndian, uint16(2))
	binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestToMP3(t *testing.T) {
	if FFmpeg() == "" {
		t.Skip("no ffmpeg on this machine: mp3 export is optional by design")
	}
	dir := t.TempDir()
	wav := filepath.Join(dir, "tone.wav")
	mp3 := filepath.Join(dir, "tone.mp3")
	wavTone(t, wav)
	if err := ToMP3(wav, mp3); err != nil {
		t.Fatalf("transcode: %v", err)
	}
	st, err := os.Stat(mp3)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() < 1000 {
		t.Fatalf("mp3 is too small to be audio: %d bytes", st.Size())
	}
	head := make([]byte, 3)
	f, _ := os.Open(mp3)
	defer f.Close()
	f.Read(head)
	if !bytes.Equal(head, []byte("ID3")) && head[0] != 0xFF {
		t.Fatalf("not an mp3 header: %x", head)
	}
}

func TestMissingFFmpegNamesItself(t *testing.T) {
	if FFmpeg() != "" {
		t.Skip("ffmpeg is installed here")
	}
	err := ToMP3("in.wav", "out.mp3")
	if err != ErrNoFFmpeg {
		t.Fatalf("err = %v, want ErrNoFFmpeg", err)
	}
}
