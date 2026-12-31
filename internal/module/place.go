package module

// Putting the files of a module in their place. This runs as root and the files
// come from a folder that may belong to anybody: each is first copied into the
// new folder, checked there and only then opened.

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	parcel     = ".paket" // the copy that is being checked
	maxEntries = 20000
)

func packed(name string) bool {
	return strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tar.bz2")
}

// Place fills the empty folder to with the files of a module from the folder
// from. After an error the content of to is worthless.
func (m Manifest) Place(from, to string) error {
	root, err := os.OpenRoot(to) // nothing below can leave it, whatever a name says
	if err != nil {
		return err
	}
	defer root.Close()
	p := placer{root: root, left: m.DiskMiB << 20}
	for _, f := range m.Files {
		if err := p.fetch(filepath.Join(from, f.Name), f); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		if f.Unpack {
			err = p.unpack(f)
		} else {
			err = p.move(f)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if m.Service.Program == "" { // the role looks for its programs when it is tried
		return nil
	}
	info, err := root.Lstat(m.Service.Program)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("das Programm %s ist nicht im Paket", m.Service.Program)
	}
	return root.Chmod(m.Service.Program, 0o755)
}

type placer struct {
	root    *os.Root
	left    int64 // bytes that may still be written
	entries int
}

// fetch copies exactly the expected bytes and compares the checksum.
func (p *placer) fetch(source string, f File) error {
	// A pipe or a device must not hold it up.
	in, err := os.OpenFile(source, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() != f.Bytes {
		return errors.New("die Datei hat nicht die erwartete Größe")
	}
	out, err := p.root.OpenFile(parcel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(in, f.Bytes+1))
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n != f.Bytes || hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return errors.New("die Prüfsumme stimmt nicht, die Datei ist beschädigt oder verändert")
	}
	return nil
}

func (p *placer) move(f File) error {
	if p.left -= f.Bytes; p.left < 0 {
		return errTooBig
	}
	if err := p.folder(path.Dir(f.Into)); err != nil {
		return err
	}
	if _, err := p.root.Lstat(f.Into); !errors.Is(err, fs.ErrNotExist) {
		return errTwice
	}
	return errors.Join(p.root.Chmod(parcel, 0o644), p.root.Rename(parcel, f.Into))
}

var (
	errTooBig = errors.New("das Paket ist größer als angegeben")
	errTwice  = errors.New("eine Datei ist doppelt")
)

func (p *placer) folder(name string) error {
	if err := p.root.MkdirAll(name, 0o755); err != nil {
		return err
	}
	for ; name != "."; name = path.Dir(name) { // whatever the umask says
		if err := p.root.Chmod(name, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// link is one inside of an archive, to a file in the same folder.
type link struct{ name, to string }

// unpack only takes normal files and folders, and links to a neighbour: libraries
// come with one for each short form of their version. All other links and devices
// are refused.
func (p *placer) unpack(f File) error {
	in, err := p.root.Open(parcel)
	if err != nil {
		return err
	}
	defer in.Close()
	var plain io.Reader = bzip2.NewReader(in)
	if strings.HasSuffix(f.Name, ".gz") {
		if plain, err = gzip.NewReader(in); err != nil {
			return err
		}
	}
	if err := p.folder(f.Into); err != nil {
		return err
	}
	r, links := tar.NewReader(plain), []link{}
	for {
		h, err := r.Next()
		if err == io.EOF {
			return errors.Join(p.join(links), p.root.Remove(parcel))
		}
		if err != nil {
			return err
		}
		if p.entries++; p.entries > maxEntries {
			return errTooBig
		}
		if !filepath.IsLocal(h.Name) {
			return fmt.Errorf("%q führt aus dem Ordner heraus", h.Name)
		}
		name := path.Join(f.Into, h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = p.folder(name)
		case tar.TypeReg:
			err = p.write(name, h, r)
		case tar.TypeSymlink:
			if !goodFile.MatchString(h.Linkname) {
				err = fmt.Errorf("%q verweist auf einen anderen Ordner", h.Name)
			}
			links = append(links, link{name, path.Join(path.Dir(name), h.Linkname)})
		case tar.TypeXGlobalHeader: // only remarks about the archive
		default:
			err = fmt.Errorf("%q ist keine normale Datei", h.Name)
		}
		if err != nil {
			return err
		}
	}
}

// join makes the links at the end, so that nothing is ever written through one.
// Each has to lead to a normal file, also over another link.
func (p *placer) join(links []link) error {
	for _, l := range links {
		if err := p.folder(path.Dir(l.name)); err != nil {
			return err
		}
		if err := p.root.Symlink(path.Base(l.to), l.name); errors.Is(err, fs.ErrExist) {
			return errTwice
		} else if err != nil {
			return err
		}
	}
	for _, l := range links {
		if info, err := p.root.Stat(l.name); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%q verweist auf nichts", l.name)
		}
	}
	return nil
}

func (p *placer) write(name string, h *tar.Header, r io.Reader) error {
	if p.left -= h.Size; h.Size < 0 || p.left < 0 {
		return errTooBig
	}
	if err := p.folder(path.Dir(name)); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if h.Mode&0o111 != 0 {
		mode = 0o755
	}
	out, err := p.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if errors.Is(err, fs.ErrExist) {
		return errTwice
	}
	if err != nil {
		return err
	}
	_, err = io.CopyN(out, r, h.Size)
	return errors.Join(err, out.Chmod(mode), out.Sync(), out.Close())
}
