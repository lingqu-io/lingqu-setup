package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// registry is a stand-in for the mirror. Tests spoil what it serves.
type registry struct {
	Mirror
	key       *ecdsa.PrivateKey
	manifests map[string]map[string]any
	archives  map[string][]byte
	hang      bool
}

func newRegistry(t *testing.T) *registry {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	r := &registry{key: key, manifests: map[string]map[string]any{}, archives: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if m, ok := r.manifests[req.URL.Path]; ok {
			_ = json.NewEncoder(w).Encode(m)
		} else if data, ok := r.archives[req.URL.Path]; ok {
			if r.hang {
				w.Header().Set("Content-Length", "1000000")
				_, _ = w.Write(data[:1])
				w.(http.Flusher).Flush()
				<-req.Context().Done()
				return
			}
			_, _ = w.Write(data)
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	r.Mirror = Mirror{Registry: srv.URL, Keys: map[string]string{"SHA256:test": base64.StdEncoding.EncodeToString(der)}, HTTP: srv.Client()}
	return r
}

// publish adds a signed package with these files and returns its manifest.
func (r *registry) publish(t *testing.T, name, version string, files map[string]string) map[string]any {
	t.Helper()
	var data bytes.Buffer
	zip := gzip.NewWriter(&data)
	out := tar.NewWriter(zip)
	for path, text := range files {
		if err := out.WriteHeader(&tar.Header{Name: path, Mode: 0o755, Size: int64(len(text)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = out.Write([]byte(text))
	}
	_, _ = out.Close(), zip.Close()
	sum := sha512.Sum512(data.Bytes())
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	signed := sha256.Sum256([]byte(name + "@" + version + ":" + integrity))
	sig, err := ecdsa.SignASN1(rand.Reader, r.key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	path := "/" + name + "/-/" + version + ".tgz"
	r.archives[path] = data.Bytes()
	m := map[string]any{"name": name, "version": version, "dist": map[string]any{
		"tarball": r.Registry + path, "integrity": integrity,
		"signatures": []any{map[string]any{"keyid": "SHA256:test", "sig": base64.StdEncoding.EncodeToString(sig)}},
	}}
	r.manifests["/"+name+"/"+version] = m
	return m
}

func thisMachine(t *testing.T) System {
	home := t.TempDir()
	return System{OS: runtime.GOOS, Arch: runtime.GOARCH, Home: home, Env: func(name string) string {
		return map[string]string{"LOCALAPPDATA": filepath.Join(home, "AppData", "Local")}[name]
	}}
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// publishClaude offers Claude Code 2.1.0 for this machine.
func (r *registry) publishClaude(t *testing.T, s System) (path string, m map[string]any) {
	t.Helper()
	r.manifests["/@anthropic-ai/claude-code/latest"] = map[string]any{"name": "@anthropic-ai/claude-code", "version": "2.1.0"}
	name, version := ClaudeCode.npm.build(s, "2.1.0")
	return "/" + name + "/" + version, r.publish(t, name, version, map[string]string{"package/" + exe("claude"): "the program", "package/README.md": "text"})
}

func TestClaudeCodeFromTheMirror(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	s, r := thisMachine(t), newRegistry(t)
	r.publishClaude(t, s)
	var done, total int64
	if err := r.Install(t.Context(), &ClaudeCode, s, func(d, all int64) { done, total = d, all }); err != nil {
		t.Fatal(err)
	}
	path, found := ClaudeCode.Find(s)
	if data, err := os.ReadFile(path); !found || err != nil || string(data) != "the program" {
		t.Errorf("found %v at %q: %q, %v", found, path, data, err)
	}
	if done == 0 || done != total {
		t.Errorf("progress ended at %d of %d", done, total)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(ClaudeCode.npm.folder(s), ".lingqu-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestCodexFromTheMirror(t *testing.T) {
	if runtime.GOOS == "windows" && os.Getenv("CI") == "" {
		t.Skip("adds a folder to the user's PATH")
	}
	t.Setenv("PATH", t.TempDir())
	s, r := thisMachine(t), newRegistry(t)
	name, _ := Codex.npm.build(s, "")
	for _, version := range []string{"0.180.0", "0.181.0"} { // the second time over the first
		r.manifests["/@openai/codex/latest"] = map[string]any{"name": name, "version": version}
		_, build := Codex.npm.build(s, version)
		r.publish(t, name, build, map[string]string{
			"package/vendor/some-target/codex-package.json":                 "{}",
			"package/vendor/some-target/bin/" + exe("codex"):                "codex " + version,
			"package/vendor/some-target/codex-path/" + exe("rg"):            "rg",
			"package/vendor/some-target/bin/" + exe("codex-code-mode-host"): "host",
		})
		if err := r.Install(t.Context(), &Codex, s, func(int64, int64) {}); err != nil {
			t.Fatal(err)
		}
		path, found := Codex.Find(s)
		if data, err := os.ReadFile(path); !found || err != nil || string(data) != "codex "+version {
			t.Errorf("found %v at %q: %q, %v", found, path, data, err)
		}
		// The program looks for its companions next to its real location.
		real, err := filepath.EvalSymlinks(path)
		folder := filepath.Dir(real)
		if runtime.GOOS == "windows" { // EvalSymlinks does not follow junctions
			folder, err = os.Readlink(filepath.Dir(path))
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(folder, "..", "codex-path", exe("rg"))); err != nil {
			t.Error(err)
		}
	}
}

func TestNothingUnverifiedIsInstalled(t *testing.T) {
	old := stall
	stall = 200 * time.Millisecond
	defer func() { stall = old }()
	dist := func(m map[string]any) map[string]any { return m["dist"].(map[string]any) }
	for name, spoil := range map[string]func(r *registry, path string, m map[string]any){
		"changed archive": func(r *registry, _ string, _ map[string]any) {
			for path := range r.archives {
				r.archives[path] = append(r.archives[path], 0)
			}
		},
		"changed checksum": func(_ *registry, _ string, m map[string]any) {
			sum := sha512.Sum512(nil)
			dist(m)["integrity"] = "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
		},
		"weaker checksum": func(_ *registry, _ string, m map[string]any) { dist(m)["integrity"] = "sha1-AAAA" },
		"no signature":    func(_ *registry, _ string, m map[string]any) { delete(dist(m), "signatures") },
		"unknown key": func(_ *registry, _ string, m map[string]any) {
			dist(m)["signatures"].([]any)[0].(map[string]any)["keyid"] = "SHA256:other"
		},
		"another version": func(r *registry, path string, _ map[string]any) {
			r.manifests[path] = r.publish(t, "@anthropic-ai/claude-code-other", "1.0.0", nil)
		},
		"another server": func(_ *registry, _ string, m map[string]any) { dist(m)["tarball"] = "https://mirror.example/x.tgz" },
		"file outside": func(r *registry, path string, _ map[string]any) {
			parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
			r.manifests[path] = r.publish(t, parts[0]+"/"+parts[1], parts[2], map[string]string{"package/../../../../escaped": "x"})
		},
		"stalled": func(r *registry, _ string, _ map[string]any) { r.hang = true },
		"missing": func(r *registry, path string, _ map[string]any) { delete(r.manifests, path) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			s, r := thisMachine(t), newRegistry(t)
			path, m := r.publishClaude(t, s)
			spoil(r, path, m)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if err := r.Install(ctx, &ClaudeCode, s, func(int64, int64) {}); err == nil {
				t.Error("installed anyway")
			} else if ctx.Err() != nil {
				t.Error("did not give up in time")
			}
			var left []string
			_ = filepath.WalkDir(s.Home, func(path string, d os.DirEntry, _ error) error {
				if d != nil && !d.IsDir() {
					left = append(left, path)
				}
				return nil
			})
			if len(left) > 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

// What the user reads names the package, not the mirror.
func TestExplainNamesNoMirror(t *testing.T) {
	_, host, _ := strings.Cut(ChinaMirror.Registry, "://")
	for in, want := range map[string]string{
		ChinaMirror.Registry + "/@openai/codex/latest: HTTP 502":                                               "@openai/codex/latest: HTTP 502",
		`Get "` + ChinaMirror.Registry + `/@openai/codex/latest": dial tcp: lookup ` + host + `: no such host`: `Get "@openai/codex/latest": dial tcp: lookup npm: no such host`,
	} {
		if got := ChinaMirror.Explain(errors.New(in)); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
