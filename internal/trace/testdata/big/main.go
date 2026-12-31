// big does a bit of many things, to compare the recorder with Go's coverage counters.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"
)

type item struct {
	Name string
	N    int
	Tags []string
}

func main() {
	flag.Parse()
	items := []item{{"b", 2, []string{"x"}}, {"a", 1, nil}}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.Name, b.Name) })
	j, _ := json.MarshalIndent(items, "", " ")
	var back []item
	json.Unmarshal(j, &back)
	x, _ := xml.Marshal(back[0])
	template.Must(template.New("t").Funcs(template.FuncMap{"up": strings.ToUpper}).
		Parse("{{range .}}{{up .Name}}={{.N}} {{end}}\n")).Execute(io.Discard, back)
	re := regexp.MustCompile(`(\w+)=(\d+)`)
	m := re.FindAllStringSubmatch("a=1 b=2", -1)
	var zb bytes.Buffer
	z := gzip.NewWriter(&zb)
	tw := tar.NewWriter(z)
	tw.WriteHeader(&tar.Header{Name: "f", Size: int64(len(x)), Mode: 0o644, ModTime: time.Unix(0, 0)})
	tw.Write(x)
	tw.Close()
	z.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%x", sha256.Sum256(zb.Bytes()))
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", s.URL, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	f := new(big.Int).Exp(big.NewInt(3), big.NewInt(300), nil)
	fmt.Fprintln(os.Stdout, "result", len(m), len(body), len(f.String()))
}
