// Package cores lets the person choose the core and keeps it up to date apart
// from the app.
//
// The app carries one core, the mihomo go.mod pins (compat). Newer builds of
// it and the other line, Concord, come from core releases, which are apart
// from the app's: tag core-API.SERIAL of this
// repository, one gzipped file for each line and system, listed in the
// release's signed SHA256SUMS. API names the frames and the config the app
// and a core speak, so the app takes any core of its own API; SERIAL grows
// with each change of the cores, and the app takes none older than the one
// it was built with, so that nothing signed long ago can be put back. A copy
// built by hand follows no release: it runs the built-in core, or one put
// beside it as BesideName says.
//
// A downloaded core lives in <data>/cores/<api>.<serial>/<line>/: the gzipped
// file as the release has it with the signed sums beside it (what the
// helper installer checks again as root), and the unpacked program the app
// runs for the proxy modes. The tunnel runs the core installed with the
// helper; see VerifyDir.
package cores

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oviron/flint/internal/build"
	"github.com/oviron/flint/internal/say"
	"github.com/oviron/flint/internal/update"
)

const (
	// Compat is mihomo with Flint's fixes. The name is from when upstream
	// mihomo and a third build were lines beside it, and is what the file
	// names, the settings and the released apps know it by.
	Compat = "compat"
	// Concord is a core of its own, written in Rust, that reads the same
	// configs: bins/flint of flint-proxy/concord, at the revision
	// lines/concord.json names.
	Concord = "concord"
)

// allLines are the lines, the built-in one first.
var allLines = []string{Compat, Concord}

// BuiltIn is the line the app carries.
const BuiltIn = Compat

// Unknown is what Running says when a core runs that is not known yet.
const Unknown = "?"

//go:embed lines/release.json
var releaseFile []byte

// Line is one core the person may choose.
type Line struct {
	ID string `json:"id"`
	// BuiltIn: the app carries it; it needs no download.
	BuiltIn bool `json:"builtIn,omitempty"`
	// Downloaded: a build of it is here that was downloaded. Of the built-in
	// line it is a newer one and runs in place of the one the app carries.
	Downloaded bool `json:"downloaded,omitempty"`
	// Mihomo is the version of the core: of the mihomo it links or of
	// Concord. The name is what the released apps and cores write.
	Mihomo string `json:"mihomo"`
	// Update is the version of a newer build that can be downloaded.
	Update string `json:"update,omitempty"`
	// State is "ready", "absent" (not downloaded) or "downloading".
	State string `json:"state"`
	// Progress, while downloading, from 0 to 1.
	Progress float64 `json:"progress,omitempty"`
	// Size is the download in bytes, once known.
	Size int64 `json:"size,omitempty"`
	// Error is why the last download of this line failed.
	Error string `json:"error,omitempty"`
}

// State is what the windows show.
type State struct {
	// Selected is the line the person chose.
	Selected string `json:"selected"`
	// Active is the line that runs on the next start, and runs now if the
	// connection started since the choice: the chosen one once it is
	// ready, the built-in one until then.
	Active string `json:"active"`
	// CanDownload: this copy is a release and can fetch the other lines.
	CanDownload bool   `json:"canDownload"`
	Lines       []Line `json:"lines"`
}

// Manager keeps the downloaded cores and the choice.
type Manager struct {
	// Dir is where the cores and the choice are kept: <data>/cores.
	Dir string
	// Version is the version of the app; Release says it came from the
	// release workflow and may download cores.
	Version string
	Release bool
	// BuiltInPath is the core beside the app.
	BuiltInPath string
	// Proxy gives the local port while connected; see update.NewClient.
	Proxy func() string
	// Changed is told when the state changes, the progress of a download
	// too; Settled only when a choice or a core on disk did.
	Changed, Settled func()
	// Auto, when set, says whether to look for newer cores once a day.
	Auto func() bool
	// Running, when set, says which line the core that runs now is, ""
	// when none runs: that core is not removed.
	Running func() string

	// api is the GitHub API, a test server in tests; keys check the sums.
	api  string
	keys update.Keys
	// goos and goarch name the system the cores are for.
	goos, goarch string
	// own is the core release this app was built with; Own unless a test
	// says otherwise.
	own *Release

	once sync.Once
	mu   sync.Mutex
	// carried are the versions of the cores in the app's folder, the
	// built-in one and in a copy built by hand those beside it, once known.
	carried map[string]string
	// choices counts the choices made, so that a download that ends late
	// does not undo a newer one.
	choices     int
	downloading map[string]*Line
	errs        map[string]string
	// offered is the newest core release found, nil until one is.
	offered *offer
	// hashes caches the SHA-256 of a core file by path, size and time.
	hashes map[string]fileHash
}

