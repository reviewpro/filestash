all:
	make init
	make build

init:
	go get ./...
	go generate -x ./server/...

build:
	CGO_ENABLED=1 go build --tags "fts5 $(if $(filter true,$(STATIC)),static)" -o dist/filestash cmd/main.go

# Regression tests of the security fixes, run by docker/Dockerfile so a failing test fails the
# image build. -vet=off, for these packages only: the vendored upstream code does not pass
# go vet (non-constant format strings), which go test would otherwise run as a build step.
test:
	CGO_ENABLED=1 go test -vet=off -race -count=1 ./server/common/ ./server/middleware/ ./server/ctrl/
	CGO_ENABLED=1 go test -vet=off -count=1 ./server/plugin/ ./server/plugin/plg_image_c/ ./server/plugin/plg_editor_wopi/ ./server/plugin/plg_backend_sftp/

# Frontend regression tests (vitest + jsdom from public/package.json, after npm install).
test-frontend:
	cd public && npx vitest run
