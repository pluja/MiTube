// Geonames rebuilds internal/places/places.tsv.gz, the offline town list,
// from GeoNames (https://www.geonames.org, CC BY 4.0): every town over
// 15,000 people, leaving out city districts.
//
//	go run ./scripts/geonames
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

const base = "https://download.geonames.org/export/dump/"

func main() {
	countries := map[string]string{}
	for _, line := range strings.Split(string(fetch("countryInfo.txt")), "\n") {
		if f := strings.Split(line, "\t"); len(f) > 4 && !strings.HasPrefix(line, "#") {
			countries[f[0]] = f[4]
		}
	}
	cities := fetch("cities15000.zip")
	zr, err := zip.NewReader(bytes.NewReader(cities), int64(len(cities)))
	check(err)
	f, err := zr.File[0].Open()
	check(err)

	var out bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		if len(c) < 15 { // GeoNames rows have 19 columns; a short line is damage
			continue
		}
		if c[7] == "PPLX" { // a district of a city: "Barcelona" says more than "Eixample"
			continue
		}
		// name, latitude, longitude, country, thousands of people: ~100 m
		// and rough sizes are plenty, and keep the file small.
		lat, _ := strconv.ParseFloat(c[4], 64)
		lon, _ := strconv.ParseFloat(c[5], 64)
		people, _ := strconv.Atoi(c[14])
		fmt.Fprintf(gz, "%s\t%.3f\t%.3f\t%s\t%d\n", c[1], lat, lon, countries[c[8]], people/1000)
		n++
	}
	check(sc.Err())
	check(gz.Close())
	check(os.WriteFile("internal/places/places.tsv.gz", out.Bytes(), 0o644))
	log.Printf("wrote %d places (%d KB)", n, out.Len()/1024)
}

func fetch(name string) []byte {
	res, err := http.Get(base + name)
	check(err)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		log.Fatalf("%s: %s", name, res.Status)
	}
	b, err := io.ReadAll(res.Body)
	check(err)
	return b
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
