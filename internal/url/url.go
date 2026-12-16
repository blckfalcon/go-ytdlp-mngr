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
	command := fmt.Sprintf("yt-dlp -f bv[height<=720] --fixup warn -4 --no-part --restrict-filenames %s", u.URL)
	args := strings.Fields(command)
	u.cmd = u.executor.CreateCommand(args[0], args[1:]...)

	var err error
	u.Stdout, err = u.cmd.StdoutPipe()
	if err != nil {
		u.Err = err
		return
	}
	u.Stderr, err = u.cmd.StderrPipe()
	if err != nil {
		u.Err = err
		return
	}

	u.StdoutBuf = make(chan []byte, 1)
	u.StderrBuf = make(chan []byte, 1)

	err = u.cmd.Start()
	if err != nil {
		u.Err = err
		return
	}

	u.StartedAt = time.Now()
	u.Recording = StageDownloading
	u.Logging = false
	var wg sync.WaitGroup
	wg.Add(2)
	scanErrCh := make(chan error, 2)

	go func() {
		waitErr := u.cmd.Wait()

		u.Recording = StageProcessing
		wg.Wait()
		close(scanErrCh)

		var scanErrs []error
		for err := range scanErrCh {
			scanErrs = append(scanErrs, err)
		}

		u.Err = errors.Join(append([]error{waitErr}, scanErrs...)...)
		u.StoppedAt = time.Now()

		switch {
		case u.Err != nil:
			u.Recording = StageError
		case u.cmd.GetProcessState() != nil && u.cmd.GetProcessState().Exited():
			u.Recording = StageCompleted
		}

		close(u.StdoutBuf)
		close(u.StderrBuf)
	}()

	sendReadToBuffer := func(bufCh chan<- []byte, reader io.Reader) {
		defer wg.Done()
		scanner := bufio.NewScanner(reader)
		for u.Recording == StageDownloading && scanner.Scan() {
			if u.Logging {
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
	if u.cmd.GetProcess() == nil {
		return
	}

	if u.cmd.GetProcessState() != nil && u.cmd.GetProcessState().Exited() {
		u.Recording = StageCompleted
		return
	}

	err := u.cmd.GetProcess().Signal(syscall.SIGINT)
	if err != nil {
		u.Err = err
		return
	}

	done := make(chan struct{})
	go func() {
		u.cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
		u.StoppedAt = time.Now()
		if u.cmd.GetProcessState() != nil && u.cmd.GetProcessState().Exited() {
			u.Recording = StageCompleted
		} else {
			u.Recording = StageError
		}
	case <-time.After(30 * time.Second):
		if err := u.cmd.GetProcess().Signal(syscall.SIGKILL); err != nil {
			u.Err = err
		}
		<-done
		u.StoppedAt = time.Now()
		u.Recording = StageError
	}
}

func (u UrlItem) DurationString() string {
	return fmt.Sprintf("%v", u.Duration())
}

func (u UrlItem) Duration() time.Duration {
	if u.StoppedAt.IsZero() {
		return time.Since(u.StartedAt).Round(time.Second)
	}
	return u.StoppedAt.Sub(u.StartedAt).Round(time.Second)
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
	return a[i].Recording > a[j].Recording
}
