ROLE := launcher
.PHONY: build test test-standalone-layout test-brewctl-smoke
build:
	go build -o bin/cofiswarm-launcher ./cmd/cofiswarm-launcher
	go build -o bin/cofiswarm-configure ./cmd/cofiswarm-configure
test: build test-go test-standalone-layout test-configure-gate test-brewctl-smoke
test-go:
	go test ./...
test-standalone-layout:
	./test/scripts/assert-layout.sh $(ROLE)
test-configure-gate:
	./test/scripts/test-configure-gate.sh
test-brewctl-smoke:
	./test/scripts/test-brewctl-smoke.sh
