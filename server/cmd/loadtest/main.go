// Command loadtest measures how fast chat messages arrive and whether any is lost. It starts a Banyan binary on a
// temporary sample company, connects every user with a live socket, and lets each send one message in 30 seconds to
// a channel of 50 people. One user in ten also loses the connection halfway and catches up after a reconnect.
//
//	go run ./server/cmd/loadtest -binary target/banyan -users 1000
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"banyan/server/internal/agents"
	"banyan/server/internal/chat"
	"banyan/server/internal/identity"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
)

const (
	channelSize = 50
	period      = 30 * time.Second
	target      = 500 * time.Millisecond
	// How long after the last message a delivery may still come before it counts as lost.
	settle = 5 * time.Second
	marker = "load:"
)

type user struct {
	id, channel id.ID
	token       string

	mu       sync.Mutex
	socket   *websocket.Conn
	epoch    string
	seq      uint64
	resumed  time.Time
	received map[int]time.Duration // message number to delay; a replayed message has delay 0
	resyncs  int
}

type run struct {
	base      string
	workspace id.ID
	users     []*user
	failed    atomic.Int64
	modelled  atomic.Int64 // questions the slow model got
	askers    int
}

func main() {
	binary := flag.String("binary", "target/banyan", "the Banyan binary to test")
	count := flag.Int("users", 200, "connected users")
	duration := flag.Duration("duration", period, "how long users send")
	cpus := flag.Int("cpus", 4, "CPUs the server may use")
	askers := flag.Int("askers", 0, "users who also ask an agent, whose model takes 30 seconds to answer")
	flag.Parse()
	if err := measure(*binary, *count, *cpus, *askers, *duration); err != nil {
		log.Fatal(err)
	}
}

func measure(binary string, count, cpus, askers int, duration time.Duration) error {
	directory, err := os.MkdirTemp("", "banyan-loadtest")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	r := &run{askers: askers}
	// All users come from one address here, as in an office; the default request limit is 600 a minute per address.
	environment := append(os.Environ(), "GOMAXPROCS="+strconv.Itoa(cpus), "BANYAN_RATE_LIMIT_GENERAL_PER_MINUTE=20000")
	if askers > 0 {
		model, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		defer model.Close()
		go func() { _ = http.Serve(model, http.HandlerFunc(r.slowModel)) }()
		environment = append(environment, "BANYAN_MODEL_URL=http://"+model.Addr().String()+"/v1", "BANYAN_MODEL_NAME=slow")
	}
	// The first start creates the sample company; the users are added while the server is down.
	server, _, err := start(binary, directory, environment)
	if err != nil {
		return err
	}
	if err := stop(server); err != nil {
		return err
	}
	if err := r.addUsers(filepath.Join(directory, "data", "banyan.sqlite"), count); err != nil {
		return err
	}
	server, r.base, err = start(binary, directory, environment)
	if err != nil {
		return err
	}
	defer server.Process.Kill()
	if err := r.connectAll(); err != nil {
		return err
	}
	sent := r.send(duration)
	time.Sleep(settle)
	for _, u := range r.users {
		u.mu.Lock()
		u.socket.Close()
		u.mu.Unlock()
	}
	if err := stop(server); err != nil {
		return err
	}
	return r.report(sent, duration, server.ProcessState)
}

func start(binary, directory string, environment []string) (*exec.Cmd, string, error) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	address := free.Addr().String()
	free.Close()
	path, err := filepath.Abs(binary)
	if err != nil {
		return nil, "", err
	}
	logFile, err := os.Create(filepath.Join(directory, "server.log"))
	if err != nil {
		return nil, "", err
	}
	defer logFile.Close()
	server := exec.Command(path, "demo", "--listen", address)
	server.Dir, server.Env, server.Stdout, server.Stderr = directory, environment, logFile, logFile
	if err := server.Start(); err != nil {
		return nil, "", err
	}
	for range 200 {
		if response, err := http.Get("http://" + address + "/health/ready"); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return server, address, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = server.Process.Kill()
	output, _ := os.ReadFile(logFile.Name())
	return nil, "", fmt.Errorf("the server did not start:\n%s", output)
}

func stop(server *exec.Cmd) error {
	if err := server.Process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	return server.Wait()
}

