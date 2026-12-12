.PHONY: all

BUILDDIR  ?=../.build
EXE        =$(HOMEDRIVE:C:=.exe)
GEDS       =domingo_ezama_aguirre.ged josefa_arrizavalaga_querejeta.ged carlos_ii.ged


all: $(GEDS)

domingo_ezama_aguirre.ged:
	$(BUILDDIR)/arbaso$(EXE) -c domingo_ezama_aguirre.json familysearch
josefa_arrizavalaga_querejeta.ged:
	$(BUILDDIR)/arbaso$(EXE) -c josefa_arrizavalaga_querejeta.json familysearch
carlos_ii.ged:
	$(BUILDDIR)/arbaso$(EXE) -c carlos_ii.json familysearch
