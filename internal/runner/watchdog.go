package runner

import (
	"log"

	"github.com/fsnotify/fsnotify"
)

type WatchEvent func(fname string) error

func watchFile(fname string, callback WatchEvent) (watcher *fsnotify.Watcher, err error) {
	watcher, err = fsnotify.NewWatcher()
	if err != nil {
		return
	}
	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&fsnotify.Write == fsnotify.Write {
					if err := callback(fname); err != nil {
						log.Println("err", err)
					}
				}
			case _, ok := <-watcher.Errors:
				// ignore errors for now, but stop once the watcher is closed
				if !ok {
					return
				}
			}
		}
	}()

	err = watcher.Add(fname)
	return
}
