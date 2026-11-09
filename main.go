// mitube: a lightweight, self-hosted video library for family memories.
//
//	mitube [serve]   start the web server (default)
//	mitube scan      index the library, generate thumbnails, then exit
//
// Configuration (flags override environment):
//
//	-library  MITUBE_LIBRARY  folder holding the videos   (default ./library)
//	-data     MITUBE_DATA     accounts, sessions, progress (default ./data)
//	-addr     MITUBE_ADDR     listen address               (default :8080)
//	          MITUBE_TRUST_PROXY=1  behind a reverse proxy: trust X-Forwarded-*
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/progress"
	"mitube/internal/server"
	"mitube/web"
)

func main() {
	libDir := flag.String("library", env("MITUBE_LIBRARY", "./library"), "library folder")
	dataDir := flag.String("data", env("MITUBE_DATA", "./data"), "data folder (accounts, progress)")
	addr := flag.String("addr", env("MITUBE_ADDR", ":8080"), "listen address")
	flag.Parse()

	lib, err := library.Open(*libDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		log.Fatal(err)
	}

	switch cmd := flag.Arg(0); cmd {
	case "scan":
		lib.Wait()
		log.Print("scan complete")
	case "", "serve":
		st, err := auth.Open(*dataDir)
		if err != nil {
			log.Fatal(err)
		}
		prog, err := progress.Open(*dataDir)
		if err != nil {
			log.Fatal(err)
		}
		if tok := st.SetupToken(); tok != "" {
			log.Printf("FIRST RUN: create the admin account at http://<this-server>%s/setup/%s", portOf(*addr), tok)
		}
		srv := &http.Server{
			Addr:              *addr,
			Handler:           server.New(lib, st, prog, web.Dist(), server.Options{TrustProxy: os.Getenv("MITUBE_TRUST_PROXY") == "1"}),
			ReadHeaderTimeout: 10 * time.Second,
		}
		log.Printf("mitube serving %s on %s", lib.Root, *addr)
		log.Fatal(srv.ListenAndServe())
	default:
		log.Fatalf("unknown command %q (use serve or scan)", cmd)
	}
}

func portOf(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 && addr[i+1:] != "80" {
		return addr[i:]
	}
	return ""
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}
