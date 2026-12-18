package engine

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var errInjected = errors.New("injected failure")

// failingWriter writes the first limit bytes to the file, then fails, like
// a disk that fills up halfway. The file is a named field, not embedded:
// an embedded *os.File would expose ReadFrom and let io.Copy bypass Write.
type failingWriter struct {
	f     *os.File
	limit int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if len(p) > w.limit {
		n, _ := w.f.Write(p[:w.limit])
		w.limit -= n
		return n, errInjected
	}
	n, err := w.f.Write(p)
	w.limit -= n
	return n, err
}

func (w *failingWriter) Close() error { return w.f.Close() }

// failingCloser writes normally but fails to close, like a delayed write
// error on a network file system.
type failingCloser struct{ f *os.File }

func (w failingCloser) Write(p []byte) (int, error) { return w.f.Write(p) }

func (w failingCloser) Close() error {
	w.f.Close()
	return errInjected
}

// failingReader yields part of the source, then fails.
type failingReader struct{ r io.Reader }

func (f failingReader) Read(p []byte) (int, error) {
	n, _ := f.r.Read(p[:min(len(p), 4)])
	return n, errInjected
}

func copyRoots(t *testing.T, content string) (roots, string) {
	t.Helper()
	main, wt := t.TempDir(), t.TempDir()
	write(t, filepath.Join(main, ".env"), content)
	mainRoot, err := os.OpenRoot(main)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mainRoot.Close() })
	wtRoot, err := os.OpenRoot(wt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wtRoot.Close() })
	return roots{wt: wtRoot, main: mainRoot}, wt
}

func copyFile(t *testing.T, r roots, name string) (int, error) {
	t.Helper()
	info, err := r.main.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return copyEntry(r, name, info)
}

// A copy that fails halfway must not leave a truncated file, which every
// later sync would skip: the next copy must write the whole file.
func TestFailedCopyLeavesNoPartialFile(t *testing.T) {
	const content = "PORT=3000\nSECRET=0123456789abcdef\n"
	cases := map[string]struct {
		out func(*os.File) io.WriteCloser
		in  func(io.Reader) io.Reader
	}{
		"write fails": {
			out: func(f *os.File) io.WriteCloser { return &failingWriter{f: f, limit: 5} },
			in:  func(r io.Reader) io.Reader { return r },
		},
		"read fails": {
			out: func(f *os.File) io.WriteCloser { return f },
			in:  func(r io.Reader) io.Reader { return failingReader{r} },
		},
		"close fails": {
			out: func(f *os.File) io.WriteCloser { return failingCloser{f} },
			in:  func(r io.Reader) io.Reader { return r },
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r, wt := copyRoots(t, content)
			out, err := r.wt.OpenFile(".env", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			err = fill(r.wt, ".env", tc.out(out), tc.in(strings.NewReader(content)))
			if !errors.Is(err, errInjected) {
				t.Fatalf("fill error = %v, want %v", err, errInjected)
			}
			if exists(filepath.Join(wt, ".env")) {
				t.Fatal("partial file left after a failed copy")
			}

			n, err := copyFile(t, r, ".env")
			if err != nil || n != 1 {
				t.Fatalf("second copy = %d, %v; want 1, nil", n, err)
			}
			if got := read(t, filepath.Join(wt, ".env")); got != content {
				t.Fatalf("copied content = %q, want %q", got, content)
			}
		})
	}
}

// A file already at the destination is neither changed nor removed.
func TestCopyKeepsExistingFile(t *testing.T) {
	r, wt := copyRoots(t, "PORT=3000\n")
	dst := filepath.Join(wt, ".env")
	write(t, dst, "PORT=4000\n")
	n, err := copyFile(t, r, ".env")
	if err != nil || n != 0 {
		t.Fatalf("copy = %d, %v; want 0, nil", n, err)
	}
	if got := read(t, dst); got != "PORT=4000\n" {
		t.Fatalf("existing file changed: %q", got)
	}
}
