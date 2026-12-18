package url

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gofrs/uuid/v5"
)

type DownloadStage int

const (
	StageNotStarted DownloadStage = iota
	StageDownloading
	StageProcessing
	StageCompleted
	StageError
)

func (s DownloadStage) String() string {
	stages := [...]string{
		"Not Started",
		"Downloading",
		"Processing",
		"Completed",
		"Error",
	}

	if s < StageNotStarted || s > StageError {
		return "Unknown"
	}

	return stages[s]
}

type UrlItem struct {
	ID        uuid.UUID
	URL       string
	cmd       Command
	Stdout    io.ReadCloser
	StdoutBuf chan []byte
	Stderr    io.ReadCloser
	StderrBuf chan []byte
	Recording DownloadStage
	Err       error
	Logging   bool
	StartedAt time.Time
	StoppedAt time.Time
	executor  CommandExecutor
	mu        sync.Mutex
	done      chan struct{}
}

func NewUrlItem(url string) *UrlItem {
	return &UrlItem{
		ID:       uuid.Must(uuid.NewV7()),
		URL:      url,
		executor: &RealCommandExecutor{},
	}
}

func NewUrlItemEx(url string, executor CommandExecutor) *UrlItem {
	return &UrlItem{
		ID:       uuid.Must(uuid.NewV7()),
		URL:      url,
		executor: executor,
	}
}

func (u *UrlItem) Start() {
	command := fmt.Sprintf("yt-dlp -f bv*[height<=720]+ba/b[height<=720] --fixup detect_or_warn --remux-video mp4 -4 --no-part --restrict-filenames %s", u.URL)
	args := strings.Fields(command)
	u.cmd = u.executor.CreateCommand(args[0], args[1:]...)
	u.done = make(chan struct{})

	fail := func(err error) {
		u.setErr(err)
		close(u.done)
	}

	var err error
	u.Stdout, err = u.cmd.StdoutPipe()
	if err != nil {
		fail(err)
		return
	}
	u.Stderr, err = u.cmd.StderrPipe()
	if err != nil {
		fail(err)
		return
	}

	u.StdoutBuf = make(chan []byte, 1)
	u.StderrBuf = make(chan []byte, 1)

	err = u.cmd.Start()
	if err != nil {
		fail(err)
		return
	}

	u.mu.Lock()
	u.StartedAt = time.Now()
	u.StoppedAt = time.Time{}
	u.Recording = StageDownloading
	u.Err = nil
	u.Logging = false
	u.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	scanErrCh := make(chan error, 2)

	go func() {
		wg.Wait()
		close(scanErrCh)

		var scanErrs []error
		for err := range scanErrCh {
			scanErrs = append(scanErrs, err)
		}

		waitErr := u.cmd.Wait()
		u.setStage(StageProcessing)

		combinedErr := errors.Join(append([]error{waitErr}, scanErrs...)...)
		exited := u.cmd.GetProcessState() != nil && u.cmd.GetProcessState().Exited()

		u.mu.Lock()
		u.Err = combinedErr
		u.StoppedAt = time.Now()
		switch {
		case combinedErr != nil:
			u.Recording = StageError
		case exited:
			u.Recording = StageCompleted
		}
		u.mu.Unlock()

		close(u.StdoutBuf)
		close(u.StderrBuf)
		close(u.done)
	}()

	sendReadToBuffer := func(bufCh chan<- []byte, reader io.Reader) {
		defer wg.Done()
		scanner := bufio.NewScanner(reader)
		for scanner.Scan() {
			if u.logging() {
				bufCh <- []byte(scanner.Text() + "\n")
			}
		}
		if err := scanner.Err(); err != nil {
			scanErrCh <- err
		}
	}
	go sendReadToBuffer(u.StdoutBuf, u.Stdout)
	go sendReadToBuffer(u.StderrBuf, u.Stderr)
}

func (u *UrlItem) Stop() {
	if u.cmd == nil {
		return
	}
	proc := u.cmd.GetProcess()
	if proc == nil {
		return
	}

	select {
	case <-u.done:
		return
	default:
	}

	if err := proc.Signal(syscall.SIGINT); err != nil {
		u.setErr(err)
		return
	}

	select {
	case <-u.done:
		return
	case <-time.After(30 * time.Second):
	}

	if err := proc.Signal(syscall.SIGKILL); err != nil {
		u.setErr(err)
		return
	}
	<-u.done
}

func (u *UrlItem) setErr(err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.Err = err
}

func (u *UrlItem) setStage(stage DownloadStage) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.Recording = stage
}

func (u *UrlItem) Stage() DownloadStage {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Recording
}

func (u *UrlItem) Error() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Err
}

func (u *UrlItem) SetLogging(enabled bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.Logging = enabled
}

func (u *UrlItem) logging() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Logging
}

func (u *UrlItem) DurationString() string {
	return fmt.Sprintf("%v", u.Duration())
}

func (u *UrlItem) Duration() time.Duration {
	u.mu.Lock()
	started := u.StartedAt
	stopped := u.StoppedAt
	u.mu.Unlock()
	if stopped.IsZero() {
		return time.Since(started).Round(time.Second)
	}
	return stopped.Sub(started).Round(time.Second)
}

type UrlItems []*UrlItem

func (us UrlItems) String(i int) string {
	return us[i].URL
}

func (us UrlItems) Len() int {
	return len(us)
}

type ByComplete []*UrlItem

func (a ByComplete) Len() int      { return len(a) }
func (a ByComplete) Swap(i, j int) { a[i], a[j] = a[j], a[i] }
func (a ByComplete) Less(i, j int) bool {
	return a[i].Stage() > a[j].Stage()
}
