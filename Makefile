SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

.PHONY: lint test

lint:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet ./...
	actionlint .github/workflows/*.yml

test:
	go test -race ./...
