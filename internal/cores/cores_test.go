package cores

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/flint-proxy/flint/internal/update"
)

func TestReleaseFile(t *testing.T) {
	own := Own()
	if v := own.Mihomo[Compat]; own.API < 1 || len(own.Mihomo) != len(Lines()) || !strings.Contains(v, "-flint.") {
		t.Fatalf("release.json = %+v, want a flint release of mihomo and Concord", own)
	}
	// The version of Concord names the revision it is built from: two builds
	// that differ do not look the same.
	b, err := os.ReadFile("lines/concord.json")
	if err != nil {
		t.Fatal(err)
	}
	var pin struct{ Repository, Revision, Version string }
	if err := json.Unmarshal(b, &pin); err != nil || len(pin.Revision) != 40 {
		t.Fatalf("concord.json = %+v, %v", pin, err)
	}
	if want := "v" + pin.Version + "-" + pin.Revision[:8]; own.label(Concord, want) != own.Mihomo[Concord] {
		t.Fatalf("release.json says Concord is %q, concord.json %q: run scripts/cores.sh tidy", own.Mihomo[Concord], want)
	}
}

// A copy built by hand runs a core put beside it; a release never does.
func TestCoreBesideTheApp(t *testing.T) {
	m := newManager(t, newServer(t))
	m.BuiltInPath = filepath.Join(t.TempDir(), "flint-core")
	path := filepath.Join(filepath.Dir(m.BuiltInPath), BesideName(Concord, m.goos))
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if m.beside(Concord) != "" || lineIn(m, Concord).State != "absent" {
		t.Fatal("a release runs an unsigned core beside it")
	}
	m.Release = false
	if err := m.Select(t.Context(), Concord); err != nil {
		t.Fatal(err)
	}
	if m.Path() != path || m.State().Active != Concord {
		t.Fatalf("Path = %s, State = %+v", m.Path(), m.State())
	}
	if dir, line := m.HelperCore(); dir != "" || line != Concord {
		t.Fatalf("HelperCore = %q, %q", dir, line)
	}
	if m.Remove(Concord) == nil {
		t.Fatal("a core that was not downloaded was removed")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if m.Path() != m.BuiltInPath || m.State().Active != Compat {
		t.Fatal("the core that is gone is still the one to run")
	}
}

// A line that is gone is no choice: the core the app carries runs.
func TestChoiceOfALineThatIsGone(t *testing.T) {
	m := newManager(t, newServer(t))
	for _, line := range []string{"full", "mainline"} {
		if err := m.save(line); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(m.Dir, "1.4", line), 0o700); err != nil {
			t.Fatal(err)
		}
		if m.Selected() != BuiltIn || m.Path() != m.BuiltInPath {
			t.Fatalf("%s: Selected = %s, Path = %s", line, m.Selected(), m.Path())
		}
	}
	m.clean()
	if _, err := os.Stat(filepath.Join(m.Dir, "1.4")); !os.IsNotExist(err) {
		t.Fatal("the cores of the lines that are gone are still there")
	}
}

func TestNames(t *testing.T) {
	for s, want := range map[string]bool{"1.0": true, "1.12": true, "0.1": false, "1": false, "1.2.3": false, "1.02": false, "1.-2": false, "+1.2": false, "": false} {
		if _, ok := parseID(s); ok != want {
			t.Errorf("parseID(%q) = %v", s, ok)
		}
	}
	id := ID{API: 1, Serial: 4}
	name := Asset(id, Concord, "v1.19.36-full.2", "darwin", "arm64")
	if name != "Flint-core-1.4-concord-v1.19.36-full.2-macos-arm64.gz" {
		t.Fatalf("Asset = %s", name)
	}
	sums := []byte("aa  Flint-1.2.3-core-full-macos-arm64.gz\nbb  " + name + "\n")
	f, err := findFile(sums, Concord, "darwin", "arm64")
	if err != nil || f.id != id || f.mihomo != "v1.19.36-full.2" || f.name != name {
		t.Fatalf("findFile = %+v, %v", f, err)
	}
	for _, c := range [][3]string{{Compat, "darwin", "arm64"}, {Concord, "linux", "arm64"}} {
		if f, err := findFile(sums, c[0], c[1], c[2]); err == nil {
			t.Errorf("findFile(%v) = %+v", c, f)
		}
	}
}

