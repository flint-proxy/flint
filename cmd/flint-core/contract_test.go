//go:build !windows

package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/flint-proxy/flint/internal/compile"
	"github.com/flint-proxy/flint/internal/cores"
	"github.com/flint-proxy/flint/internal/helper"
	"github.com/flint-proxy/flint/internal/ingest"
	"github.com/flint-proxy/flint/internal/policy"
)

// The contract between Flint and a core, held to by every core. The test
// binary is the mihomo core; FLINT_CONCORD_CORE names a built Concord core to
// hold to it too, as the core release does before it publishes one.
func TestMain(m *testing.M) {
	if os.Getenv("FLINT_TEST_CORE") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func eachCore(t *testing.T, test func(t *testing.T, path string)) {
	t.Run(cores.Compat, func(t *testing.T) {
		t.Setenv("FLINT_TEST_CORE", "1")
		test(t, os.Args[0])
	})
	t.Run(cores.Concord, func(t *testing.T) {
		path := os.Getenv("FLINT_CONCORD_CORE")
		if path == "" {
			t.Skip("FLINT_CONCORD_CORE names no core")
		}
		t.Setenv("FLINT_TEST_CORE", "1") // for the server, which is mihomo
		test(t, path)
	})
}

// child is a core that runs, as the supervisor runs it.
type child struct {
	t       *testing.T
	cmd     *exec.Cmd
	input   io.WriteCloser
	answers *bufio.Reader
}

func startCore(t *testing.T, path string, args ...string) *child {
	t.Helper()
	answers, verdicts, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, append([]string{"-home", t.TempDir(), "-verdicts", "3"}, args...)...)
	cmd.ExtraFiles = []*os.File{verdicts}
	if testing.Verbose() {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	verdicts.Close()
	t.Cleanup(func() {
		input.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		answers.Close()
	})
	return &child{t, cmd, input, bufio.NewReader(answers)}
}

func (c *child) ask(kind byte, body []byte) helper.CoreReply {
	c.t.Helper()
	frame := append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+1)), kind)
	if _, err := c.input.Write(append(frame, body...)); err != nil {
		c.t.Fatal(err)
	}
	line, err := c.answers.ReadString('\n')
	if err != nil {
		c.t.Fatalf("no answer to %q: %v", kind, err)
	}
	var reply helper.CoreReply
	if err := json.Unmarshal([]byte(line), &reply); err != nil {
		c.t.Fatal(err)
	}
	return reply
}

func (c *child) run(config []byte) {
	c.t.Helper()
	if reply := c.ask(helper.FrameConfig, config); reply.Error != "" {
		c.t.Fatal(reply.Error)
	}
}

// freePort is free for TCP and for UDP: a mixed port and a server take both.
func freePort(t *testing.T) int {
	t.Helper()
	for range 20 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		l.Close()
		if err == nil {
			u.Close()
			return port
		}
	}
	t.Fatal("no free port")
	return 0
}

// throwaway is a server on this machine with made-up keys: a mihomo core with
// a listener of its own, which sends what comes to it out directly.
func throwaway(t *testing.T) ingest.Server {
	t.Helper()
	port := freePort(t)
	config, _ := yaml.Marshal(map[string]any{
		"mode": "rule", "log-level": "warning", "dns": map[string]any{"enable": false},
		"listeners": []any{map[string]any{
			"name": "in", "type": "shadowsocks", "listen": "127.0.0.1", "port": port,
			"cipher": "aes-256-gcm", "password": "made-up", "udp": true,
		}},
		"rules": []string{"MATCH,DIRECT"},
	})
	startCore(t, os.Args[0]).run(config)
	return ingest.Server{Name: "local", Proxy: map[string]any{
		"type": "ss", "server": "127.0.0.1", "port": port, "cipher": "aes-256-gcm", "password": "made-up", "udp": true,
	}}
}

func config(t *testing.T, server ingest.Server, port int, rules ...string) []byte {
	t.Helper()
	b, err := compile.Config(compile.Input{Server: server, Policy: policy.Policy{Rules: append(rules, "MATCH,PROXY")}, LocalPort: port})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func through(port int) *http.Client {
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
}

func TestVersion(t *testing.T) {
	eachCore(t, func(t *testing.T, path string) {
		info, err := cores.Run(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Base(t.Name()); info.Line != want || info.API != cores.Own().API {
			t.Fatalf("%+v", info)
		}
	})
}

// A site is reached through the core and its server, the connection is shown
// with where it went and why, and closing it ends it.
func TestTrafficStatsAndClose(t *testing.T) {
	release := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 4096))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(site.Close)
	t.Cleanup(func() { close(release) })
	eachCore(t, func(t *testing.T, path string) {
		port := freePort(t)
		core := startCore(t, path)
		core.run(config(t, throwaway(t), port, "DOMAIN-SUFFIX,blocked.example,REJECT"))
		if resp, err := through(port).Get("http://www.blocked.example/"); err == nil && resp.StatusCode == http.StatusOK {
			t.Fatal("a rejected site answered")
		}
		resp, err := through(port).Get(site.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if _, err := io.ReadFull(resp.Body, make([]byte, 4096)); err != nil {
			t.Fatal(err)
		}
		// A core may count what it passed on only after the other side has it.
		counted := func(s *helper.Stats) bool {
			return s.UpTotal > 0 && s.DownTotal >= 4096 && len(s.Connections) == 1 && s.Connections[0].Download >= 4096
		}
		stats := core.ask(helper.FrameStats, nil).Stats
		for end := time.Now().Add(5 * time.Second); stats != nil && !counted(stats) && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
			stats = core.ask(helper.FrameStats, nil).Stats
		}
		if stats == nil || stats.Open != 1 || len(stats.Connections) != 1 || stats.DownTotal < 4096 || stats.UpTotal == 0 {
			t.Fatalf("%+v", stats)
		}
		c := stats.Connections[0]
		if c.Host != "127.0.0.1" || c.Port != site.Listener.Addr().(*net.TCPAddr).Port || c.Network != "tcp" ||
			c.Via != "local" || c.Rule != "Match" || c.Download < 4096 || time.Since(time.Unix(c.Start, 0)) > time.Minute {
			t.Fatalf("%+v", c)
		}
		if reply := core.ask(helper.FrameClose, []byte(c.ID)); reply.Error != "" {
			t.Fatal(reply.Error)
		}
		if _, err := io.ReadAll(resp.Body); err == nil {
			t.Fatal("the closed connection ended well")
		}
		if reply := core.ask(helper.FrameClose, []byte(c.ID)); reply.Error != "the connection is gone already" {
			t.Fatalf("%+v", reply)
		}
	})
}

