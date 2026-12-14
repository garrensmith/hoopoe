BIN ?= $(HOME)/go/bin/hoopoe

.PHONY: build test install uninstall

build:
	go build -o hoopoe .

test:
	go test ./...

install:
	go build -o $(BIN) .
	$(BIN) skill install

# Leaves the lists in ~/.hoopoe alone.
uninstall:
	rm -f $(BIN)
	rm -rf $(HOME)/.claude/skills/hoopoe