func TestLabel(t *testing.T) {
	r := Release{Mihomo: map[string]string{Compat: "v1.19.36-compat.2-r5", Concord: "v1.19.36-full.2"}}
	for _, c := range [][3]string{
		{Compat, "v1.19.36-compat.2", "v1.19.36-compat.2-r5"},
		{Compat, "v1.19.36-compat.20", "v1.19.36-compat.20"},
		{Concord, "v1.19.36-full.2", "v1.19.36-full.2"},
	} {
		if got := r.label(c[0], c[1]); got != c[2] {
			t.Errorf("label(%s, %s) = %s, want %s", c[0], c[1], got, c[2])
		}
	}
}

func TestTakes(t *testing.T) {
	own := Release{ID: ID{API: 2, Serial: 5}}
	for id, want := range map[ID]bool{{2, 5}: true, {2, 9}: true, {2, 4}: false, {1, 9}: false, {3, 9}: false} {
		if own.takes(id) != want {
			t.Errorf("takes(%v) = %v", id, !want)
		}
	}
}

// testServer serves core releases signed with keys of its own.
type testServer struct {
	keys  update.Keys
	priv  ed25519.PrivateKey
	pq    *mldsa.PrivateKey
	url   string
	files map[string][]byte // by "<id>/<name>"
	pre   map[string]bool
}

func newServer(t *testing.T) *testServer {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	s := &testServer{keys: update.Keys{Ed25519: pub, MLDSA65: pq.PublicKey()}, priv: priv, pq: pq, files: map[string][]byte{}, pre: map[string]bool{}}
	repo := "/repos/" + update.Repo
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if prefix, ok := strings.CutPrefix(req.URL.Path, repo+"/git/matching-refs/tags/core-"); ok {
			refs := []map[string]string{}
			for id := range s.pre {
				if strings.HasPrefix(id, prefix) {
					refs = append(refs, map[string]string{"ref": "refs/tags/core-" + id})
				}
			}
			json.NewEncoder(w).Encode(refs)
			return
		}
		if id, ok := strings.CutPrefix(req.URL.Path, repo+"/releases/tags/core-"); ok {
			assets := []map[string]any{}
			for n, b := range s.files {
				if name, ok := strings.CutPrefix(n, id+"/"); ok {
					assets = append(assets, map[string]any{"name": name, "browser_download_url": s.url + "/files/" + n, "size": len(b)})
				}
			}
			if len(assets) == 0 {
				http.NotFound(w, req)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"assets": assets, "prerelease": s.pre[id]})
			return
		}
		if b, ok := s.files[strings.TrimPrefix(req.URL.Path, "/files/")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, req)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// add publishes a release with the given cores; says is what each program
// says of itself, its name in the release comes from line and mihomo.
func (s *testServer) add(t *testing.T, id ID, sign bool, cores ...Info) {
	t.Helper()
	sums := ""
	for _, info := range cores {
		var packed bytes.Buffer
		zw := gzip.NewWriter(&packed)
		zw.Write([]byte(script(info)))
		zw.Close()
		name := Asset(id, info.Line, info.Mihomo, runtime.GOOS, runtime.GOARCH)
		sum := sha256.Sum256(packed.Bytes())
		sums += hex.EncodeToString(sum[:]) + "  " + name + "\n"
		s.files[id.String()+"/"+name] = packed.Bytes()
	}
	s.pre[id.String()] = false
	s.files[id.String()+"/"+sumsName] = []byte(sums)
	if sign {
		pqSig, err := s.pq.Sign(nil, []byte(sums), nil)
		if err != nil {
			t.Fatal(err)
		}
		s.files[id.String()+"/"+sigName] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(s.priv, []byte(sums))))
		s.files[id.String()+"/"+pqSigName] = []byte(base64.StdEncoding.EncodeToString(pqSig))
	}
}

