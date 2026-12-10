// mitube: a lightweight, self-hosted video library for family memories.
//
//	mitube [serve]               start the web server (default)
//	mitube scan                  index the library, make thumbnails, then exit
//	mitube reset-password NAME   print a one-hour password reset link
//	                             (for when the only admin is locked out)
//	mitube version               print the version
//
// Configuration (flags override environment):
//
//	-library  MITUBE_LIBRARY  folder holding the videos    (default ./library)
//	-data     MITUBE_DATA     accounts, sessions, progress, tasks (default ./data)
//	-sources  MITUBE_SOURCES  each subfolder is a read-only source (default ./sources)
//	-addr     MITUBE_ADDR     listen address               (default :8080)
//	          MITUBE_TRUST_PROXY=1  behind a reverse proxy: trust X-Forwarded-*
//	          MITUBE_TRANSCODE=off  never make browser-friendly or smaller copies
//	          MITUBE_LANGUAGE=es    generated titles and occasions in es, ca, it, fr, de or pt (default en)
//	          MITUBE_HEMISPHERE=south  summer is December to March
//
// Optional AI, through OpenAI-compatible APIs (local or cloud):
//
//	MITUBE_TRANSCRIPTION_API_ENDPOINT  speech-to-text for subtitles, e.g. http://whisper:8000/v1
//	MITUBE_TRANSCRIPTION_API_KEY       its API key, if it needs one
//	MITUBE_TRANSCRIPTION_API_MODEL     e.g. whisper-1 (default), large-v3-turbo
//	MITUBE_TRANSCRIPTION_LANGUAGES     the languages spoken in your videos, e.g. es,ca,en
//	MITUBE_LLM_ENDPOINT                a vision language model for suggested titles, e.g. http://ollama:11434/v1
//	MITUBE_LLM_KEY                     its API key, if it needs one
//	MITUBE_LLM_MODEL                   a model that understands images, e.g. qwen2.5vl:7b, gemma3:12b
//
// Optional face recognition, through Immich's machine-learning service (an
// Immich install's own, or one next to MiTube):
//
//	MITUBE_FACES_ENDPOINT              Immich's machine-learning service, e.g. http://immich-machine-learning:3003
//	MITUBE_FACES_MODEL                 its face model (default buffalo_l, Immich's default)
//	MITUBE_SEARCH_MODEL                a CLIP model, to search by what's in the pictures with the
//	                                   same service, e.g. XLM-Roberta-Large-ViT-H-14__frozen_laion5b_s13b_b90k
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"mitube/internal/ai"
	"mitube/internal/auth"
	"mitube/internal/calendar"
	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/picsearch"
	"mitube/internal/playlists"
	"mitube/internal/progress"
	"mitube/internal/server"
	"mitube/internal/social"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/tasks"
	"mitube/web"
)

// version is set when a release is built: -ldflags "-X main.version=1.2.0".
var version = "dev"

var (
	libDir  = flag.String("library", env("MITUBE_LIBRARY", "./library"), "library folder")
	dataDir = flag.String("data", env("MITUBE_DATA", "./data"), "data folder (accounts, progress)")
	srcDir  = flag.String("sources", env("MITUBE_SOURCES", "./sources"), "folder of read-only sources")
	addr    = flag.String("addr", env("MITUBE_ADDR", ":8080"), "listen address")
)

func main() {
	flag.Parse()
	switch cmd := flag.Arg(0); cmd {
	case "", "serve":
		serve()
	case "scan":
		lib := openLibrary()
		if err := lib.Scan(); err != nil {
			log.Fatal(err)
		}
		lib.Wait()
		log.Print("scan complete")
	case "reset-password":
		resetPassword(strings.Join(flag.Args()[1:], " "))
	case "version":
		fmt.Println(version)
	default:
		log.Fatalf("unknown command %q (use serve, scan, reset-password or version)", cmd)
	}
}

func openLibrary() *library.Library {
	calendar.Southern = os.Getenv("MITUBE_HEMISPHERE") == "south"
	lib := must(library.Open(*libDir, library.Options{
		Transcode: os.Getenv("MITUBE_TRANSCODE") != "off", Sources: *srcDir, Data: *dataDir,
		Language: os.Getenv("MITUBE_LANGUAGE"),
	}))
	lib.CleanUploads()
	return lib
}

