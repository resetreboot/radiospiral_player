//go:generate fyne bundle -o bundle.go res/icon.png
//go:generate fyne bundle -o bundle.go -append res/header.png
//go:generate fyne bundle -o bundle.go -append res/Michroma-Regular.ttf

/*
 * Copyright 2023 José Carlos Cuevas
 *
 * This file is part of RadioSpiral Player.
 * RadioSpiral Player is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * RadioSpiral Player is distributed in the hope that it will be useful, but WITHOUT ANY
 * WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
 * PARTICULAR PURPOSE. See the GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License along with
 * RadioSpiral Player. If not, see <https://www.gnu.org/licenses/>.
 *
 */

package main

/*
 * This app is basically using ffmpeg to read the stream, so we don't have to deal with
 * complicated streaming stuff when there's usually a perfectly working program that will
 * do this better than we can ever do.
 *
 * We use the Oto library (multiplatform!) to send the raw WAV data from ffmpeg to the audio
 * system of the OS
 *
 * We keep control of oto and ffmpeg through the StreamPlayer object. We use pipe of stderr
 * to read the text output of ffmpeg and watch for stream title changes, indside a goroutine
 *
 * There is also a goroutine that checks the broadcast information every ten minutes, updates
 * the GUI with the currently playing information and also the next show coming up.
 */

import (
	"bufio"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
)

// Enums and constants
const MAX_CHARS = 36
const COVER_WIDTH = 260
const COVER_HEIGHT = 260

const (
	Loading int = iota
	Playing
	Stopped
)

// App status information goes into this struct
type AppStatus struct {
	AppRunning             bool
	Stations               []StationInfo
	CurrentStation         StationInfo
	StreamPlayer           StreamPlayer
	CurrentSong            string
	CurrentSongScrollIndex int
	PlayStatus             int
}

// helper
func check(err error) {
	if err != nil {
		log.Panic(err)
	}
}

func initLogging() (*os.File, error) {
	// Use home app data directory instead of CWD
	homeDir, _ := os.UserHomeDir()
	logPath := filepath.Join(homeDir, ".local/share/radiospiral", "radiospiral.log")

	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	log.SetOutput(file)
	return file, nil
}