func core(id ID, line, mihomo string) Info {
	return Info{Build: "core-" + id.String(), API: id.API, Serial: id.Serial, Line: line, Mihomo: mihomo}
}

func script(info Info) string {
	b, _ := json.Marshal(info)
	return "#!/bin/sh\necho '" + string(b) + "'\n"
}

// newManager is the manager of an app built at serial 3 of API 1.
func newManager(t *testing.T, s *testServer) *Manager {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the test core is a shell script")
	}
	dir := t.TempDir()
	builtIn := filepath.Join(dir, "builtin-core")
	if err := os.WriteFile(builtIn, []byte(script(core(ID{1, 3}, Compat, "v3-compat.1"))), 0o700); err != nil {
		t.Fatal(err)
	}
	own := Release{ID: ID{1, 3}, Mihomo: map[string]string{Compat: "v3-compat.1", Concord: "v3-second.1"}}
	m := &Manager{Dir: filepath.Join(dir, "cores"), Version: "1.2.3", Release: true, BuiltInPath: builtIn,
		own: &own, api: s.url, keys: s.keys}
	m.ReadBuiltIn()
	return m
}

func lineIn(m *Manager, id string) Line {
	for _, l := range m.State().Lines {
		if l.ID == id {
			return l
		}
	}
	return Line{}
}

func TestUpdateOfTheBuiltInLine(t *testing.T) {
	s := newServer(t)
	m := newManager(t, s)
	ctx := context.Background()
	if err := m.Check(ctx); err != nil {
		t.Fatalf("Check with no release: %v", err)
	}
	s.add(t, ID{1, 3}, true, core(ID{1, 3}, Compat, "v3-compat.1"))
	if fetched, err := m.Update(ctx, Compat); fetched || err != nil {
		t.Fatalf("the app's own release is an update: %v, %v", fetched, err)
	}
	// Of another API, not signed yet, a pre-release: not offered.
	s.add(t, ID{1, 4}, true, core(ID{1, 4}, Compat, "v4-compat.1"))
	s.add(t, ID{1, 5}, false, core(ID{1, 5}, Compat, "v5-compat.1"))
	s.add(t, ID{1, 6}, true, core(ID{1, 6}, Compat, "v6-compat.1"))
	s.pre["1.6"] = true
	s.pre["1.7"] = false // a tag whose release is not out
	s.add(t, ID{2, 9}, true, core(ID{2, 9}, Compat, "v9-compat.1"))
	if err := m.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if l := lineIn(m, Compat); l.Update != "v4-compat.1" || l.Mihomo != "v3-compat.1" || l.Downloaded {
		t.Fatalf("line = %+v", l)
	}
	if m.Path() != m.BuiltInPath {
		t.Fatal("an update runs before it was asked for")
	}
	if fetched, err := m.Update(ctx, Compat); !fetched || err != nil {
		t.Fatalf("Update = %v, %v", fetched, err)
	}
	want := filepath.Join(m.Dir, "1.4", Compat)
	if got := m.Path(); got != filepath.Join(want, "flint-core") {
		t.Fatalf("Path = %s", got)
	}
	if dir, line := m.HelperCore(); dir != want || line != Compat {
		t.Fatalf("HelperCore = %s, %s", dir, line)
	}
	if l := lineIn(m, Compat); l.Update != "" || l.Mihomo != "v4-compat.1" || !l.Downloaded || l.State != "ready" {
		t.Fatalf("line = %+v", l)
	}
	// A newer one takes its place on disk.
	s.add(t, ID{1, 8}, true, core(ID{1, 8}, Compat, "v8-compat.1"))
	if fetched, err := m.Update(ctx, Compat); !fetched || err != nil {
		t.Fatalf("Update = %v, %v", fetched, err)
	}
	if got := m.Path(); got != filepath.Join(m.Dir, "1.8", Compat, "flint-core") {
		t.Fatalf("Path = %s", got)
	}
	// The one before it may still run: it goes at the next start.
	if !whole(want, m.goos) {
		t.Fatal("the replaced build was deleted at once")
	}
	m.clean()
	if _, err := os.Stat(filepath.Join(m.Dir, "1.4")); !os.IsNotExist(err) {
		t.Fatal("the replaced build is still there")
	}
	// Back to the core the app carries.
	m.Running = func() string { return Compat }
	if m.Remove(Compat) == nil {
		t.Fatal("removed while it runs")
	}
	m.Running = nil
	if err := m.Remove(Compat); err != nil {
		t.Fatal(err)
	}
	if m.Path() != m.BuiltInPath || m.Remove(Compat) == nil {
		t.Fatal("the built-in core is not back")
	}
}

