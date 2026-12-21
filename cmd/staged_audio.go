package cmd

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// A WebSocket producer may still be reading the output path through a pipe.
// Timed downloads can also fail validation after writing the first audio bytes.
type stagedAudio struct {
	*os.File
	path        string
	previous    os.FileInfo
	destination *os.File
}

func stageAudioOutput(path string) (*stagedAudio, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	s := &stagedAudio{path: path, previous: info}
	if info != nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("staged output must be a regular file")
		}
		if info.Mode().Perm()&0222 == 0 {
			return nil, errors.New("staged output is read-only")
		}
		s.destination, err = os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
	}
	s.File, err = createPrivateFile(filepath.Join(dir, ".sag-"+rand.Text()+".audio"))
	if err != nil {
		if s.destination != nil {
			_ = s.destination.Close()
		}
		return nil, err
	}
	return s, nil
}

func (s *stagedAudio) finish(err error) error {
	if err == nil {
		err = s.Sync()
	}
	if err != nil {
		if s.destination != nil {
			err = errors.Join(err, s.destination.Close())
		}
		return errors.Join(err, s.Close(), os.Remove(s.Name()))
	}
	var backup string
	if s.destination == nil {
		s.destination, err = createPrivateFile(s.path)
	} else {
		backup, err = s.backupRecording()
	}
	if s.destination != nil {
		if err == nil {
			err = s.copyRecording()
		}
		err = errors.Join(err, s.destination.Close())
	}
	err = errors.Join(err, s.Close())
	if err != nil {
		err = fmt.Errorf("save failed, generated audio retained at %q: %w", s.Name(), err)
		if backup != "" {
			err = fmt.Errorf("previous recording retained at %q: %w", backup, err)
		}
		return err
	}
	if backup != "" {
		err = os.Remove(backup)
	}
	return errors.Join(err, os.Remove(s.Name()))
}

// Keep the destination inode and ACL, and retain both versions if an in-place
// write fails. The backup must be durable before touching the original.
func (s *stagedAudio) backupRecording() (string, error) {
	if err := s.unchanged(); err != nil {
		return "", err
	}
	f, err := createPrivateFile(filepath.Join(filepath.Dir(s.path), ".sag-"+rand.Text()+".previous"))
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.NewSectionReader(s.destination, 0, s.previous.Size()))
	if err == nil && n != s.previous.Size() {
		err = io.ErrUnexpectedEOF
	}
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return "", errors.Join(err, os.Remove(f.Name()))
	}
	return f.Name(), nil
}

func (s *stagedAudio) unchanged() error {
	if s.previous != nil {
		current, err := os.Lstat(s.path)
		if err != nil {
			return err
		}
		target, err := s.destination.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(target, current) || !os.SameFile(s.previous, current) || current.Mode() != s.previous.Mode() ||
			current.Size() != s.previous.Size() || !current.ModTime().Equal(s.previous.ModTime()) {
			return errors.New("output changed during synthesis")
		}
	}
	return nil
}

func (s *stagedAudio) copyRecording() error {
	if err := s.unchanged(); err != nil {
		return err
	}
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		return err
	}
	n, err := io.Copy(s.destination, s.File)
	if err != nil {
		return err
	}
	if err := s.destination.Truncate(n); err != nil {
		return err
	}
	return s.destination.Sync()
}