func main() {
	// Create the main App struct to hold all the necessary data that
	// we need to keep the app status shared
	appStatus := AppStatus{}

	// Logfile
	var logFile *os.File

	appStatus.AppRunning = true

	PLAYER_CMD := "ffmpeg"

	if runtime.GOOS == "windows" {
		log.Println("Detected Windows")
		ex, err := os.Executable()
		if err != nil {
			log.Fatal("Couldn't get executable path")
		}
		exPath := filepath.Dir(ex)
		PLAYER_CMD = filepath.Join(exPath, "ffmpeg.exe")
	}

	// Command line arguments parsing
	loggingToFilePtr := flag.Bool("log", false, "Create a log file")
	testStation := flag.Bool("test", false, "")

	flag.Parse()

	var err error

	if *loggingToFilePtr {
		logFile, err = initLogging()
		if err != nil {
			fmt.Println("WARNING: Couldn't create the log file")
		}
	}

	log.Println("Starting the app")

	log.Println("Fetching the stations configuration")
	appStatus.Stations, err = fetchStations(*testStation)
	check(err)

	appStatus.CurrentStation = appStatus.Stations[0]

	// Create the status channel, to read from StreamPlayer and the pipe to send commands to it
	// pipe_chan := make(chan io.ReadCloser)

	// Create our StreamPlayer instance
	appStatus.StreamPlayer = StreamPlayer{player_name: PLAYER_CMD}

	// Create our app and window
	app := app.New()
	app.Settings().SetTheme(&radioSpiralTheme{})
	window := app.NewWindow("RadioSpiral Player")
	aboutWindow := app.NewWindow("About RadioSpiral")

	// Album cover section
	radioSpiralCanvas := canvas.NewImageFromResource(resourceIconPng)
	// Placeholder avatar, from the canvas, to restore it should we need it
	radioSpiralAvatar := radioSpiralCanvas.Image
	radioSpiralCanvas.SetMinSize(fyne.NewSize(COVER_WIDTH, COVER_HEIGHT))
	albumCard := newAlbumCard("NOW PLAYING", "", radioSpiralCanvas)

	playButton, err := createMainWindow(window, aboutWindow, albumCard, &appStatus)

	if err != nil {
		log.Fatal("Couldn't create main window")
	}

	// Keep the status of the player
	appStatus.PlayStatus = Stopped

	// Process the output of ffmpeg here in a separate goroutine
	go func() {
		var scanner *bufio.Scanner
		for {
			if appStatus.StreamPlayer.out != nil {
				scanner = bufio.NewScanner(appStatus.StreamPlayer.out)
			} else {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			for scanner.Scan() {
				line := scanner.Text()
				// Log, if enabled, the output of StreamPlayer
				if *loggingToFilePtr {
					log.Print("[" + appStatus.StreamPlayer.player_name + "] " + line)
				}
				if strings.Contains(line, "Output #0") {
					appStatus.PlayStatus = Playing
					playButton.SetText("")
				}
				// Check if there's an updated title and reflect it on the
				// GUI
				if strings.Contains(line, "StreamTitle: ") {
					log.Println("Found new stream title, updating GUI")
					log.Println(line)
					err := updateTitle(&appStatus, albumCard, radioSpiralAvatar)
					if err != nil {
						log.Println("Error updating the title")
						log.Println(err)
					}
				}
			}
			if err := scanner.Err(); err != nil {
				log.Println("FFMpeg stream not ready or ended. Waiting before restarting")
				time.Sleep(200 * time.Millisecond)
				scanner = bufio.NewScanner(appStatus.StreamPlayer.out)
			}
		}
	}()

	// This small go routine will scroll the song title on the card if it is longer than MAX_CHARS
	go func() {
		forwardDir := true
		loops := 0
		for {
			if !appStatus.AppRunning {
				break
			}
			time.Sleep(400 * time.Millisecond)
			// We need to convert the title from string to runes so Unicode doesn't ruin the
			// scrolling effect
			currentSong := []rune(appStatus.CurrentSong)
			if len(currentSong) > MAX_CHARS {
				topIndex := len(currentSong) - MAX_CHARS
				if forwardDir {
					appStatus.CurrentSongScrollIndex += 1
					if appStatus.CurrentSongScrollIndex > topIndex {
						appStatus.CurrentSongScrollIndex = topIndex
						time.Sleep(1 * time.Second)
						forwardDir = false
					}
				} else {
					appStatus.CurrentSongScrollIndex -= 1
					if appStatus.CurrentSongScrollIndex < 0 {
						appStatus.CurrentSongScrollIndex = 0
						time.Sleep(1 * time.Second)
						forwardDir = true
					}
				}
				// Grab the slice from the runes
				scrolledTitle := string(currentSong[appStatus.CurrentSongScrollIndex : appStatus.CurrentSongScrollIndex+MAX_CHARS])
				albumCard.SetSubTitle(scrolledTitle)
			} else {
				appStatus.CurrentSongScrollIndex = 0
			}

			loops += 1

			if loops > 30 && appStatus.StreamPlayer.IsPlaying() {
				loops = 0
				err := updateTitle(&appStatus, albumCard, radioSpiralAvatar)
				if err != nil {
					log.Println("Error updating the title")
					log.Println(err)
				}
			}
		}
	}()

	// If the window is closed, clean all stuff
	window.SetOnClosed(func() {
		// Make sure we stop the player
		if appStatus.StreamPlayer.IsPlaying() {
			appStatus.StreamPlayer.Stop()
		}
		// Give it some time to stop
		time.Sleep(100 * time.Millisecond)
		appStatus.StreamPlayer.Close()
		// And to close properly
		time.Sleep(100 * time.Millisecond)
		appStatus.AppRunning = false
		if logFile != nil {
			defer logFile.Close()
		}
	})

	// Showtime!
	window.ShowAndRun()
}

func updateTitle(appStatus *AppStatus, albumCard *AlbumCard, radioSpiralAvatar image.Image) error {
	log.Println("Updating title from AC")
	stationData, err := queryStation(appStatus.CurrentStation)
	if err != nil {
		log.Println("Received error")
		return err
	}

	apiTitle := stationData.NowPlaying.Song.Artist + " - " + stationData.NowPlaying.Song.Title

	// If there's no change, there's no need to update the title
	if appStatus.CurrentSong == apiTitle {
		return nil
	}

	log.Println("New title, updating")

	appStatus.CurrentSong = apiTitle

	appStatus.CurrentSongScrollIndex = 0
	albumCard.SetSubTitle(fmt.Sprintf("%.*s", MAX_CHARS, appStatus.CurrentSong))

	// Cover art retrieval
	var coverArtURL string
	if stationData.Live.IsLive {
		log.Printf("Received %s as art", stationData.Live.Art)
		albumCard.SetTitle("LIVE SHOW")
		coverArtURL = stationData.Live.Art
	} else {
		log.Printf("Received %s as art", stationData.NowPlaying.Song.Art)
		albumCard.SetTitle("NOW PLAYING")
		coverArtURL = stationData.NowPlaying.Song.Art
	}

	if len(coverArtURL) > 0 {
		log.Println("Fetching album art")
		albumImg := loadImageURL(coverArtURL)
		albumCanvas := canvas.NewImageFromImage(albumImg)
		albumCanvas.SetMinSize(fyne.NewSize(COVER_WIDTH, COVER_HEIGHT))
		albumCard.SetContent(albumCanvas)
	} else {
		albumCanvas := canvas.NewImageFromImage(radioSpiralAvatar)
		albumCanvas.SetMinSize(fyne.NewSize(COVER_WIDTH, COVER_HEIGHT))
		albumCard.SetContent(albumCanvas)
	}

	return nil
}