func serve() {
	lib := openLibrary()
	st := must(auth.Open(*dataDir))
	prog := must(progress.Open(*dataDir))
	pls := must(playlists.Open(lib.Root))
	ppl := must(people.Open(lib.Root))
	if tok := st.SetupToken(); tok != "" {
		log.Printf("FIRST RUN: create the admin account at %s/setup/%s", baseURL(), tok)
	}
	speech := ai.Endpoint{
		URL:   os.Getenv("MITUBE_TRANSCRIPTION_API_ENDPOINT"),
		Key:   os.Getenv("MITUBE_TRANSCRIPTION_API_KEY"),
		Model: env("MITUBE_TRANSCRIPTION_API_MODEL", "whisper-1"),
	}
	languages := strings.FieldsFunc(strings.ToLower(os.Getenv("MITUBE_TRANSCRIPTION_LANGUAGES")), func(r rune) bool { return r == ',' || r == ' ' })
	vision := ai.Endpoint{
		URL:   os.Getenv("MITUBE_LLM_ENDPOINT"),
		Key:   os.Getenv("MITUBE_LLM_KEY"),
		Model: os.Getenv("MITUBE_LLM_MODEL"),
	}
	if vision.Enabled() && vision.Model == "" {
		log.Fatal("MITUBE_LLM_MODEL is needed with MITUBE_LLM_ENDPOINT (a model that understands images)")
	}
	faceAPI := ai.Endpoint{URL: os.Getenv("MITUBE_FACES_ENDPOINT"), Model: env("MITUBE_FACES_MODEL", "buffalo_l")}
	faceService := faces.New(lib, faceAPI, ppl.Birthdays)
	searchAPI := must(searchEndpoint(faceAPI.URL, os.Getenv("MITUBE_SEARCH_MODEL")))
	pictures := must(picsearch.New(lib, searchAPI, filepath.Join(*dataDir, "search")))
	waiting := must(suggest.OpenWaiting(filepath.Join(*dataDir, "suggestions.json")))
	deps := server.Deps{Library: lib, Auth: st, Social: social.NewStore(), Progress: prog, Playlists: pls, People: ppl,
		Subtitles: subtitles.New(lib, speech, languages), Faces: faceService, Pictures: pictures, Web: web.Dist(),
		Suggest: suggest.New(lib, vision, lib.Language(), faceService.Likenesses, ppl.Birthdays, waiting),
		Tasks:   must(tasks.Open(filepath.Join(*dataDir, "tasks.json")))}
	h := server.New(deps, server.Options{TrustProxy: os.Getenv("MITUBE_TRUST_PROXY") == "1"})
	// Serve right away; a big library on a slow disk can take minutes to scan.
	go func() {
		if err := h.Scan(); err != nil {
			log.Printf("library: scan failed: %v", err)
		}
	}()
	srv := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	srv.RegisterOnShutdown(h.CloseStreams)
	stopped, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("mitube %s serving %s on %s", version, lib.Root, *addr)
	<-stopped.Done()
	log.Print("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	if err := h.Close(); err != nil {
		log.Printf("tasks: %v", err)
	}
}

// searchEndpoint: search by pictures is off without a model, and uses the
// face service's address.
func searchEndpoint(facesURL, model string) (ai.Endpoint, error) {
	switch {
	case model == "":
		return ai.Endpoint{}, nil
	case facesURL == "":
		return ai.Endpoint{}, errors.New("MITUBE_SEARCH_MODEL needs MITUBE_FACES_ENDPOINT: pictures are searched with the same Immich machine-learning service")
	}
	return ai.Endpoint{URL: facesURL, Model: model}, nil
}

func resetPassword(name string) {
	if name == "" {
		log.Fatal("usage: mitube reset-password NAME")
	}
	tok := must(auth.CreateRecovery(*dataDir, name))
	fmt.Printf("Open this within the next hour to choose a new password:\n\n  %s/join/%s\n\n", baseURL(), tok)
}

// baseURL is a hint for log messages; the real host name isn't known here.
func baseURL() string {
	port := ""
	if i := strings.LastIndex(*addr, ":"); i >= 0 && (*addr)[i+1:] != "80" {
		port = (*addr)[i:]
	}
	return "http://<this-server>" + port
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// env is the setting, or def if it's unset or empty: a compose file's
// ${VAR} leaves an empty value behind.
func env(key, def string) string { return cmp.Or(os.Getenv(key), def) }
