# What a change needs: make check. The safety test: make bench.
.PHONY: check lint test mutate

check: lint test mutate

# The recorder is Linux only, so it is always checked for both processors, whatever this machine is.
lint:
	@files=$$(gofmt -l cmd internal bench scripts); if [ -n "$$files" ]; then echo "not formatted: $$files"; exit 1; fi
	GOOS=linux GOARCH=arm64 go vet ./...
	GOOS=linux GOARCH=amd64 go vet ./...

PKG ?= ./...
test:
	go test -count=1 -timeout 20m $(PKG)
	python3 study/argocd/older_test.py
	python3 study/argocd/net_test.py
	python3 study/argocd/sum_test.py
	python3 study/argocd/later_files_test.py

# Breaks the rule in small ways and expects a test to notice each one.
mutate:
	go run scripts/mutate.go -pkg internal/rule

# The safety benchmark. See bench/bench.sh. FAKE=skip|run|truth judges a stand-in instead of reach.
.PHONY: bench bench-full bench-flaky bench-merge

BENCH_MEM ?= 2g
BENCH_CPUS ?= 3
BENCH_ENV = -e FAKE -e SEED -e ROUND -e ROUNDS -e PAR -e PART -e PARTS -e ARGS
export FAKE SEED ROUND ROUNDS PAR PART PARTS ARGS

ifeq ($(shell uname -s),Linux)
BENCH_RUN = bench/bench.sh
else
# Linux is needed for the recorder, so elsewhere everything runs in one container.
BENCH_RUN = docker run --rm --name reach-bench --memory $(BENCH_MEM) --cpus $(BENCH_CPUS) --cap-add SYS_PTRACE \
	-v "$(CURDIR):/src" -v reach-bench-gocache:/root/.cache/go-build -v reach-bench-gomod:/go/pkg/mod \
	-v reach-bench-work:/work -e BENCH_WORK=/work -e GOTOOLCHAIN=go1.27.5 $(BENCH_ENV) -w /src \
	golang:1.26-trixie bench/bench.sh
endif

bench:
	$(BENCH_RUN) quick

bench-full:
	$(BENCH_RUN) full

bench-flaky:
	$(BENCH_RUN) flaky

bench-merge:
	$(BENCH_RUN) merge
