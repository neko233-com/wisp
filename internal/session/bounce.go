package session

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/model"
)

// bounceDir keeps renders next to a saved project, and in the app data folder
// for an unsaved one, so a bounce never lands in whatever directory the process
// happened to start in.
func (s *Session) bounceDir() string {
	if s.path != "" {
		return filepath.Join(filepath.Dir(s.path), "bounces")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "Wisp", "bounces")
}

// BounceClip freezes a MIDI clip to audio: it renders that one track in
// isolation and replaces the clip with the rendered file. The trade-off is
// deliberate - the notes are gone from the project and the undo entry is the
// only way back - so the name carries "(bounce)".
func (s *Session) BounceClip(trackID, clipID string) (*model.Clip, error) {
	s.execMu.Lock()
	defer s.execMu.Unlock()

	t, err := s.trackOf(trackID)
	if err != nil {
		return nil, err
	}
	idx := -1
	var src *model.Clip
	for i, c := range t.Clips {
		if c.ID == clipID {
			idx, src = i, c
			break
		}
	}
	if src == nil {
		return nil, fmt.Errorf("unknown clip %q", clipID)
	}
	if src.Kind == model.ClipAudio {
		return nil, fmt.Errorf("%s is already audio", src.Name)
	}

	snap := s.snapshotLocked()
	if snap == nil {
		return nil, fmt.Errorf("no project to bounce")
	}
	// Isolation: everything else muted, no solo, and the target lifted off its
	// parent bus so the bus's own processing cannot colour the freeze.
	for _, tr := range snap.Tracks {
		tr.Solo = false
		if tr.ID != trackID {
			tr.Mute = true
		}
	}
	if st := snap.Track(trackID); st != nil {
		st.Mute = false
		st.ParentID = ""
		st.Sends = nil
	}

	dir := s.bounceDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("bounce dir: %w", err)
	}
	path := filepath.Join(dir, clipID+".wav")
	if _, err := audio.RenderOffline(snap, s.reg, src.Start, src.End(), path); err != nil {
		return nil, fmt.Errorf("bounce %s: %w", src.Name, err)
	}
	ref, err := statAudio(path)
	if err != nil {
		return nil, fmt.Errorf("bounce read back: %w", err)
	}

	frozen := &model.Clip{
		ID:     model.NewID("clp"),
		Name:   src.Name + " (bounce)",
		Kind:   model.ClipAudio,
		Start:  src.Start,
		Length: src.Length,
		Gain:   1,
		Color:  src.Color,
		Audio:  ref,
	}
	s.PushUndo()
	t.Clips = append(t.Clips[:idx], t.Clips[idx+1:]...)
	t.Clips = append(t.Clips, frozen)
	s.Touch()
	s.Logf("agent", "Bounced %s → %s", src.Name, ref.Name)
	return frozen, nil
}
