package ui

import (
	"bufio"
	"bytes"
	"io"
	"regexp"
	"time"

	"github.com/blckfalcon/go-ytdlp-mngr/internal/url"
	"github.com/rivo/tview"
)

type LogsView struct {
	name   string
	root   *tview.Grid
	title  *tview.TextView
	log    *tview.TextView
	active bool
}

func (l *LogsView) setLogText(item *url.UrlItem) {
	if item.Recording != url.StageDownloading {
		l.SetLogMessage("yt-dlp is done")
		return
	}

	item.Logging = true
	buffer1 := bytes.Buffer{}
	buffer2 := bytes.Buffer{}
	donePipeInLog := make(chan bool, 1)
	donePipeErrLog := make(chan bool, 1)

	readFromPipe := func(done <-chan bool, data chan []byte, writer io.Writer) {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case d := <-data:
				r := bytes.NewReader(d)
				scanner := bufio.NewScanner(r)
				for scanner.Scan() {
					ansiRe := regexp.MustCompile(`\x1b[^m]*m`)
					controlRe := regexp.MustCompile(`[\x00-\x1f\x7f]`)
					line := scanner.Text()
					line = ansiRe.ReplaceAllString(line, "")
					line = controlRe.ReplaceAllString(line, "")
					line = line + "\n"
					_, err := writer.Write([]byte(line))
					if err != nil {
						return
					}
				}
			case <-ticker.C:
				continue
			}
		}
	}
	go readFromPipe(donePipeInLog, item.StdoutBuf, &buffer1)
	go readFromPipe(donePipeErrLog, item.StderrBuf, &buffer2)

	go func() {
		for {
			if item.Recording != url.StageDownloading || !l.active {
				close(donePipeInLog)
				close(donePipeErrLog)
				item.Logging = false
				l.SetLogMessage("yt-dlp is done")
				return
			}
			log := buffer1.String() + buffer2.String()
			l.log.SetText(log)
			time.Sleep(200 * time.Millisecond)
		}
	}()
}

func (l *LogsView) SetLogMessage(msg string) {
	l.log.Clear()
	l.log.SetText(msg)
}
