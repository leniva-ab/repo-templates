# repo-templates

Templates and the seed renderer for new `leniva-ab` repositories (SPEC §8.1).

## Layout

- `templates/<name>/template.yaml`: `description` and `requires` (a flow list such as `[base]`).
- Files ending in `.tmpl` are rendered with `text/template` (`.Owner`, `.Repo`, `.Year`, `.CodeOwners`, default `@aydabd`; `seed render -codeowners` overrides it) and lose the suffix. Every other file is copied byte for byte.
- Templates: `base`, `go`, `typescript`, `python`. Every template requires `base`. Choose at most one language template: `go`, `typescript` and `python` all write `mise.toml`, `mise.lock` and `Makefile`, so two of them collide and the render fails.
- The base `ci.yml` runs on pull requests (pr-policy and workflow-lint) and on push to `main` (workflow-lint and, once `IBROKER_URL` is set, `report`).
- `internal/render`: the renderer. It resolves `requires` (base first, each template once), rejects an unknown template or a path two templates both produce, and refuses an output directory that already has files.
- `.github/workflows/seed.yml`: reusable workflow that renders into one empty repository and pushes the first commit with an `org-admin` token.

## Use

```sh
go run ./cmd/seed render -templates base,go -owner leniva-ab -repo my-repo -out /path/to/new-dir
```

Exit code is 0 on success and 1 on any error (message on stderr).

## Develop

```sh
make lint test
go test ./internal/render -run TestRenderBaseGo -update   # refresh the golden directory
```

## Required checks (pending IDs)

`TestRenderBaseGo`, `TestRenderRequiresBaseFirst`, `TestRenderUnknownTemplate`, `TestRenderRefusesNonEmptyDir`, `TestRenderCollision`, `TestRenderDeterministic`, `TestRealTemplatesRender`, `TestRenderAcceptsEmptyExistingDir`, `TestRenderCopiesNonTemplatesVerbatim`, `TestRealCodeOwners`, `TestRenderRefusesSymlinks`, `TestRealBaseCIWorkflow`, `TestRealLanguageTemplatesShipLockfiles`.

## License

Apache-2.0, see [LICENSE](LICENSE).