// A server that is not in the config is measured and asked, in a running core
// and in one started for that alone.
func TestDelayAndExit(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(20 * time.Millisecond)
		_, _ = io.WriteString(w, "ip=203.0.113.7\nloc=NL\n")
	}))
	t.Cleanup(site.Close)
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { silent.Close() })
	eachCore(t, func(t *testing.T, path string) {
		server := throwaway(t)
		dead := ingest.Server{Name: "dead", Proxy: map[string]any{"type": "trojan", "server": "127.0.0.1", "port": silent.Addr().(*net.TCPAddr).Port, "password": "made-up"}}
		ask := func(s ingest.Server, timeout int) []byte {
			b, _ := json.Marshal(helper.CoreDelay{Proxy: compile.Proxy(s), URL: site.URL, TimeoutMS: timeout, Lang: "ru"})
			return b
		}
		core := startCore(t, path)
		core.run(config(t, dead, freePort(t)))
		once := func(mode string, body []byte) (reply helper.CoreReply) {
			cmd := exec.Command(path, mode)
			cmd.Stdin = strings.NewReader(string(body))
			out, err := cmd.Output()
			if err == nil {
				err = json.Unmarshal(out, &reply)
			}
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			return reply
		}
		for how, reply := range map[string]helper.CoreReply{
			"running": core.ask(helper.FrameDelay, ask(server, 5000)),
			"alone":   once("-delay", ask(server, 5000)),
		} {
			if reply.Error != "" || reply.Delay < 20 || reply.Delay > 2000 {
				t.Errorf("%s: %+v", how, reply)
			}
		}
		for how, reply := range map[string]helper.CoreReply{
			"running": core.ask(helper.FrameExit, ask(server, 5000)),
			"alone":   once("-exit", ask(server, 5000)),
		} {
			if reply.Exit == nil || *reply.Exit != (helper.Exit{IP: "203.0.113.7", Country: "NL"}) {
				t.Errorf("%s: %+v", how, reply)
			}
		}
		if reply := core.ask(helper.FrameDelay, ask(dead, 300)); reply.Error != "нет ответа за 300 мс" {
			t.Errorf("%+v", reply)
		}
	})
}

// A config the core refuses leaves the one it runs, and closing its input
// ends the core before the supervisor would kill it.
func TestRefusalAndEnd(t *testing.T) {
	eachCore(t, func(t *testing.T, path string) {
		server, port := throwaway(t), freePort(t)
		core := startCore(t, path, "-lang", "ru")
		core.run(config(t, server, port))
		bad := ingest.Server{Name: "bad", Proxy: map[string]any{"type": "ss", "server": "127.0.0.1", "port": 1, "cipher": "no-such-cipher", "password": "x"}}
		if reply := core.ask(helper.FrameConfig, config(t, bad, port)); !strings.HasPrefix(reply.Error, "ядро не приняло ") {
			t.Fatalf("%+v", reply)
		}
		site := httptest.NewServer(http.NotFoundHandler())
		defer site.Close()
		resp, err := through(port).Get(site.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		core.input.Close()
		ended := make(chan error, 1)
		go func() { ended <- core.cmd.Wait() }()
		select {
		case err := <-ended:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(4500 * time.Millisecond):
			t.Fatal("the core did not end")
		}
	})
}

// Every kind of server the importer writes is one the core runs.
func TestTheCoreRunsWhatTheImporterWrites(t *testing.T) {
	b, err := os.ReadFile("../../internal/ingest/testdata/servers.txt")
	if err != nil {
		t.Fatal(err)
	}
	eachCore(t, func(t *testing.T, path string) {
		core := startCore(t, path)
		port := freePort(t)
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			servers, refused, _ := ingest.ParseAll(line)
			if len(servers) != 1 {
				t.Errorf("%s: not imported: %v", line, refused)
				continue
			}
			if reply := core.ask(helper.FrameConfig, config(t, servers[0], port)); reply.Error != "" {
				t.Errorf("%s\n\t%v\n\t%s", line, servers[0].Proxy, reply.Error)
			}
		}
	})
}
