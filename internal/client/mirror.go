package client

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Mirror is a copy of the npm registry. In mainland China the vendors' own
// download servers are out of reach or slow. The vendors publish the same
// programs to npm, and a mirror there passes them on.
//
// The mirror is not trusted: npm signs the name, version and checksum of every
// package, and nothing is installed unless that signature and the checksum hold.
type Mirror struct {
	Registry string
	Keys     map[string]string // npm's public keys by ID
	HTTP     *http.Client
}

// ChinaMirror is the mirror in mainland China, with the key npm signs with, as
// published at https://registry.npmjs.org/-/npm/v1/keys.
var ChinaMirror = Mirror{
	Registry: "https://registry.npmmirror.com",
	Keys: map[string]string{
		"SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEY6Ya7W++7aUPzvMTrezH6Ycx3c+HOKYCcNGybJZSCJq/fd7Qa8uuAKtdIkUQtQiEKERhAmE5lMMJhP8OkDOa2g==",
	},
	HTTP: http.DefaultClient,
}

const (
	maxPackage  = 1 << 30 // compressed
	maxUnpacked = 4 << 30
)

// stall is how long a download may go without receiving anything.
var stall = time.Minute

// npmPackage describes how a client is published to npm.
type npmPackage struct {
	name string
	// build names the package that holds the program for this system.
	build func(s System, version string) (name, buildVersion string)
	// folder is where the program is kept, and where it is unpacked first.
	folder func(System) string
	// place moves the unpacked files to where the vendor's installer puts them.
	place func(s System, version, files string) error
}

// Mirrored reports whether a mirror has the client.
func (c *Client) Mirrored() bool { return c.npm != nil }

// Source is the npm package the client comes from, for showing to the user.
func (m Mirror) Source(c *Client) string { return "npm: " + c.npm.name }

// Explain is the text of an error from Install, with package names in place of
// the mirror's addresses.
func (m Mirror) Explain(err error) string {
	_, host, _ := strings.Cut(m.Registry, "://")
	return strings.NewReplacer(m.Registry+"/", "", host, "npm").Replace(err.Error())
}

// Install downloads the client's latest version, checks it and puts it where
// the vendor's own installer would. progress receives the bytes loaded so far.
func (m Mirror) Install(ctx context.Context, c *Client, s System, progress func(done, total int64)) error {
	var latest manifest
	if err := m.read(ctx, c.npm.name+"/latest", &latest); err != nil {
		return err
	}
	if !plainVersion.MatchString(latest.Version) {
		return fmt.Errorf("%s names no version", c.npm.name)
	}
	name, version := c.npm.build(s, latest.Version)
	var build manifest
	if err := m.read(ctx, name+"/"+version, &build); err != nil {
		return err
	}
	if build.Name != name || build.Version != version {
		return fmt.Errorf("asked for %s@%s, got %s@%s", name, version, build.Name, build.Version)
	}
	sum, err := m.verify(build)
	if err != nil {
		return err
	}

	folder := c.npm.folder(s)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(folder, ".lingqu-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	archive, files := filepath.Join(work, "package.tgz"), filepath.Join(work, "files")
	if err := m.download(ctx, build.Dist.Tarball, archive, sum, progress); err != nil {
		return err
	}
	if err := unpack(archive, files); err != nil {
		return err
	}
	return c.npm.place(s, latest.Version, files)
}

// manifest is what the registry says about one version of a package.
type manifest struct {
	Name, Version string
	Dist          struct {
		Tarball, Integrity string
		Signatures         []struct{ KeyID, Sig string }
	}
}

var plainVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func (m Mirror) read(ctx context.Context, path string, out *manifest) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := m.get(ctx, m.Registry+"/"+path)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}

func (m Mirror) get(ctx context.Context, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := m.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", address, res.StatusCode)
	}
	return res, nil
}

// verify checks npm's signature and returns the checksum it vouches for.
func (m Mirror) verify(p manifest) ([]byte, error) {
	encoded, ok := strings.CutPrefix(p.Dist.Integrity, "sha512-")
	sum, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil || len(sum) != sha512.Size {
		return nil, fmt.Errorf("%s@%s has no usable checksum", p.Name, p.Version)
	}
	signed := sha256.Sum256([]byte(p.Name + "@" + p.Version + ":" + p.Dist.Integrity))
	for _, s := range p.Dist.Signatures {
		der, err := base64.StdEncoding.DecodeString(m.Keys[s.KeyID])
		if err != nil || len(der) == 0 {
			continue
		}
		parsed, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			continue
		}
		key, ok := parsed.(*ecdsa.PublicKey)
		sig, err := base64.StdEncoding.DecodeString(s.Sig)
		if ok && err == nil && ecdsa.VerifyASN1(key, signed[:], sig) {
			return sum, nil
		}
	}
	return nil, fmt.Errorf("%s@%s is not signed by npm; nothing was installed", p.Name, p.Version)
}

var errStalled = errors.New("the download stopped halfway")

func (m Mirror) download(ctx context.Context, address, to string, want []byte, progress func(done, total int64)) error {
	if from, err := url.Parse(address); err != nil || !strings.HasPrefix(address, m.Registry+"/") || from.User != nil {
		return fmt.Errorf("unexpected download address %q", address)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timer := time.AfterFunc(stall, func() { cancel(errStalled) })
	defer timer.Stop()
	explain := func(err error) error {
		if context.Cause(ctx) == errStalled {
			return errStalled
		}
		return err
	}
	res, err := m.get(ctx, address)
	if err != nil {
		return explain(err)
	}
	defer res.Body.Close()
	file, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	sum, done := sha512.New(), int64(0)
	body := readerFunc(func(p []byte) (int, error) {
		n, err := res.Body.Read(p)
		if n > 0 {
			timer.Reset(stall)
			done += int64(n)
			progress(done, res.ContentLength)
		}
		return n, err
	})
	if _, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(body, maxPackage)); err != nil {
		return explain(err)
	}
	if string(sum.Sum(nil)) != string(want) {
		return errors.New("the download does not match its checksum; nothing was installed")
	}
	return file.Close()
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// unpack writes the files of an npm package to dir, without the "package"
// folder they are all in. A package has no links; anything but a plain file is
// left out.
func unpack(archive, dir string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zip, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	left := int64(maxUnpacked)
	for files := tar.NewReader(zip); ; {
		h, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name, ok := strings.CutPrefix(h.Name, "package/")
		if h.Typeflag != tar.TypeReg || !ok {
			continue
		}
		if name = filepath.FromSlash(name); !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected file %q in the package", h.Name)
		}
		if left -= h.Size; left < 0 {
			return errors.New("the package is too large")
		}
		mode := os.FileMode(0o644)
		if h.Mode&0o111 != 0 {
			mode = 0o755
		}
		if err := save(files, filepath.Join(dir, name), mode); err != nil {
			return err
		}
	}
}

func save(from io.Reader, path string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, from)
	return errors.Join(err, out.Close())
}

// npmPlatform is the system as npm packages name it, such as win32-x64.
func npmPlatform(s System) string {
	system, processor := s.OS, s.Arch
	if system == "windows" {
		system = "win32"
	}
	if processor == "amd64" {
		processor = "x64"
	}
	return system + "-" + processor
}