func TestSelectAndUpdateOfTheApp(t *testing.T) {
	s := newServer(t)
	m := newManager(t, s)
	ctx := context.Background()
	s.add(t, ID{1, 4}, true, core(ID{1, 4}, Compat, "v4-compat.1"), core(ID{1, 4}, Concord, "v4-second.1"))
	if err := m.Select(ctx, Concord); err != nil {
		t.Fatal(err)
	}
	if st := m.State(); st.Selected != Concord || st.Active != Concord || !strings.HasPrefix(m.Path(), m.Dir) || m.Expected() == "" {
		t.Fatalf("State = %+v", st)
	}
	if m.Remove(Concord) == nil {
		t.Fatal("the chosen core was removed")
	}
	// A release that did not change the line is no update of it.
	s.add(t, ID{1, 5}, true, core(ID{1, 5}, Concord, "v4-second.1"), core(ID{1, 5}, Compat, "v5-compat.1"))
	if err := m.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if l := lineIn(m, Concord); l.Update != "" {
		t.Fatalf("line = %+v", l)
	}
	// The next version of the app keeps a core that is not older than it.
	later := func(id ID) *Manager {
		own := *m.own
		own.ID = id
		n := &Manager{Dir: m.Dir, Version: "1.2.4", Release: true, BuiltInPath: m.BuiltInPath, own: &own, api: s.url, keys: s.keys}
		n.init()
		n.clean()
		return n
	}
	if n := later(ID{1, 4}); !n.ready(Concord) || n.Selected() != Concord {
		t.Fatal("a core that fits was dropped")
	}
	if n := later(ID{1, 5}); n.ready(Concord) || n.Path() != n.BuiltInPath {
		t.Fatal("a core older than the app runs")
	}
}

// A program cut short, as a full disk or lost power leaves it, does not run;
// the built-in core does, and a download puts the chosen one right.
func TestADamagedCoreIsDownloadedAgain(t *testing.T) {
	s := newServer(t)
	m, ctx := newManager(t, s), context.Background()
	s.add(t, ID{1, 4}, true, core(ID{1, 4}, Compat, "v4-compat.1"), core(ID{1, 4}, Concord, "v4-second.1"))
	if err := m.Select(ctx, Concord); err != nil {
		t.Fatal(err)
	}
	path := m.Path()
	for _, size := range []int64{0, 5} {
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		if m.Path() != m.BuiltInPath {
			t.Fatalf("a core of %d bytes runs", size)
		}
		if err := m.Download(ctx, Concord); err != nil {
			t.Fatal(err)
		}
		if m.Path() != path {
			t.Fatalf("Path = %s after the download", m.Path())
		}
		if _, err := Run(path); err != nil {
			t.Fatal(err)
		}
	}
}