type fileHash struct {
	size int64
	mod  time.Time
	sum  string
}

type choice struct {
	Line string `json:"line"`
}

func (m *Manager) init() { m.once.Do(m.setup) }

func (m *Manager) setup() {
	if m.api == "" {
		m.api = "https://api.github.com"
	}
	if m.keys.Ed25519 == nil {
		m.keys = update.ProjectKeys()
	}
	if m.own == nil {
		own := Own()
		m.own = &own
	}
	m.goos = cmp.Or(m.goos, runtime.GOOS)
	m.goarch = cmp.Or(m.goarch, runtime.GOARCH)
	if m.downloading == nil {
		m.carried = map[string]string{}
		m.downloading = map[string]*Line{}
		m.errs = map[string]string{}
		m.hashes = map[string]fileHash{}
	}
}

// Start drops the cores this app cannot run or has newer ones of, fetches the
// chosen line if it is missing, as after an update, and looks for newer cores
// once a day.
func (m *Manager) Start() {
	m.init()
	m.clean()
	go m.ReadBuiltIn()
	if !m.Release {
		return
	}
	if selected := m.Selected(); selected != BuiltIn && !m.ready(selected) {
		go func() { _ = m.Download(context.Background(), selected) }()
	}
	go func() {
		// Not in the first seconds: the app has its own work at start.
		time.Sleep(30 * time.Second)
		for {
			wait := update.Every
			if m.Auto != nil && !m.Auto() {
				wait = time.Hour
			} else if m.Check(context.Background()) != nil {
				wait = time.Hour
			}
			time.Sleep(wait + time.Duration(rand.IntN(600))*time.Second)
		}
	}()
}

// clean removes the folders of cores that cannot run with this app, those a
// newer build of the same line replaced, and what a download left that broke
// off.
func (m *Manager) clean() {
	entries, _ := os.ReadDir(m.Dir)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(m.Dir, e.Name())
		if id, ok := parseID(e.Name()); !ok || !m.own.takes(id) {
			_ = os.RemoveAll(dir)
			continue
		}
		lines, _ := os.ReadDir(dir)
		for _, l := range lines {
			if strings.HasSuffix(l.Name(), ".new") || m.dir(l.Name()) != filepath.Join(dir, l.Name()) {
				_ = os.RemoveAll(filepath.Join(dir, l.Name()))
			}
		}
		_ = os.Remove(dir) // only when nothing is left in it
	}
}

// ReadBuiltIn asks the cores in the app's folder for their versions, for
// State.
func (m *Manager) ReadBuiltIn() {
	m.init()
	for _, line := range Lines() {
		path := m.beside(line)
		if line == BuiltIn {
			path = m.BuiltInPath
		}
		if path == "" {
			continue
		}
		if info, err := Run(path); err == nil {
			m.mu.Lock()
			m.carried[line] = info.Mihomo
			m.mu.Unlock()
			m.changed()
		}
	}
}

