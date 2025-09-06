package url

import (
	"bufio"
	"fmt"
	"io"
	"log"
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
	command := fmt.Sprintf("yt-dlp -f best[height<=1080] --fixup warn -4 --no-part --restrict-filenames %s", u.URL)
	args := strings.Fields(command)
	u.cmd = u.executor.CreateCommand(args[0], args[1:]...)
	u.Stdout, _ = u.cmd.StdoutPipe()
	u.Stderr, _ = u.cmd.StderrPipe()

	u.StdoutBuf = make(chan []byte, 1)
	u.StderrBuf = make(chan []byte, 1)

	err := u.cmd.Start()
	if err != nil {
		return
	}

	u.StartedAt = time.Now()
	u.Recording = StageDownloading
	u.Logging = false
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		err := u.cmd.Wait()

		u.Recording = StageProcessing
		wg.Wait()
		close(u.StdoutBuf)
		close(u.StderrBuf)

		u.StoppedAt = time.Now()

		switch {
		case err != nil:
			u.Recording = StageError
		case u.cmd.GetProcessState() != nil && u.cmd.GetProcessState().Exited():
			u.Recording = StageCompleted
		}
	}()

	sendReadToBuffer := func(bufCh chan<- []byte, reader io.Reader) {
		defer wg.Done()
		scanner := bufio.NewScanner(reader)
		for u.Recording == StageDownloading && scanner.Scan() {
			if u.Logging {
				bufCh <- []byte(scanner.Text() + "\n")
			}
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
		log.Println(err)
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
		u.cmd.GetProcess().Signal(syscall.SIGKILL)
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
