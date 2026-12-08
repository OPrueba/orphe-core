.PHONY: all build-all build-local build-linux-arm64 build-linux-amd64 \
	build-console-darwin-arm64 build-console-darwin-amd64 \
	build-console-windows-amd64 build-console-windows-arm64 \
	build-console-all clean

DIST_DIR := dist
LDFLAGS  := -s -w

all: build-linux-arm64

build-all: build-linux-arm64 build-console-all

build-local:
	@mkdir -p $(DIST_DIR)/local
	go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/local/router-agent ./cmd/router-agent
	go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/local/console-ui ./cmd/console-ui

build-linux-arm64:
	@mkdir -p $(DIST_DIR)/linux-arm64
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/linux-arm64/router-agent ./cmd/router-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/linux-arm64/console-ui ./cmd/console-ui
	@ls -lh $(DIST_DIR)/linux-arm64/

build-linux-mipsle:
	@mkdir -p $(DIST_DIR)/linux-mipsle
	CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/linux-mipsle/router-agent ./cmd/router-agent
	@ls -lh $(DIST_DIR)/linux-mipsle/

compress-upx:
	@command -v upx >/dev/null 2>&1 || { echo "upx not found" >&2; exit 2; }
	@for f in $(DIST_DIR)/linux-arm64/router-agent $(DIST_DIR)/linux-mipsle/router-agent; do \
		[ -f "$$f" ] || continue; \
		cp "$$f" "$$f.upx" && upx --best --lzma "$$f.upx"; \
	done

build-linux-amd64:
	@mkdir -p $(DIST_DIR)/linux-amd64
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/linux-amd64/router-agent ./cmd/router-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/linux-amd64/console-ui ./cmd/console-ui
	@ls -lh $(DIST_DIR)/linux-amd64/

build-console-darwin-arm64:
	@mkdir -p $(DIST_DIR)/darwin-arm64
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/darwin-arm64/console-ui ./cmd/console-ui
	@ls -lh $(DIST_DIR)/darwin-arm64/

build-console-darwin-amd64:
	@mkdir -p $(DIST_DIR)/darwin-amd64
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/darwin-amd64/console-ui ./cmd/console-ui
	@ls -lh $(DIST_DIR)/darwin-amd64/

build-console-windows-amd64:
	@mkdir -p $(DIST_DIR)/windows-amd64
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/windows-amd64/console-ui.exe ./cmd/console-ui
	@ls -lh $(DIST_DIR)/windows-amd64/

build-console-windows-arm64:
	@mkdir -p $(DIST_DIR)/windows-arm64
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o $(DIST_DIR)/windows-arm64/console-ui.exe ./cmd/console-ui
	@ls -lh $(DIST_DIR)/windows-arm64/

build-console-all: build-linux-arm64 build-linux-amd64 build-console-darwin-arm64 build-console-darwin-amd64 build-console-windows-amd64 build-console-windows-arm64

clean:
	rm -rf $(DIST_DIR)