func (r *run) addUsers(path string, count int) error {
	ctx := context.Background()
	database, err := db.Open(ctx, db.NewConfig(path))
	if err != nil {
		return err
	}
	defer database.Close()
	var owner id.ID
	if err := database.Pool().QueryRowContext(ctx, "SELECT workspace_id, user_id FROM memberships WHERE role = 'owner'").
		Scan(&r.workspace, &owner); err != nil {
		return err
	}
	tx, err := database.WorkspaceTransaction(ctx, r.workspace.String())
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := timestamp.Now()
	for i := range count {
		u := &user{id: id.New(), token: identity.GenerateOpaqueToken(), received: map[int]time.Duration{}}
		email := fmt.Sprintf("load-%d@minhan.example", i)
		if err := agents.InsertMember(ctx, tx, r.workspace, u.id, email, fmt.Sprintf("Load %d", i), "x", now); err != nil {
			return err
		}
		if _, err := identity.InsertSession(ctx, tx, id.New(), u.token, u.id, now); err != nil {
			return err
		}
		r.users = append(r.users, u)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	store := chat.NewStore(database)
	for members := range slices.Chunk(r.users, channelSize) {
		var ids []id.ID
		for _, u := range members {
			ids = append(ids, u.id)
		}
		channel, err := store.CreateChannel(ctx, r.workspace, owner, chat.ChannelCreate{
			Name: "load-" + members[0].id.String()[24:], Kind: chat.KindPrivate, MemberIDs: ids})
		if err != nil {
			return err
		}
		for _, u := range members {
			u.channel = channel.Value.ID
		}
	}
	return nil
}

func (r *run) connectAll() error {
	var (
		group   sync.WaitGroup
		once    sync.Once
		failure error
	)
	gate := make(chan struct{}, 50)
	for _, u := range r.users {
		group.Go(func() {
			gate <- struct{}{}
			defer func() { <-gate }()
			if err := r.connect(u); err != nil {
				once.Do(func() { failure = err })
			}
		})
	}
	group.Wait()
	return failure
}

func (r *run) header(u *user) http.Header {
	return http.Header{"Authorization": {"Bearer " + u.token}, "Origin": {"http://" + r.base}}
}

// connect opens the user's live socket, after the last event it got when it had one before.
func (r *run) connect(u *user) error {
	u.mu.Lock()
	again := u.epoch != ""
	address := "ws://" + r.base + "/api/v1/workspaces/" + r.workspace.String() + "/live"
	if again {
		address += "?epoch=" + u.epoch + "&after=" + strconv.FormatUint(u.seq, 10)
	}
	u.mu.Unlock()
	socket, _, err := websocket.DefaultDialer.Dial(address, r.header(u))
	if err != nil {
		return err
	}
	u.mu.Lock()
	u.socket, u.resumed = socket, time.Now()
	u.mu.Unlock()
	opened := make(chan struct{})
	go func() {
		var once sync.Once
		for {
			_, frame, err := socket.ReadMessage()
			if err != nil {
				return
			}
			if again && bytes.Contains(frame[:min(len(frame), 40)], []byte(`"resync"`)) {
				go r.reload(u)
			}
			u.take(frame)
			once.Do(func() { close(opened) })
		}
	}()
	select {
	case <-opened:
		return nil
	case <-time.After(20 * time.Second):
		return errors.New("a live socket sent no hello")
	}
}

func (u *user) take(frame []byte) {
	at := time.Now()
	var event struct {
		Epoch string `json:"epoch"`
		Seq   uint64 `json:"seq"`
	}
	if json.Unmarshal(frame, &event) != nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if event.Epoch != "" {
		u.epoch = event.Epoch
		u.seq = max(u.seq, event.Seq)
		return
	}
	u.seq = max(u.seq, event.Seq)
	u.count(frame, at)
}

// count notes the first test message in text. u.mu is held.
func (u *user) count(text []byte, at time.Time) (rest []byte, found bool) {
	_, rest, found = bytes.Cut(text, []byte(marker))
	if !found {
		return nil, false
	}
	var (
		number int
		sentAt int64
	)
	if n, _ := fmt.Sscanf(string(rest[:min(len(rest), 60)]), "%d:%d", &number, &sentAt); n != 2 {
		return rest, true
	}
	if _, again := u.received[number]; again {
		return rest, true
	}
	delay := at.Sub(time.UnixMicro(sentAt))
	if time.UnixMicro(sentAt).Before(u.resumed) {
		delay = 0
	}
	u.received[number] = delay
	return rest, true
}

// reload reads the channel over HTTP, as the web client does when the server cannot replay everything.
func (r *run) reload(u *user) {
	var page json.RawMessage
	if err := r.call(u, http.MethodGet, "/chat/conversations/"+u.channel.String()+"/messages?limit=100", nil, &page); err != nil {
		log.Printf("reload: %v", err)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.resyncs++
	for text, found := []byte(page), true; found; {
		text, found = u.count(text, u.resumed)
	}
}

// send lets every user send once in each period, at a time of its own. It returns the channel of each message.
func (r *run) send(duration time.Duration) []id.ID {
	var (
		group sync.WaitGroup
		mu    sync.Mutex
		sent  []id.ID
	)
	for i, u := range r.users {
		offset := rand.N(period)
		group.Go(func() {
			time.Sleep(offset)
			for at := offset; at < duration; at += period {
				mu.Lock()
				number := len(sent)
				sent = append(sent, u.channel)
				mu.Unlock()
				if err := r.post(u, u.channel, fmt.Sprintf("%s%d:%d status update", marker, number, time.Now().UnixMicro())); err != nil {
					r.failed.Add(1)
				}
				if at+period < duration {
					time.Sleep(period)
				}
			}
		})
		if i%10 == 0 {
			group.Go(func() { r.drop(u, duration/2) })
		}
		if i < r.askers {
			group.Go(func() {
				if err := r.askAgent(u); err != nil {
					log.Printf("asking an agent: %v", err)
				}
			})
		}
	}
	group.Wait()
	return sent
}

// drop cuts the user's connection for two seconds.
func (r *run) drop(u *user, after time.Duration) {
	time.Sleep(after)
	u.mu.Lock()
	u.socket.Close()
	u.mu.Unlock()
	time.Sleep(2 * time.Second)
	if err := r.connect(u); err != nil {
		log.Printf("reconnect: %v", err)
	}
}

func (r *run) call(u *user, method, path string, body, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequest(method, "http://"+r.base+"/api/v1/workspaces/"+r.workspace.String()+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header = r.header(u)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, response.StatusCode, text)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(text, result)
}

func (r *run) post(u *user, conversation id.ID, body string) error {
	return r.call(u, http.MethodPost, "/chat/conversations/"+conversation.String()+"/messages",
		map[string]string{"body": body, "nonce": id.New().String()}, nil)
}

func (r *run) askAgent(u *user) error {
	var list []agents.Agent
	if err := r.call(u, http.MethodGet, "/agents", nil, &list); err != nil {
		return err
	}
	var direct struct {
		Result struct {
			ID id.ID `json:"id"`
		} `json:"result"`
	}
	if err := r.call(u, http.MethodPost, "/chat/dms", map[string]any{"user_ids": []id.ID{list[0].ID}}, &direct); err != nil {
		return err
	}
	return r.post(u, direct.Result.ID, "How do I submit an expense claim?")
}

// maxMemory is in bytes; Linux reports KiB and macOS bytes.
func maxMemory(usage *syscall.Rusage) int64 {
	if runtime.GOOS == "darwin" {
		return usage.Maxrss
	}
	return usage.Maxrss << 10
}

func (r *run) slowModel(w http.ResponseWriter, _ *http.Request) {
	r.modelled.Add(1)
	time.Sleep(30 * time.Second)
	_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Send it to your team lead."}}]}`)
}

func (r *run) report(sent []id.ID, duration time.Duration, state *os.ProcessState) error {
	perChannel := map[id.ID]int{}
	for _, channel := range sent {
		perChannel[channel]++
	}
	var (
		delays                      []time.Duration
		expected, replayed, resyncs int
	)
	for _, u := range r.users {
		expected += perChannel[u.channel]
		resyncs += u.resyncs
		for _, delay := range u.received {
			if delay == 0 {
				replayed++
			} else {
				delays = append(delays, delay)
			}
		}
	}
	if len(delays) == 0 {
		return errors.New("no message arrived")
	}
	slices.Sort(delays)
	at := func(share float64) time.Duration { return delays[int(share*float64(len(delays)-1))] }
	lost := expected - len(delays) - replayed
	verdict := "PASS"
	if lost > 0 || r.failed.Load() > 0 || at(0.95) >= target {
		verdict = "FAIL"
	}
	usage := state.SysUsage().(*syscall.Rusage)
	fmt.Println(strings.Join([]string{
		fmt.Sprintf("%s users=%d askers=%d modelled=%d", verdict, len(r.users), r.askers, r.modelled.Load()),
		fmt.Sprintf("sent=%d (%.1f/s) failed=%d", len(sent), float64(len(sent))/duration.Seconds(), r.failed.Load()),
		fmt.Sprintf("received=%d (%.0f/s) replayed=%d lost=%d resyncs=%d", len(delays)+replayed,
			float64(len(delays)+replayed)/duration.Seconds(), replayed, lost, resyncs),
		fmt.Sprintf("p50=%s p95=%s p99=%s max=%s", at(0.5).Round(100*time.Microsecond), at(0.95).Round(100*time.Microsecond),
			at(0.99).Round(100*time.Microsecond), delays[len(delays)-1].Round(100*time.Microsecond)),
		fmt.Sprintf("server cpu=%s memory=%d MiB", (state.UserTime() + state.SystemTime()).Round(100*time.Millisecond),
			maxMemory(usage)>>20),
	}, "  "))
	return nil
}
