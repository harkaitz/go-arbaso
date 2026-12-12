.POSIX: # POSIX Makefile, use make,gmake,pdpmake,bmake
.SUFFIXES:
.PHONY: all clean install check

PROJECT    =arbaso
VERSION    =1.0.0
PREFIX     =/usr/local
TOOLCHAINS =noarch
BUILDDIR  ?=.build
EXE        =$(HOMEDRIVE:C:=.exe)
DESTDIR    =$(HOMEDRIVE)


all:
clean:
install:
check:
## -- BLOCK:agents --
install: install-ai
install-ai:
	install -d $(DESTDIR)$(PREFIX)/share/mcpshell
	install -m644 pkg/mcpshell/* $(DESTDIR)$(PREFIX)/share/mcpshell
## -- BLOCK:agents --
## -- BLOCK:go --
.PHONY: all-go install-go clean-go $(BUILDDIR)/arbaso$(EXE)
all: all-go
install: install-go
clean: clean-go
all-go: $(BUILDDIR)/arbaso$(EXE)
install-go:
	install -d $(DESTDIR)$(PREFIX)/bin
	install -c -m 755 $(BUILDDIR)/arbaso$(EXE) $(DESTDIR)$(PREFIX)/bin
clean-go:
	rm -f $(BUILDDIR)/arbaso$(EXE)
##
$(BUILDDIR)/arbaso$(EXE): $(GO_DEPS)
	mkdir -p $(BUILDDIR)
	go build -o $@ $(GO_CONF) ./cmd/arbaso
## -- BLOCK:go --
## -- BLOCK:man --
install: install-man
install-man:
	mkdir -p $(DESTDIR)$(PREFIX)/share/man/man1
	cp ./arbaso.1 $(DESTDIR)$(PREFIX)/share/man/man1
## -- BLOCK:man --