// The app and the command line share the folder and may update it at once.
func TestTwoProcessesUpdate(t *testing.T) {
	s := newServer(t)
	first, ctx := newManager(t, s), context.Background()
	second := &Manager{Dir: first.Dir, Version: first.Version, Release: true, BuiltInPath: first.BuiltInPath, own: first.own, api: s.url, keys: s.keys}
	second.init()
	s.add(t, ID{1, 4}, true, core(ID{1, 4}, Compat, "v4-compat.1"))
	if err := second.Check(ctx); err != nil {
		t.Fatal(err)
	}
	s.add(t, ID{1, 8}, true, core(ID{1, 8}, Compat, "v8-compat.1"))
	if fetched, err := first.Update(ctx, Compat); !fetched || err != nil {
		t.Fatalf("Update = %v, %v", fetched, err)
	}
	newest := filepath.Join(first.Dir, "1.8", Compat, "flint-core")
	// The other one, whichever release it goes for, leaves the newest.
	if _, err := second.Update(ctx, Compat); err != nil {
		t.Fatal(err)
	}
	if first.Path() != newest || second.Path() != newest {
		t.Fatalf("Path = %s, %s", first.Path(), second.Path())
	}
	// An app that carries the same release goes on with the download, as the
	// helper does.
	own := *first.own
	own.ID = ID{1, 8}
	next := &Manager{Dir: first.Dir, Version: "1.2.4", Release: true, BuiltInPath: first.BuiltInPath, own: &own, api: s.url, keys: s.keys}
	next.init()
	next.clean()
	if next.Path() != newest {
		t.Fatalf("Path = %s", next.Path())
	}
}

func TestDownloadRefuses(t *testing.T) {
	id := ID{1, 4}
	for name, c := range map[string]struct {
		sign    bool
		info    Info
		tamper  bool
		hand    bool
		line    string
		wantErr string
	}{
		"unsigned":     {info: core(id, Concord, "v4"), wantErr: "no concord core"},
		"other serial": {sign: true, info: core(ID{1, 5}, Concord, "v4"), wantErr: "not concord 1.4"},
		"other API":    {sign: true, info: core(ID{2, 4}, Concord, "v4"), wantErr: "not concord 1.4"},
		"tampered":     {sign: true, info: core(id, Concord, "v4"), tamper: true, wantErr: "not the one the release signed"},
		"hand-built":   {sign: true, info: core(id, Concord, "v4"), hand: true, wantErr: "built by hand"},
		"unknown line": {sign: true, info: core(id, Concord, "v4"), line: "nope", wantErr: "no core"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			m := newManager(t, s)
			s.add(t, id, c.sign, c.info)
			if c.tamper {
				for n := range s.files {
					if strings.HasSuffix(n, ".gz") {
						s.files[n] = append(s.files[n], 0)
					}
				}
			}
			m.Release = !c.hand
			line := c.line
			if line == "" {
				line = Concord
			}
			err := m.Select(context.Background(), line)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("Select = %v, want an error with %q", err, c.wantErr)
			}
			if m.Selected() != Compat || m.Path() != m.BuiltInPath {
				t.Fatal("a failed choice changed what runs")
			}
		})
	}
}

func TestVerify(t *testing.T) {
	s := newServer(t)
	s.add(t, ID{1, 4}, true, core(ID{1, 4}, Concord, "v4"))
	dir := t.TempDir()
	for n, b := range s.files {
		target := strings.TrimPrefix(n, "1.4/")
		if strings.HasSuffix(n, ".gz") {
			target = gzName
		}
		os.WriteFile(filepath.Join(dir, target), b, 0o600)
	}
	check := func(own ID, line string) error {
		_, err := verify(dir, s.keys, Release{ID: own}, line, runtime.GOOS, runtime.GOARCH)
		return err
	}
	for _, own := range []ID{{1, 4}, {1, 2}} {
		if err := check(own, Concord); err != nil {
			t.Fatalf("a signed core does not check for %v: %v", own, err)
		}
	}
	if check(ID{1, 5}, Concord) == nil {
		t.Fatal("a core older than the build checks")
	}
	if check(ID{2, 1}, Concord) == nil {
		t.Fatal("a core of another API checks")
	}
	if check(ID{1, 4}, Compat) == nil {
		t.Fatal("a core of another line checks")
	}
	os.WriteFile(filepath.Join(dir, pqSigName), []byte("\n"), 0o600)
	if check(ID{1, 4}, Concord) == nil {
		t.Fatal("a core with an empty ML-DSA-65 signature checks")
	}
	os.Remove(filepath.Join(dir, pqSigName))
	if check(ID{1, 4}, Concord) == nil {
		t.Fatal("a core without the ML-DSA-65 signature checks")
	}
}
