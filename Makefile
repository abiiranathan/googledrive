BINARY=googledrive
GO_SRCS=cmd/main.go

.PHONY: all
all: build

.PHONY: build
build:
	go build -ldflags='-w -s -extldflags="-static"' -o $(BINARY) $(GO_SRCS)

.PHONY: clean
clean:
	rm -f $(BINARY)