package url

import (
	"errors"
	"io"
	"slices"
	"testing"
	"time"
)

// TestUrlItem_Start_Basic tests basic functionality
func TestUrlItem_Start_Basic(t *testing.T) {
	t.Run("successful_start", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()
		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)

		urlItem.Start()

		cmd := mockExecutor.Command
		if cmd.Name != "yt-dlp" {
			t.Errorf("Expected command name 'yt-dlp', got '%s'", cmd.Name)
		}

		if !slices.Contains(cmd.Args, "https://example.com/video") {
			t.Error("URL not found in command arguments")
		}

		if urlItem.Stage() != StageDownloading {
			t.Errorf("Expected stage StageDownloading, got %v", urlItem.Stage())
		}

		if urlItem.StartedAt.IsZero() {
			t.Error("StartedAt should be set")
		}
	})

	t.Run("constructor_tests", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()
		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)

		if urlItem.URL != "https://example.com/video" {
			t.Errorf("Expected URL 'https://example.com/video', got '%s'", urlItem.URL)
		}

		if urlItem.executor != mockExecutor {
			t.Error("Expected executor to be set to provided mock")
		}

		urlItem2 := NewUrlItem("https://example.com/video3")
		if _, ok := urlItem2.executor.(*RealCommandExecutor); !ok {
			t.Error("Expected RealCommandExecutor for defaults")
		}
	})
}

// TestUrlItem_Start_PreConfiguredMocks tests with pre-configured mock behavior
func TestUrlItem_Start_PreConfiguredMocks(t *testing.T) {
	t.Run("start_error", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()

		// Pre-configure a command that will fail to start
		failingCmd := &MockCommand{
			Name:     "yt-dlp",
			Args:     []string{"-f", "best[height<=1080]", "--fixup", "warn", "-4", "https://example.com/video"},
			StartErr: errors.New("command not found"),
		}

		originalCreateCommand := mockExecutor.CreateCommandFunc
		mockExecutor.CreateCommandFunc = func(name string, args ...string) Command {
			return failingCmd
		}
		defer func() { mockExecutor.CreateCommandFunc = originalCreateCommand }()

		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)
		urlItem.Start()

		waitDone(t, urlItem)

		if urlItem.Stage() != StageNotStarted {
			t.Errorf("Expected stage StageNotStarted on start failure, got %v", urlItem.Stage())
		}
		if !errors.Is(urlItem.Error(), failingCmd.StartErr) {
			t.Errorf("Expected Err to be StartErr, got %v", urlItem.Error())
		}
	})

	t.Run("wait_error", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()

		// Pre-configure a command that starts but fails during wait
		failingCmd := &MockCommand{
			Name:         "yt-dlp",
			Args:         []string{"-f", "best[height<=1080]", "--fixup", "warn", "-4", "https://example.com/video"},
			StartErr:     nil,
			WaitErr:      errors.New("process failed"),
			waitDuration: 50 * time.Millisecond,
		}

		originalCreateCommand := mockExecutor.CreateCommandFunc
		mockExecutor.CreateCommandFunc = func(name string, args ...string) Command {
			return failingCmd
		}
		defer func() { mockExecutor.CreateCommandFunc = originalCreateCommand }()

		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)
		urlItem.Start()
		waitDone(t, urlItem)

		if urlItem.Stage() != StageError {
			t.Errorf("Expected stage StageError on wait failure, got %v", urlItem.Stage())
		}
		if !errors.Is(urlItem.Error(), failingCmd.WaitErr) {
			t.Errorf("Expected Err to be WaitErr, got %v", urlItem.Error())
		}
	})

	t.Run("successful_completion", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()

		// Pre-configure a command that completes successfully
		successCmd := &MockCommand{
			Name:         "yt-dlp",
			Args:         []string{"-f", "best[height<=1080]", "--fixup", "warn", "-4", "https://example.com/video"},
			StartErr:     nil,
			WaitErr:      nil,
			waitDuration: 50 * time.Millisecond,
		}

		originalCreateCommand := mockExecutor.CreateCommandFunc
		mockExecutor.CreateCommandFunc = func(name string, args ...string) Command {
			return successCmd
		}
		defer func() { mockExecutor.CreateCommandFunc = originalCreateCommand }()

		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)
		urlItem.Start()
		waitDone(t, urlItem)

		if urlItem.Stage() != StageCompleted {
			t.Errorf("Expected stage StageCompleted on success, got %v", urlItem.Stage())
		}

		if urlItem.StoppedAt.IsZero() {
			t.Error("StoppedAt should be set after completion")
		}
	})

	t.Run("scanner_error", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()
		cmd := &MockCommand{waitDuration: 10 * time.Millisecond}
		mockExecutor.CreateCommandFunc = func(name string, args ...string) Command {
			return &failingStdoutCommand{MockCommand: cmd}
		}

		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)
		urlItem.Start()
		waitDone(t, urlItem)

		if urlItem.Stage() != StageError {
			t.Errorf("Expected stage StageError on scanner failure, got %v", urlItem.Stage())
		}
		if urlItem.Error() == nil {
			t.Fatal("Expected Err to be set on scanner failure")
		}
	})
}

func waitDone(t *testing.T, u *UrlItem) {
	t.Helper()
	select {
	case <-u.done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for url item to finish")
	}
}

type failingReadCloser struct{}

func (failingReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingReadCloser) Close() error             { return nil }

type failingStdoutCommand struct {
	*MockCommand
}

func (c *failingStdoutCommand) StdoutPipe() (io.ReadCloser, error) {
	return failingReadCloser{}, nil
}

func TestUrlItem_StateTransition(t *testing.T) {

	t.Run("stage_progression", func(t *testing.T) {
		mockExecutor := NewMockCommandExecutor()
		urlItem := NewUrlItemEx("https://example.com/video", mockExecutor)

		stages := []DownloadStage{}
		stages = append(stages, urlItem.Stage())

		urlItem.Start()
		stages = append(stages, urlItem.Stage())

		waitDone(t, urlItem)

		urlItem.Stop()
		stages = append(stages, urlItem.Stage())

		expectedStages := []DownloadStage{
			StageNotStarted,
			StageDownloading,
			StageCompleted,
		}
		for i, expected := range expectedStages {
			if i >= len(stages) || stages[i] != expected {
				t.Errorf("Stage[%d]: expected '%s', got '%s'", i, expected, stages[i])
			}
		}
	})
}
