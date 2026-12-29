package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/mcp"
	"github.com/AbuDergham/Athar/internal/registry"
)

// runMCP is athar --mcp: an AI agent starts it and asks it to search the
// archive. Standard output belongs to the protocol; messages for people go to
// standard error, which agents keep in their logs.
func runMCP(opts options, dataDir string, sys *system) int {
	db, err := archive.OpenReadOnly(filepath.Join(dataDir, archiveName))
	if err != nil {
		return sys.fatal(opts, err)
	}
	defer db.Close()
	names := map[string]string{}
	for _, a := range registry.All() {
		names[a.ID()] = a.Name()
	}
	s := &mcp.Server{DB: db, Version: strings.TrimPrefix(version, "v"), AllProjects: opts.allProjects,
		AgentName: func(id string) string {
			if n := names[id]; n != "" {
				return n
			}
			return id
		}}
	if !opts.allProjects {
		cwd, err := os.Getwd()
		if err != nil {
			return sys.fatal(opts, err)
		}
		s.Project = db.ProjectOf(cwd)
	}
	if err := s.Serve(sys.stdin, sys.stdout); err != nil {
		return sys.fatal(opts, err)
	}
	return 0
}
