SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

.PHONY: lint test

lint:
	uv run ruff check .

test:
	uv run pytest