// BesideName is the file a copy built by hand may carry a line in, beside its
// built-in core.
func BesideName(line, goos string) string {
	name := "flint-core-" + line
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// Beside is the core of a line beside the program at self, "" when there is
// none or this copy is a release: a release runs no core but the built-in one
// that its signature does not cover.
func Beside(self, line string) string {
	return besideIn(filepath.Dir(self), line, runtime.GOOS, build.Released())
}

func besideIn(dir, line, goos string, release bool) string {
	if release || line == BuiltIn || !known(line) {
		return ""
	}
	path := filepath.Join(dir, BesideName(line, goos))
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func (m *Manager) beside(line string) string {
	return besideIn(filepath.Dir(m.BuiltInPath), line, m.goos, m.Release)
}

// Selected is the line the person chose. It is read from the file each
// time: the command line may choose while the app runs.
func (m *Manager) Selected() string {
	b, err := os.ReadFile(filepath.Join(m.Dir, "selected.json"))
	if err != nil {
		return BuiltIn
	}
	var c choice
	if json.Unmarshal(b, &c) != nil || !known(c.Line) {
		return BuiltIn
	}
	return c.Line
}

func (m *Manager) changed() {
	if m.Changed != nil {
		m.Changed()
	}
}

func (m *Manager) settled() {
	m.changed()
	if m.Settled != nil {
		m.Settled()
	}
}

// Lines are the lines, the built-in one first.
func Lines() []string { return slices.Clone(allLines) }

func known(line string) bool { return slices.Contains(Lines(), line) }

// State is the state now.
func (m *Manager) State() State {
	m.init()
	selected := m.Selected()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := State{Selected: selected, CanDownload: m.Release, Active: BuiltIn}
	for _, id := range Lines() {
		line := Line{ID: id, BuiltIn: id == BuiltIn, State: "absent", Error: m.errs[id]}
		dir := m.dirLocked(id)
		switch {
		case m.beside(id) != "":
			line.State, line.Mihomo = "ready", m.carried[id]
			if id == selected {
				s.Active = id
			}
		case dir != "":
			line.State, line.Mihomo, line.Downloaded = "ready", readInfo(dir).Mihomo, true
			if id == selected {
				s.Active = id
			}
		case id == BuiltIn:
			line.State, line.Mihomo = "ready", m.carried[id]
		}
		if o := m.offered; o != nil && o.id.Serial > m.serialLocked(id) {
			switch offered := o.lines[id].mihomo; {
			case line.State == "absent":
				line.Mihomo = offered
			case line.Mihomo != "" && offered != line.Mihomo:
				line.Update = offered
			}
		}
		line.Mihomo = cmp.Or(line.Mihomo, m.own.Mihomo[id])
		if d := m.downloading[id]; d != nil {
			line.State, line.Progress, line.Size = "downloading", d.Progress, d.Size
		}
		s.Lines = append(s.Lines, line)
	}
	return s
}

// dir is the folder of the newest build of a line that is here and that this
// app can run, "" when there is none. The program of the built-in line that
// the app carries is not one of them; a download of the same serial goes
// before it, as it does in the helper (helper.PickCore).
func (m *Manager) dir(line string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dirLocked(line)
}

func (m *Manager) dirLocked(line string) string {
	if !m.Release || !known(line) {
		return ""
	}
	var best ID
	found := ""
	entries, _ := os.ReadDir(m.Dir)
	for _, e := range entries {
		id, ok := parseID(e.Name())
		if !ok || !m.own.takes(id) || (found != "" && id.Serial < best.Serial) {
			continue
		}
		dir := filepath.Join(m.Dir, e.Name(), line)
		if whole(dir, m.goos) {
			best, found = id, dir
		}
	}
	return found
}

// serialLocked is the serial of the build of a line that runs when the line
// does; -1 when there is none.
func (m *Manager) serialLocked(line string) int {
	if dir := m.dirLocked(line); dir != "" {
		id, _ := parseID(filepath.Base(filepath.Dir(dir)))
		return id.Serial
	}
	if line == BuiltIn {
		return m.own.Serial
	}
	return -1
}

// whole says a folder has the program and its archive: the folder is put in
// place whole, and a program left without its archive, as Windows may leave
// a file in use, is not a core to run. Nor is one of another size than its
// archive says at its end, which a disk that filled up or lost power leaves:
// it counts as missing, so the built-in core runs and a download puts it right.
func whole(dir, goos string) bool {
	program, err := os.Stat(filepath.Join(dir, programName(goos)))
	if err != nil {
		return false
	}
	packed, err := os.Open(filepath.Join(dir, gzName))
	if err != nil {
		return false
	}
	defer packed.Close()
	var size [4]byte
	if _, err := packed.Seek(-int64(len(size)), io.SeekEnd); err != nil {
		return false
	}
	if _, err := io.ReadFull(packed, size[:]); err != nil {
		return false
	}
	return program.Size() > 0 && uint32(program.Size()) == binary.LittleEndian.Uint32(size[:])
}

// writeSynced writes a file and waits for the disk to have it.
func writeSynced(path string, b []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

// readInfo is what the core in a folder said of itself when it was kept.
func readInfo(dir string) Info {
	var info Info
	if b, err := os.ReadFile(filepath.Join(dir, infoName)); err == nil {
		_ = json.Unmarshal(b, &info)
	}
	return info
}

func programName(goos string) string {
	if goos == "windows" {
		return "flint-core.exe"
	}
	return "flint-core"
}

func (m *Manager) runningLine() string {
	if m.Running == nil {
		return ""
	}
	return m.Running()
}

func (m *Manager) busy(line string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.downloading[line] != nil
}

func (m *Manager) ready(line string) bool {
	return line == BuiltIn || m.beside(line) != "" || m.dir(line) != ""
}

// Path is the core to run now: the newest build of the chosen line that is
// here, else the core the app carries.
func (m *Manager) Path() string {
	if m == nil {
		return ""
	}
	m.init()
	selected := m.Selected()
	if path := m.beside(selected); path != "" {
		return path
	}
	if dir := m.dir(selected); dir != "" {
		return filepath.Join(dir, programName(m.goos))
	}
	return m.BuiltInPath
}

// HelperCore is the chosen core for the helper installer to check and
// copy (flintctl helper install -core-dir DIR -core-line LINE): its folder
// and its line; "" when the core the app carries runs, and only the line
// when it is one beside a copy built by hand, which the installer finds beside
// itself. A download of the chosen
// core under way is waited for, up to two minutes, so that one prompt
// installs the helper with it, as after an update of the app.
func (m *Manager) HelperCore() (dir, line string) {
	if m == nil {
		return "", ""
	}
	m.init()
	selected := m.Selected()
	for deadline := time.Now().Add(2 * time.Minute); m.busy(selected) && time.Now().Before(deadline); {
		time.Sleep(250 * time.Millisecond)
	}
	if m.beside(selected) != "" {
		return "", selected
	}
	if dir = m.dir(selected); dir == "" {
		return "", ""
	}
	return dir, selected
}

// Expected is the SHA-256 of the core Path names, which the helper's core
// has to be for the tunnel; "" when it cannot be read.
func (m *Manager) Expected() string {
	if m == nil {
		return ""
	}
	path := m.Path()
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	m.mu.Lock()
	if h, ok := m.hashes[path]; ok && h.size == info.Size() && h.mod.Equal(info.ModTime()) {
		m.mu.Unlock()
		return h.sum
	}
	m.mu.Unlock()
	sum, err := HashFile(path)
	if err != nil {
		return ""
	}
	m.mu.Lock()
	m.hashes[path] = fileHash{size: info.Size(), mod: info.ModTime(), sum: sum}
	m.mu.Unlock()
	return sum
}

// HashFile is the SHA-256 of a file, in hex.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Select makes line the chosen one. A line that is not ready is fetched
// first; the choice holds only once it is.
func (m *Manager) Select(ctx context.Context, line string) error {
	m.init()
	if !known(line) {
		return say.Errorf("there is no core %q", line)
	}
	if !m.Release && !m.ready(line) {
		return errHandBuilt
	}
	m.mu.Lock()
	m.choices++
	choice := m.choices
	m.mu.Unlock()
	before := m.Selected()
	// A download of the line already under way, as after an update, is
	// waited for rather than refused.
	for m.busy(line) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	if line != BuiltIn && !m.ready(line) {
		if err := m.Download(ctx, line); err != nil {
			return err
		}
	}
	// A newer choice made while this one downloaded stands.
	// So does one the command line made meanwhile.
	m.mu.Lock()
	newer := m.choices != choice
	m.mu.Unlock()
	if newer || m.Selected() != before {
		return nil
	}
	err := m.save(line)
	m.settled()
	return err
}

func (m *Manager) save(line string) error {
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(choice{Line: line})
	// A name of its own: the app and the command line may write at once.
	f, err := os.CreateTemp(m.Dir, "selected-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(m.Dir, "selected.json"))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// Remove deletes a downloaded line that is not chosen, or the downloaded
// builds of the built-in line, so that the one the app carries runs again.
func (m *Manager) Remove(line string) error {
	m.init()
	if !known(line) || m.beside(line) != "" || (line == BuiltIn && m.dir(line) == "") {
		return say.Errorf("there is no downloaded core %q", line)
	}
	if line != BuiltIn && m.Selected() == line {
		return say.New("the chosen core cannot be removed; choose another first")
	}
	if running := m.runningLine(); running == line || running == Unknown {
		return say.New("the core runs; it can be removed once the connection is off")
	}
	m.mu.Lock()
	if m.downloading[line] != nil {
		m.mu.Unlock()
		return say.New("the core is being downloaded")
	}
	delete(m.errs, line)
	m.mu.Unlock()
	err := m.removeBuilds(line)
	m.settled()
	return err
}

// removeBuilds deletes every build of a line.
func (m *Manager) removeBuilds(line string) error {
	var errs []error
	entries, _ := os.ReadDir(m.Dir)
	for _, e := range entries {
		dir := filepath.Join(m.Dir, e.Name(), line)
		if _, ok := parseID(e.Name()); !ok {
			continue
		}
		errs = append(errs, os.RemoveAll(dir))
		_ = os.Remove(filepath.Dir(dir)) // only when nothing is left in it
	}
	return errors.Join(errs...)
}

// The files of a downloaded core.
const (
	gzName    = "core.gz"
	sumsName  = "SHA256SUMS"
	sigName   = "SHA256SUMS.sig"
	pqSigName = "SHA256SUMS.mldsa65.sig"
	infoName  = "core.json"
)

// maxCore bounds a core, packed and unpacked.
const maxCore = 256 << 20

type release struct {
	Draft      bool `json:"draft"`
	Prerelease bool `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// offer is a core release whose signatures checked.
type offer struct {
	id ID
	// files are the signed sums and their signatures, by name.
	files map[string][]byte
	lines map[string]offeredLine
}

type offeredLine struct {
	mihomo, url string
	size        int64
}

// Check looks for the newest core release this app can take cores from.
func (m *Manager) Check(ctx context.Context) error {
	m.init()
	if !m.Release {
		return errHandBuilt
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	o, err := m.newest(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	// The last answer stands when the newest release found has since gone.
	if o != nil {
		m.offered = o
	}
	m.mu.Unlock()
	m.changed()
	return nil
}

var (
	errHandBuilt = say.New("this copy was built by hand: other cores come with releases")
	errUnsigned  = say.New("the release is not signed with the project's key")
	errNotFound  = say.Errorf("GitHub answered %s", "404 Not Found")
)

// newest is the newest signed core release of the app's API, not older than
// the app; nil when there is none. The sums are signed after the release is
// published, on the maintainer's computer: until then the one before it is
// the newest.
func (m *Manager) newest(ctx context.Context) (*offer, error) {
	client := update.NewClient(m.Proxy)
	repo := m.api + "/repos/" + update.Repo
	b, err := m.get(ctx, client, repo+"/git/matching-refs/tags/"+tagPrefix+strconv.Itoa(m.own.API)+".", 1<<20, nil)
	if err != nil {
		return nil, err
	}
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := json.Unmarshal(b, &refs); err != nil {
		return nil, say.Errorf("GitHub's answer does not read: %w", err)
	}
	var ids []ID
	for _, r := range refs {
		if id, ok := parseID(strings.TrimPrefix(r.Ref, "refs/tags/"+tagPrefix)); ok && m.own.takes(id) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b ID) int { return cmp.Compare(b.Serial, a.Serial) })
	for _, id := range ids[:min(len(ids), 20)] {
		o, err := m.offer(ctx, client, repo, id)
		if errors.Is(err, errUnsigned) || errors.Is(err, errNotFound) {
			continue
		}
		return o, err
	}
	return nil, nil
}

func (m *Manager) offer(ctx context.Context, client *http.Client, repo string, id ID) (*offer, error) {
	b, err := m.get(ctx, client, repo+"/releases/tags/"+tagPrefix+id.String(), 1<<20, nil)
	if err != nil {
		return nil, err
	}
	var r release
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, say.Errorf("GitHub's answer does not read: %w", err)
	}
	if r.Draft || r.Prerelease {
		return nil, errNotFound
	}
	o := &offer{id: id, files: map[string][]byte{}, lines: map[string]offeredLine{}}
	for _, name := range []string{sumsName, sigName, pqSigName} {
		for _, a := range r.Assets {
			if a.Name == name {
				if o.files[name], err = m.get(ctx, client, a.URL, 64<<10, nil); err != nil {
					return nil, err
				}
			}
		}
		if len(bytes.TrimSpace(o.files[name])) == 0 {
			return nil, errUnsigned
		}
	}
	if !m.keys.Check(o.files[sumsName], o.files[sigName], o.files[pqSigName]) {
		return nil, errUnsigned
	}
	for _, line := range Lines() {
		f, err := findFile(o.files[sumsName], line, m.goos, m.goarch)
		if err != nil || f.id != id {
			continue
		}
		for _, a := range r.Assets {
			if a.Name == f.name {
				o.lines[line] = offeredLine{mihomo: f.mihomo, url: a.URL, size: a.Size}
			}
		}
	}
	return o, nil
}

// Update looks for the newest build of a line and fetches it when it is not
// the one that is here; it says whether it was fetched.
func (m *Manager) Update(ctx context.Context, line string) (bool, error) {
	m.init()
	if !known(line) {
		return false, say.Errorf("there is no core %q", line)
	}
	if err := m.Check(ctx); err != nil {
		return false, err
	}
	for _, l := range m.State().Lines {
		if l.ID == line && l.State != "absent" && l.Update == "" {
			return false, nil
		}
	}
	return true, m.Download(ctx, line)
}

// Download fetches the newest build of a line, checks it and unpacks it. It
// runs from the next start when its line is the chosen one.
func (m *Manager) Download(ctx context.Context, line string) error {
	m.init()
	if !known(line) {
		return say.Errorf("there is no core %q", line)
	}
	if !m.Release {
		return errHandBuilt
	}
	m.mu.Lock()
	if m.downloading[line] != nil {
		m.mu.Unlock()
		return say.New("the core is being downloaded")
	}
	progress := &Line{ID: line}
	m.downloading[line] = progress
	delete(m.errs, line)
	m.mu.Unlock()
	m.changed()
	err := m.download(ctx, line, progress)
	m.mu.Lock()
	delete(m.downloading, line)
	if err != nil {
		m.errs[line] = err.Error()
	}
	m.mu.Unlock()
	m.settled()
	return err
}

func (m *Manager) download(ctx context.Context, line string, progress *Line) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	// Asked anew: what was found may be a day old.
	if err := m.Check(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	o, have := m.offered, m.serialLocked(line)
	var from offeredLine
	if o != nil {
		from = o.lines[line]
	}
	progress.Size = from.size
	m.mu.Unlock()
	if from.url == "" {
		return say.Errorf("there is no %s core for this version of Flint yet", line)
	}
	if o.id.Serial <= have {
		return nil
	}
	packed, err := m.get(ctx, update.NewClient(m.Proxy), from.url, maxCore, func(n int64) {
		if from.size > 0 {
			m.mu.Lock()
			progress.Progress = float64(n) / float64(from.size)
			m.mu.Unlock()
			m.changed()
		}
	})
	if err != nil {
		return err
	}
	parent := filepath.Join(m.Dir, o.id.String())
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, line+"-*.new")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	files := maps.Clone(o.files)
	files[gzName] = packed
	for name, b := range files {
		if err := writeSynced(filepath.Join(tmp, name), b, 0o600); err != nil {
			return err
		}
	}
	program, err := verify(tmp, m.keys, *m.own, line, m.goos, m.goarch)
	if err != nil {
		return err
	}
	path := filepath.Join(tmp, programName(m.goos))
	if err := writeSynced(path, program, 0o700); err != nil {
		return err
	}
	// The program has to say it is the core the release names.
	info, err := Run(path)
	if err != nil {
		return say.Errorf("the downloaded core does not run: %w", err)
	}
	if info.ID() != o.id || info.Line != line || info.Mihomo != from.mihomo {
		return say.Errorf("the downloaded core is %s %s, not %s %s", info.Line, info.ID(), line, o.id)
	}
	b, _ := json.Marshal(info)
	if err := os.WriteFile(filepath.Join(tmp, infoName), b, 0o600); err != nil {
		return err
	}
	dir := filepath.Join(parent, line)
	// Another process, the command line or the app, may have been first.
	if whole(dir, m.goos) {
		return nil
	}
	// The builds before it stay until the next start of the app: one of them
	// may run.
	_ = os.RemoveAll(dir)
	return os.Rename(tmp, dir)
}

// get fetches a URL, up to limit bytes, telling seen how many came.
func (m *Manager) get(ctx context.Context, client *http.Client, url string, limit int64, seen func(int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Flint/"+m.Version)
	resp, err := client.Do(req)
	if err != nil {
		// The address says nothing to the person; what went wrong does.
		var uerr *neturl.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, say.Errorf("GitHub did not answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, say.Errorf("GitHub answered %s", resp.Status)
	}
	var buf bytes.Buffer
	var body io.Reader = io.LimitReader(resp.Body, limit+1)
	if seen != nil {
		body = &counter{r: body, seen: seen}
	}
	if _, err := io.Copy(&buf, body); err != nil {
		return nil, say.Errorf("the download broke off: %w", err)
	}
	if int64(buf.Len()) > limit {
		return nil, say.New("GitHub's answer is larger than expected")
	}
	return buf.Bytes(), nil
}

type counter struct {
	r    io.Reader
	n    int64
	last time.Time
	seen func(int64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if time.Since(c.last) > 200*time.Millisecond || err != nil {
		c.last = time.Now()
		c.seen(c.n)
	}
	return n, err
}

// VerifyDir checks a downloaded core's folder as the helper installer does,
// as root: the sums are signed with the project's key, they name a core of
// this line and system that this build can run and that is not older than it,
// and the gzipped file is the one they name. It returns the unpacked program,
// read once: what is checked is what is written.
func VerifyDir(dir, line string) ([]byte, error) {
	if !known(line) {
		return nil, say.Errorf("there is no core %q", line)
	}
	return verify(dir, update.ProjectKeys(), Own(), line, runtime.GOOS, runtime.GOARCH)
}

func verify(dir string, keys update.Keys, own Release, line, goos, goarch string) ([]byte, error) {
	read := func(name string, limit int64) ([]byte, error) {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err == nil && int64(len(b)) > limit {
			err = say.Errorf("%s is larger than expected", name)
		}
		return b, err
	}
	sums, err := read(sumsName, 64<<10)
	if err != nil {
		return nil, err
	}
	sig, err := read(sigName, 4<<10)
	if err != nil {
		return nil, err
	}
	// A core needs both signatures: what root runs is held to more than an
	// update, which takes a release signed before ML-DSA-65 was added.
	pqSig, err := read(pqSigName, 16<<10)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(bytes.TrimSpace(pqSig)) == 0) {
		return nil, say.New("the core is not signed with the project's key")
	}
	if err != nil {
		return nil, err
	}
	if !keys.Check(sums, sig, pqSig) {
		return nil, say.New("the core is not signed with the project's key")
	}
	f, err := findFile(sums, line, goos, goarch)
	if err != nil {
		return nil, err
	}
	if !own.takes(f.id) {
		return nil, say.Errorf("the core %s does not fit this version of Flint", f.id)
	}
	want, err := update.HashOf(sums, f.name)
	if err != nil {
		return nil, err
	}
	packed, err := read(gzName, maxCore)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(packed)
	if hex.EncodeToString(got[:]) != want {
		return nil, say.New("the core is not the one the release signed")
	}
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, say.Errorf("the core does not unpack: %w", err)
	}
	program, err := io.ReadAll(io.LimitReader(zr, maxCore+1))
	if err != nil {
		return nil, say.Errorf("the core does not unpack: %w", err)
	}
	if len(program) > maxCore {
		return nil, say.New("the core is larger than expected")
	}
	return program, nil
}

// Run asks a core what it is.
func Run(path string) (Info, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(out, &info); err != nil {
		return Info{}, say.Errorf("the core answered nonsense: %w", err)
	}
	return info, nil
}
