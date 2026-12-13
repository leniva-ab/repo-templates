// Command seed renders repo-templates templates into a new directory.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/leniva-ab/repo-templates/internal/render"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] != "render" {
		return fmt.Errorf("usage: seed render -templates base,go -owner OWNER -repo NAME -out DIR [-root DIR]")
	}
	fl := flag.NewFlagSet("render", flag.ContinueOnError)
	templates := fl.String("templates", "", "comma-separated template names")
	owner := fl.String("owner", "", "repository owner")
	repo := fl.String("repo", "", "repository name")
	out := fl.String("out", "", "output directory (must be missing or empty)")
	codeOwners := fl.String("codeowners", "", "CODEOWNERS owners (default "+render.DefaultCodeOwners+")")
	root := fl.String("root", ".", "directory that holds templates/")
	if err := fl.Parse(args[1:]); err != nil {
		return err
	}
	if *templates == "" || *owner == "" || *repo == "" || *out == "" {
		return fmt.Errorf("-templates, -owner, -repo and -out are required")
	}
	var names []string
	for _, n := range strings.Split(*templates, ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	data := render.Data{Owner: *owner, Repo: *repo, Year: time.Now().UTC().Year(), CodeOwners: *codeOwners}
	return render.Render(os.DirFS(*root), names, data, *out)
}
