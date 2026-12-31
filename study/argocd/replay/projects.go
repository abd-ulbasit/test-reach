package main

import (
	"fmt"
	"strings"
)

// programs tells for the first part of a test name which program holds the test. Argo CD has one
// test program and its test names have no such part. etcd has two, and a test is named
// "e2e/TestX" or "common/TestX", as study/etcd/record.sh names it.
type programs map[string]string

var projects = map[string]programs{
	"argocd": {"": "github.com/argoproj/argo-cd/v3/test/e2e.test"},
	"etcd":   {"e2e": "go.etcd.io/etcd/tests/v3/e2e.test", "common": "go.etcd.io/etcd/tests/v3/common.test"},
}

// prefix is the part of a test name that says which program holds it.
func prefix(test string) string {
	p, _, found := strings.Cut(test, "/")
	if !found {
		return ""
	}
	return p
}

// cover refuses a test whose program is not known. A name of another study would otherwise count
// as one that Go's cache can never keep.
func (p programs) cover(tests []string) error {
	for _, t := range tests {
		if p[prefix(t)] == "" {
			return fmt.Errorf("no test program is known for the test %q", t)
		}
	}
	return nil
}

// column is the head of the extra column of sums.tsv. Where there is one test program, the word
// in "gocache" says it all.
func (p programs) column() string {
	if len(p) > 1 {
		return "\tgocache_s"
	}
	return ""
}
