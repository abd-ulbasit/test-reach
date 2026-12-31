package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(p string) string {
	b, err := os.ReadFile(p)
	must(err)
	return string(b)
}

func main() {
	d := os.Args[1]
	out := read(d + "/plain")
	_, err := os.Open(d + "/nothere")
	out += fmt.Sprint(os.IsNotExist(err))
	os.Stat(d + "/statonly")
	es, err := os.ReadDir(d + "/folder")
	must(err)
	out += fmt.Sprint(len(es))
	f, err := os.Open(d + "/openedfolder")
	must(err)
	f.Close()
	// A link the program makes itself and then removes.
	must(os.Symlink("plain", d+"/mylink"))
	out += read(d + "/mylink")
	must(os.Remove(d + "/mylink"))
	// A link that was there before.
	out += read(d + "/oldlink")
	must(os.Chdir(filepath.Join(d, "folder")))
	out += read("rel")
	must(os.WriteFile(d+"/new", []byte("made"), 0o644))
	out += read(d + "/new")
	must(os.Rename(d+"/new", d+"/victim"))
	out += read(d + "/victim")
	must(os.Mkdir(d+"/newdir", 0o755))
	out += read("/proc/self/comm")[:0]
	exe, _ := os.Readlink("/proc/self/exe")
	out += fmt.Sprint(exe != "")
	out += read(d + "/ignored/x")
	// Names relative to a folder descriptor.
	root, err := os.OpenRoot(d + "/tree")
	must(err)
	f, err = root.Open("in/leaf")
	must(err)
	f.Close()
	root.Close()
	must(os.RemoveAll(d + "/tree"))
	fmt.Println("result", len(out))
}
