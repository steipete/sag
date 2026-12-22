package cmd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type recordingOptions struct {
	createMode  os.FileMode // Zero keeps the private ACL used by previously staged recordings.
	regularOnly bool        // WebSocket and timed downloads require a regular path.
}

type stagedAudio struct {
	*os.File
	path        string
	previous    os.FileInfo
	destination *os.File
	createMode  os.FileMode
}

func stdoutPath(path string) bool {
	return path == "/dev/stdout" || path == "/dev/fd/1" || path == "/proc/self/fd/1"
}

// For ordinary symlinks, stage beside the target without replacing the link.
func recordingTarget(path string, allowNewTarget bool) (string, error) {
	for {
		info, err := os.Stat(path)
		if err == nil {
			if info.Mode()&(os.ModeNamedPipe|os.ModeDevice) != 0 {
				return "", nil
			}
			return filepath.EvalSymlinks(path)
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		// os.Create followed dangling links for HTTP and buffered output.
		target, err := os.Readlink(path)
		if os.IsNotExist(err) || !allowNewTarget {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		path = target
	}
}

// A pipe or device can be replaced while waiting for the response. Recheck
// the open descriptor before sending any bytes to a direct sink.
func openDirectAudio(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().IsRegular() {
		err = errors.New("output changed during synthesis")
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// A nil stage means that the sink should receive the response directly.
func stageAudioOutput(path string, opts recordingOptions) (*stagedAudio, error) {
	if !opts.regularOnly && stdoutPath(path) {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if !opts.regularOnly {
		target, err := recordingTarget(path, opts.createMode != 0)
		if err != nil || target == "" {
			return nil, err
		}
		path = target
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	dir := filepath.Dir(path)
	s := &stagedAudio{path: path, previous: info, createMode: opts.createMode}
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

func (s *stagedAudio) finish(ctx context.Context, err error) error {
	if err == nil {
		err = s.Sync()
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if s.destination != nil {
			err = errors.Join(err, s.destination.Close())
		}
		info, statErr := s.Stat()
		err = errors.Join(err, s.Close())
		if removeErr := os.Remove(s.Name()); removeErr != nil {
			return errors.Join(err, removeErr)
		}
		if statErr == nil && info.Size() > 0 {
			return fmt.Errorf("%w (discarded incomplete audio)", err)
		}
		return err
	}
	var backup *os.File
	if s.destination == nil {
		if s.createMode == 0 {
			s.destination, err = createPrivateFile(s.path)
		} else {
			s.destination, err = os.OpenFile(s.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, s.createMode)
		}
	} else {
		backup, err = s.backupRecording()
	}
	if s.destination != nil {
		if err == nil {
			err = s.copyRecording(ctx, backup)
		}
		err = s.closeDestination(err)
	}
	if backup != nil {
		err = errors.Join(err, backup.Close())
	}
	err = errors.Join(err, s.Close())
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		err = fmt.Errorf("save failed, generated audio retained at %q: %w", s.Name(), err)
		if backup != nil {
			err = fmt.Errorf("previous recording retained at %q: %w", backup.Name(), err)
		}
		return err
	}
	if backup != nil {
		err = os.Remove(backup.Name())
	}
	return errors.Join(err, os.Remove(s.Name()))
}

func (s *stagedAudio) closeDestination(err error) error {
	if err == nil || s.previous != nil {
		return errors.Join(err, s.destination.Close())
	}
	// Discard a partial new destination only if it is still ours.
	created, statErr := s.destination.Stat()
	err = errors.Join(err, statErr, s.destination.Close())
	current, lookupErr := os.Lstat(s.path)
	if statErr == nil && lookupErr == nil && os.SameFile(created, current) {
		return errors.Join(err, os.Remove(s.path))
	}
	return errors.Join(err, lookupErr)
}

// Keep the destination inode and ACL, and retain both versions if an in-place
// write fails. The backup must be durable before touching the original.
func (s *stagedAudio) backupRecording() (*os.File, error) {
	if err := s.unchanged(); err != nil {
		return nil, err
	}
	f, err := createPrivateFile(filepath.Join(filepath.Dir(s.path), ".sag-"+rand.Text()+".previous"))
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(f, io.NewSectionReader(s.destination, 0, s.previous.Size()))
	if err == nil && n != s.previous.Size() {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(f.Name()))
	}
	return f, nil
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

func (s *stagedAudio) copyRecording(ctx context.Context, backup *os.File) error {
	if err := s.unchanged(); err != nil {
		return err
	}
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return replaceRecording(ctx, s.destination, s.File, backup)
}

type recordingWriter interface {
	io.WriteSeeker
	Truncate(int64) error
	Sync() error
}

func replaceRecording(ctx context.Context, dst recordingWriter, audio io.Reader, backup *os.File) error {
	// Syncing the staged file and backing up the original can both take time.
	if err := ctx.Err(); err != nil {
		return err
	}
	n, err := io.Copy(dst, audio)
	if err == nil {
		err = dst.Truncate(n)
	}
	if err == nil {
		err = dst.Sync()
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil || backup == nil {
		return err
	}
	// A full disk can stop the final copy after it overwrote the old prefix.
	// Restore from the open backup and keep both recovery files even on success.
	if restoreErr := restoreRecording(dst, backup); restoreErr != nil {
		return errors.Join(err, fmt.Errorf("restore previous recording: %w", restoreErr))
	}
	return err
}

func restoreRecording(dst recordingWriter, backup *os.File) error {
	size, err := backup.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	if _, err := dst.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.CopyN(dst, io.NewSectionReader(backup, 0, size), size); err != nil {
		return err
	}
	return dst.Sync()
}
